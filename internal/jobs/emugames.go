package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DeLFuS77/NXPress/internal/cache"
	"github.com/DeLFuS77/NXPress/internal/nup"
	"github.com/DeLFuS77/NXPress/internal/optimize"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// emuTemplate is the name of the NUP or .nx of a game when no other is given: the one a NUP of a
// dump folder gets, its contents being always the game, its newest update and its DLC.
const emuTemplate = "{name} [{id}][v{version}]"

// PackEmuGames makes, of the NSP, NSZ, XCI and XCZ files given, one NUP (a .nx with PackNx) per
// game for emulators and nx2-flow: the game, its newest update and all its DLC, decrypted with
// prod.keys. Each NCA is checked by its hashes before, and the NUP is read back whole and checked
// by the SHA-256 of its files before it gets its name; with --rm-source the files of the game go
// only then. It gives how many files failed.
func PackEmuGames(ctx context.Context, o Options, out Output) int {
	sources, missing := Inputs(o.Files, []string{".nsp", ".nsz", ".xci", ".xcz"})
	failed := len(missing)
	for _, path := range missing {
		out.Done(path, "", "", errors.New("no such file or folder"))
	}
	ctx = withDestinations(ctx, sources)
	order, groups, unread := groupGames(ctx, sources)
	for _, source := range sources {
		if err, ok := unread[source]; ok {
			out.Done(source, "", "", shown(err))
			failed++
		}
	}
	folders := GivenFolders(o)
	for _, id := range order {
		waitWhilePaused(out)
		if ctx.Err() != nil {
			break
		}
		files := groups[id]
		if o.SkipGames[fmt.Sprintf("%016X", id)] {
			for _, file := range files {
				out.Done(file, "", "", Skipped("left out of the games to combine"))
			}
			continue
		}
		failed += emuGame(ctx, o, files, PackFolder(files, sources, folders), out)
	}
	return failed
}

// EmuContents tells what the NUP of the files of a game would hold: the version of the newest
// update of the game (0 without one), its DLC (each once) and the titles in all.
func EmuContents(files []string) (update int, dlcs int, titles int) {
	dlc := map[string]bool{}
	game := false
	for _, file := range files {
		read, err := ReadTitles(file)
		if err != nil {
			continue
		}
		for _, title := range read {
			switch title.Type {
			case "BASE":
				game = true
			case "UPD":
				update = max(update, title.Version)
			case "DLC":
				dlc[strings.ToUpper(title.TitleId)] = true
			}
		}
	}
	titles = len(dlc)
	if game {
		titles++
	}
	if update > 0 {
		titles++
	}
	return update, len(dlc), titles
}

// emuGame makes the NUP or .nx of the files of one game and tells each of them: the first one
// with the new file, the others made into it.
func emuGame(ctx context.Context, o Options, files []string, next string, out Output) int {
	name, note, err := packEmu(ctx, o, files, next, out)
	err = shown(err)
	if IsSkipped(err) {
		for _, file := range files {
			out.Done(file, "", "", err)
		}
		return 0
	}
	if err != nil && !IsModified(err) {
		out.Done(files[0], name, note, err)
		for _, file := range files[1:] {
			out.Done(file, "", "", err)
		}
		return len(files)
	}
	failed := 0
	for i, file := range files {
		output, told, end := "", "made into "+filepath.Base(name), error(nil)
		if i == 0 {
			output, told, end = name, note, err
		}
		_, told, removeErr := removeSource(o, file, switchfs.FileCheck{}, name, told)
		if removeErr != nil {
			failed++
			end = removeErr
		}
		out.Done(file, output, told, shown(end))
	}
	removeEmptyFolders(o, files)
	return failed
}

