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
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nxpack"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/optimize"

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
	return eachGame(ctx, o, "left out of the games to combine", out, func(ctx context.Context, files []string, next string) int {
		return emuGame(ctx, o, files, next, out)
	})
}

// eachGame puts the NSP, NSZ, XCI and XCZ files given together by game and works on each game, its
// files with the game first and next the folder its new file goes in without -o; the files that
// cannot be read, and the ones of the games the window leaves out (told leftOut), are told. It
// gives how many files failed.
func eachGame(ctx context.Context, o Options, leftOut string, out Output, work func(ctx context.Context, files []string, next string) int) int {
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
				out.Done(file, "", "", Skipped(leftOut))
			}
			continue
		}
		failed += work(ctx, files, PackFolder(files, sources, folders))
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
	name, note, kept, err := packEmu(ctx, o, files, next, out)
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
		if kept != "" {
			out.Done(file, output, joinNotes(told, kept), shown(end))
			continue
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

// packEmu makes the NUP or .nx of the files of a game. It gives the new file, its note and, when
// --rm-source must not take the files of the game away, the note that says why.
func packEmu(ctx context.Context, o Options, files []string, next string, out Output) (name string, note string, kept string, err error) {
	if !optimize.Built {
		return "", "", "", errors.New("this build of NXPress cannot read a game for a NUP: it needs the C++ code built in (cgo)")
	}
	extension := ".nup"
	if o.PackNx {
		extension = ".nx"
	}
	template := o.PackName
	if template == "" || template == DefaultPackTemplate {
		template = emuTemplate
	}
	name, err = packName(o, files, template, extension, 0, next)
	if err != nil {
		return "", "", "", err
	}
	if err := free(o, name); err != nil {
		return "", "", "", err
	}
	changed, err := changedByTool(ctx, o, files, out)
	if err != nil {
		return "", "", "", err
	}
	// the NUP is written in a hidden folder of its own beside the new file, then given its name
	// (or made into the .nx)
	work := filepath.Join(filepath.Dir(name), fmt.Sprintf(".nxpress-nup-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(work, 0o755); err != nil {
		return "", "", "", err
	}
	defer os.RemoveAll(work)
	game, err := optimize.OpenNupGame(ctx, files, work, stepProgress(out, files[0]))
	if err != nil {
		return "", "", "", err
	}
	defer game.Close()
	level := nupLevel
	if o.LevelGiven {
		level = o.Level
	}
	workers := nupWorkers(o)
	contents := []string{"the game"}
	if len(game.Packages) > 1 && game.Packages[1].Source.Kind == nup.KindUpdate {
		contents = append(contents, fmt.Sprintf("its update v%d", game.Version))
	}
	// a NUP lists a DLC without files, a .nx has no place for it: the files of the game stay then
	empty := 0
	if o.PackNx {
		empty = emptyDlcs(game.Packages)
	}
	if held := game.Dlcs - empty; held > 0 {
		contents = append(contents, count(held, "DLC", "DLC"))
	}
	var notes, tail []string
	if empty > 0 && o.RmSource {
		kept = "the original is kept: the .nx lacks a DLC of the game"
	}
	modules := 0
	if o.PackNx {
		// a .nx is written of the files of the game as they are read, not of a NUP unpacked into
		// a folder: the code is checked as the check of a NUP reads it
		code, err := nup.CheckPackedCode(ctx, game.Packages)
		if err != nil {
			return "", "", "", err
		}
		if len(code.Damaged) > 0 {
			d := code.Damaged[0]
			return "", "", "", fmt.Errorf("the code of the game is damaged: %s %s: %s", d.Package, d.Path, d.Reason)
		}
		modules = code.Modules
		made, err := nxpack.FromPackages(game.Packages)
		if err != nil {
			return "", "", "", err
		}
		written := temporary(name)
		if _, err := os.Lstat(written); err == nil {
			return "", "", "", fmt.Errorf("%s, left by a work that stopped, is in the way: remove it first", written)
		}
		defer os.Remove(written)
		result, err := nxpack.Write(ctx, written, []nxpack.Game{made}, nxpack.Options{Level: level, Workers: workers}, out.Progress(files[0], "Packaging"))
		if err != nil {
			return "", "", "", err
		}
		data, err := switchfs.OpenNxData(written)
		if err == nil {
			err = data.Verify(ctx, out.Progress(files[0], "Verifying"))
			data.Close()
		}
		if err != nil {
			return "", "", "", fmt.Errorf("the new .nx cannot be read back: %w", err)
		}
		notes = append(notes, fmt.Sprintf("%s: %s in %s, %s → %s, checked whole", strings.Join(contents, ", "),
			count(result.Files, "file", "files"), count(len(made.Versions), "version", "versions"), size(result.Size), size(result.FileSize)))
		if err := finish(o, written, name); err != nil {
			return "", "", "", err
		}
	} else {
		written := filepath.Join(work, strings.TrimSuffix(filepath.Base(name), extension)+".nup")
		packing := nup.PackOptions{Level: level, Workers: workers, Readers: workers}
		if !o.NupZstdBig {
			packing.RawOver = nup.RawBig
		}
		result, err := nup.PackFiles(ctx, game.Packages, filepath.Base(files[0]), written, packing, out.Progress(files[0], "Packaging"))
		if err != nil {
			return "", "", "", err
		}
		container, check, err := nup.Verify(ctx, written, workers, nupReaders(written, workers), out.Progress(files[0], "Verifying"))
		if err != nil {
			return "", "", "", fmt.Errorf("the new NUP cannot be read back: %w", err)
		}
		if len(check.Damaged) > 0 {
			return "", "", "", fmt.Errorf("the new NUP does not read back whole: %d files are not what was packed", len(check.Damaged))
		}
		modules = check.Modules
		notes = append(notes, fmt.Sprintf("%s: %s in %s, %s → %s, every file checked by its SHA-256", strings.Join(contents, ", "),
			count(result.Files, "file", "files"), count(len(result.Packages), "title", "titles"), size(result.Size), size(result.FileSize)))
		tail = []string{emulatorsNote(container), nx2flowNote(len(container.Packages))}
		if err := finish(o, written, name); err != nil {
			return "", "", "", err
		}
	}
	if game.Sparse {
		notes = append(notes, "the game uses sparse storage: its update holds the whole game, as it plays it")
	}
	if game.OlderUpdates > 0 {
		notes = append(notes, count(game.OlderUpdates, "older update", "older updates")+" left out: a NUP plays the newest")
	}
	if empty > 0 {
		notes = append(notes, count(empty, "DLC", "DLC")+" without files left out: a .nx holds only files")
	}
	if modules > 0 {
		notes = append(notes, modulesNote(modules))
	}
	notes = append(notes, tail...)
	if changed > 0 {
		return name, "", kept, modified(joinNotes(append(notes, fmt.Sprintf("%d NCA changed by a tool: the %s holds the game as the tool left it", changed, strings.TrimPrefix(extension, ".")))...))
	}
	return name, joinNotes(notes...), kept, nil
}

// emptyDlcs tells how many DLC of a game hold no file, as the ones that only unlock something of it.
func emptyDlcs(packages []nup.PackedPackage) int {
	empty := 0
	for _, pkg := range packages {
		if pkg.Source.Kind == nup.KindAddon && len(pkg.Files) == 0 {
			empty++
		}
	}
	return empty
}