// changedByTool checks each file of a game by the hashes of its NCA, as Verify does (the files
// checked before and not changed since are not read again): a damaged one fails the game, and it
// tells the NCA a tool rewrote, whose data was checked.
func changedByTool(ctx context.Context, o Options, files []string, out Output) (int, error) {
	changed := 0
	for _, file := range files {
		if entry, ok := cache.Checked.Find(file); ok && !o.NoCache {
			if strings.Contains(entry.Note, "rewritten by a tool") {
				changed++
			}
			continue
		}
		check, err := switchfs.VerifyFile(ctx, file, out.Progress(file, "Verifying"))
		if err != nil {
			return 0, fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		cache.Checked.Keep(file, modifiedNote(check))
		changed += len(check.Modified)
	}
	return changed, nil
}

// stepProgress tells the steps of reading a game on the row of its first file.
func stepProgress(out Output, path string) func(step string, done int64, total int64) {
	var mutex sync.Mutex
	steps := map[string]func(int64, int64){}
	return func(step string, done int64, total int64) {
		mutex.Lock()
		tell, ok := steps[step]
		if !ok {
			tell = out.Progress(path, step)
			steps[step] = tell
		}
		mutex.Unlock()
		tell(done, total)
	}
}

func packEmu(ctx context.Context, o Options, files []string, next string, out Output) (string, string, error) {
	if !optimize.Built {
		return "", "", errors.New("this build of NXPress cannot read a game for a NUP: it needs the C++ code built in (cgo)")
	}
	extension := ".nup"
	if o.PackNx {
		extension = ".nx"
	}
	template := o.PackName
	if template == "" || template == DefaultPackTemplate {
		template = emuTemplate
	}
	name, err := packName(o, files, template, extension, 0, next)
	if err != nil {
		return "", "", err
	}
	if err := free(o, name); err != nil {
		return "", "", err
	}
	changed, err := changedByTool(ctx, o, files, out)
	if err != nil {
		return "", "", err
	}
	// the NUP is written in a hidden folder of its own beside the new file, then given its name
	// (or made into the .nx)
	work := filepath.Join(filepath.Dir(name), fmt.Sprintf(".nxpress-nup-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(work, 0o755); err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	game, err := optimize.OpenNupGame(ctx, files, work, stepProgress(out, files[0]))
	if err != nil {
		return "", "", err
	}
	defer game.Close()
	written := filepath.Join(work, strings.TrimSuffix(filepath.Base(name), extension)+".nup")
	level := nupLevel
	if o.LevelGiven {
		level = o.Level
	}
	workers := nupWorkers(o)
	packing := nup.PackOptions{Level: level, Workers: workers, Readers: workers}
	if !o.NupZstdBig {
		packing.RawOver = nup.RawBig
	}
	result, err := nup.PackFiles(ctx, game.Packages, filepath.Base(files[0]), written, packing, out.Progress(files[0], "Packaging"))
	if err != nil {
		return "", "", err
	}
	container, check, err := nup.Verify(ctx, written, workers, nupReaders(written, workers), out.Progress(files[0], "Verifying"))
	if err != nil {
		return "", "", fmt.Errorf("the new NUP cannot be read back: %w", err)
	}
	if len(check.Damaged) > 0 {
		return "", "", fmt.Errorf("the new NUP does not read back whole: %d files are not what was packed", len(check.Damaged))
	}
	contents := []string{"the game"}
	if len(game.Packages) > 1 && game.Packages[1].Source.Kind == nup.KindUpdate {
		contents = append(contents, fmt.Sprintf("its update v%d", game.Version))
	}
	if game.Dlcs > 0 {
		contents = append(contents, count(game.Dlcs, "DLC", "DLC"))
	}
	note := fmt.Sprintf("%s: %s in %s, %s → %s, every file checked by its SHA-256", strings.Join(contents, ", "),
		count(result.Files, "file", "files"), count(len(result.Packages), "title", "titles"), size(result.Size), size(result.FileSize))
	notes := []string{note}
	if game.Sparse {
		notes = append(notes, "the game uses sparse storage: its update holds the whole game, as it plays it")
	}
	if game.OlderUpdates > 0 {
		notes = append(notes, count(game.OlderUpdates, "older update", "older updates")+" left out: a NUP plays the newest")
	}
	if check.Modules > 0 {
		notes = append(notes, modulesNote(check.Modules))
	}
	if o.PackNx {
		nx := o
		nx.Output, nx.RmSource, nx.Overwrite = filepath.Dir(name), false, o.Overwrite
		made, nxNote, err := packNx(ctx, written, nx, workers, out)
		if err != nil {
			return "", "", err
		}
		name = made
		notes = append(notes, nxNote)
	} else {
		notes = append(notes, emulatorsNote(container), nx2flowNote(len(container.Packages)))
		if err := finish(o, written, name); err != nil {
			return "", "", err
		}
	}
	if changed > 0 {
		return name, "", modified(joinNotes(append(notes, fmt.Sprintf("%d NCA changed by a tool: the %s holds the game as the tool left it", changed, strings.TrimPrefix(extension, ".")))...))
	}
	return name, joinNotes(notes...), nil
}
