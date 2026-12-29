package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DeLFuS77/NXPress/internal/system"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/optimize"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// Extract (--extract, #189) writes the files of a game in a folder: the ExeFS and the RomFS of the
// game, the ones of its newest update (its RomFS whole, read over the one of the game) and the
// RomFS of each DLC. The folders are the ones of an unpacked NUP, which is a dump folder too, so
// Combine makes a NUP or a .nx of them again. What is taken of each game, and whether it goes in
// one folder, is chosen (see extractparts.go).

// DefaultExtractTemplate is the name of the folder of each game when no other is given: the one
// its NUP would get.
const DefaultExtractTemplate = emuTemplate

// extractInfo is the file of the folder of a game that tells what it holds.
const extractInfo = "info.txt"

// openGame reads the files of a game (a variable, so a test stands in for a reader that trips)
var openGame = optimize.OpenNupGame

// ExtractGames writes, of the NSP, NSZ, XCI and XCZ files given, one folder per game, next to its
// files or in -o. Each NCA is checked by its hashes before, and the folder gets its name once all
// its files are written; one there already is never written into. It gives how many files failed.
func ExtractGames(ctx context.Context, o Options, out Output) int {
	return eachGame(ctx, o, "left out of the games to extract", out, func(ctx context.Context, files []string, next string) int {
		return extractOne(ctx, o, files, next, out)
	})
}

// extractOne extracts the files of one game and tells each of them: the first one with the new
// folder, the others extracted into it.
func extractOne(ctx context.Context, o Options, files []string, next string, out Output) int {
	name, note, err := extractGame(ctx, o, files, next, out)
	err = shown(err)
	failed := err != nil && !IsModified(err) && !IsSkipped(err)
	for i, file := range files {
		switch {
		case failed || IsSkipped(err):
			out.Done(file, "", "", err)
		case i == 0:
			out.Done(file, name, note, err)
		case !o.ExtractParts.takesOf(file):
			out.Done(file, "", "", Skipped("nothing of it was chosen to extract"))
		default:
			out.Done(file, "", "extracted into "+filepath.Base(name), nil)
		}
	}
	if failed {
		return len(files)
	}
	return 0
}

// extractedTitle is one title of the folder of a game, as its info.txt tells it.
type extractedTitle struct {
	kind    byte
	id      string
	version uint32
	// the build ID of its main, in hexadecimal; "" for a title without code
	build  string
	folder string
	files  int
	size   int64
	// not chosen: the info.txt tells it is not in the folder
	left bool
	// merged: the game, whose files its update holds as it leaves them; and the files of a DLC that
	// could not be merged, by their path in it
	within bool
	apart  []string
}

func extractGame(ctx context.Context, o Options, files []string, next string, out Output) (output string, note string, err error) {
	if !optimize.Built {
		return "", "", errors.New("this build of NXPress cannot extract a game: it needs the C++ code built in (cgo)")
	}
	titles, err := gameTitles(files)
	if err != nil {
		return "", "", err
	}
	parts := o.ExtractParts
	if !slices.ContainsFunc(titles, parts.takesTitle) {
		return "", "", Skipped("nothing of what was chosen to extract is in this game")
	}
	name, err := extractFolder(o, files, next)
	if err == nil {
		err = claim(ctx, files[0], name)
	}
	if err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(name); err == nil {
		return "", "", Skipped(fmt.Sprintf("%s is already there: move or rename it to extract the game again", filepath.Base(name)))
	}
	sources, checked, err := extractSources(files, parts)
	if err != nil {
		return "", "", err
	}
	changed, err := changedByTool(ctx, o, checked, out)
	if err != nil {
		return "", "", err
	}
	// the files are written in a hidden folder beside the new one, which takes its name at the end;
	// what is decompressed of an NSZ or XCZ to read it goes there too
	work := filepath.Join(filepath.Dir(name), fmt.Sprintf(".nxpress-extract-%d", time.Now().UnixNano()))
	if err := os.Mkdir(work, 0o755); err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	// a malformed game that trips its reader fails alone, and the rest of the work goes on
	defer func() {
		if r := recover(); r != nil {
			output, note, err = "", "", fmt.Errorf("the game could not be read: %v", r)
		}
	}()
	game, err := openGame(ctx, sources, work, stepProgress(out, files[0]))
	sparse := err != nil && strings.Contains(err.Error(), "sparse storage")
	// the DLC of a game in sparse storage: the game is only read with its update
	if sparse && parts.NoGame && len(sources) < len(files) {
		game, err = openGame(ctx, files, work, stepProgress(out, files[0]))
	}
	if err != nil {
		if sparse && parts.NoUpdate && slices.ContainsFunc(titles, func(title *switchfs.ContentMetaAttributes) bool { return title.Type == "UPD" }) {
			err = errSparseAlone
		} else if sparse {
			err = errors.New("the game uses sparse storage: it holds only what its update reads, so give its update too")
		}
		return "", "", err
	}
	defer game.Close()
	if game.Sparse && !parts.NoGame && parts.NoUpdate {
		return "", "", errSparseAlone
	}
	packages := slices.DeleteFunc(slices.Clone(game.Packages), func(pkg nup.PackedPackage) bool { return !parts.takesPackage(pkg) })
	// the DLC alone have no game to be merged into
	merges := parts.Merged && slices.ContainsFunc(packages, func(pkg nup.PackedPackage) bool { return pkg.Source.Kind != nup.KindAddon })
	planned, told, err := []plannedFile{}, []extractedTitle{}, error(nil)
	if merges {
		planned, told, err = planMerged(ctx, packages, out.Progress(files[0], "Comparing"))
	} else {
		planned, told, err = planExtract(packages)
	}
	if err != nil {
		return "", "", err
	}
	written := filepath.Join(work, "game")
	workers := nupWorkers(o)
	workers = min(nupReaders(files[0], workers), nupReaders(filepath.Dir(name), workers))
	if err := writeExtracted(ctx, written, planned, workers, out.Progress(files[0], "Extracting")); err != nil {
		return "", "", err
	}
	info := extractedInfo(titles, withLeftOut(told, titles, parts), sources)
	if err := os.WriteFile(filepath.Join(written, extractInfo), []byte(info), 0o644); err != nil {
		return "", "", err
	}
	// a folder that took the name meanwhile is never replaced
	if _, err := os.Lstat(name); err == nil {
		return "", "", fmt.Errorf("%s appeared while the game was extracted: move or rename it and extract the game again", filepath.Base(name))
	}
	if err := system.RenameDone(written, name); err != nil {
		return "", "", err
	}
	total, contents, dlcs, apart, split := int64(0), []string{}, 0, 0, 0
	for _, file := range planned {
		total += file.file.Size
	}
	for _, title := range told {
		switch title.kind {
		case nup.KindBase:
			contents = append(contents, "the game")
		case nup.KindUpdate:
			contents = append(contents, fmt.Sprintf("its update v%d", title.version))
		default:
			dlcs++
			if len(title.apart) > 0 {
				apart += len(title.apart)
				split++
			}
		}
	}
	if dlcs > 0 {
		contents = append(contents, count(dlcs, "DLC", "DLC"))
	}
	notes := []string{fmt.Sprintf("%s: %s, %s", strings.Join(contents, ", "), count(len(planned), "file", "files"), size(total))}
	if merges {
		notes = append(notes, "merged into one folder")
	} else if parts.Merged {
		notes = append(notes, "not merged: the game has no update here to merge its DLC into")
	}
	if apart > 0 {
		of := "the DLC"
		if split > 1 {
			of = fmt.Sprintf("%d DLC", split)
		}
		notes = append(notes, count(apart, "file", "files")+" of "+of+" in "+notMergedFolder+": there is another of the same name, with other data")
	}
	if game.Sparse && !parts.NoUpdate {
		notes = append(notes, "the game uses sparse storage: its update holds the whole game, as it plays it")
	}
	if game.OlderUpdates > 0 && !parts.NoUpdate {
		notes = append(notes, count(game.OlderUpdates, "older update", "older updates")+" left out: the folder holds the newest")
	}
	if changed > 0 {
		return name, "", modified(joinNotes(append(notes, fmt.Sprintf("%d NCA changed by a tool: the folder holds the game as the tool left it", changed))...))
	}
	return name, joinNotes(notes...), nil
}

// errSparseAlone is a game in sparse storage chosen without its update, which is there.
var errSparseAlone = errors.New("the game uses sparse storage: its files are in its update, so extract its update too")

// extractFolder is the folder the files of a game go in: named by --pack-name, in -o or in next.
// The version and the contents in its name are the ones of what is extracted.
func extractFolder(o Options, files []string, next string) (string, error) {
	template := o.PackName
	if template == "" {
		template = DefaultExtractTemplate
	}
	return packNameOf(o, files, template, "", 0, next, o.ExtractParts.takesTitle)
}

// ExtractedAlready is the folder the game of the files given would go in, when something has its
// name already, so the game would be left as it is; "" when nothing has.
func ExtractedAlready(o Options, files []string, next string) string {
	folder, err := extractFolder(o, files, next)
	if err != nil {
		return ""
	}
	if _, err := os.Lstat(folder); err != nil {
		return ""
	}
	return folder
}

// gameTitles reads the titles of the files of a game, and tells what cannot be extracted before
// anything is read: an update or a DLC without its game, and a game of several programs.
func gameTitles(files []string) ([]*switchfs.ContentMetaAttributes, error) {
	titles, game := []*switchfs.ContentMetaAttributes{}, false
	for _, file := range files {
		read, err := ReadTitles(file)
		if err != nil {
			return nil, err
		}
		for _, title := range read {
			game = game || title.Type == "BASE"
			if title.Type == "DLC" {
				continue
			}
			for content := range title.Contents {
				if strings.HasPrefix(content, "Program#") {
					return nil, errors.New("a game of more than one program is not extracted")
				}
			}
		}
		titles = append(titles, read...)
	}
	if !game {
		return nil, errors.New("the game itself is not among the files given: its update and its DLC are extracted with it")
	}
	return titles, nil
}

// plannedFile is a file to extract: where it goes in the folder of the game, and its data.
type plannedFile struct {
	path string
	file nup.PackedFile
}

// planExtract tells where each file of a game goes, in the folders of an unpacked NUP, and the
// titles written. Every name is checked before anything is written: one that would leave the
// folder, that the system does not take, or that two files would share fails the game.
func planExtract(packages []nup.PackedPackage) ([]plannedFile, []extractedTitle, error) {
	places := newExtractPlaces()
	planned, titles := []plannedFile{}, []extractedTitle{}
	for _, pkg := range packages {
		held := nup.Package{Kind: pkg.Source.Kind, TitleID: pkg.Source.TitleID, Version: pkg.Source.Version}
		folder := (&nup.Container{Packages: []nup.Package{held}}).PackageFolder(0)
		title := extractedTitle{kind: held.Kind, id: held.TitleIDText(), version: held.Version, folder: filepath.ToSlash(folder),
			build: fmt.Sprintf("%X", pkg.Source.BuildID), files: len(pkg.Files)}
		for _, file := range pkg.Files {
			if err := extractable(file.Path); err != nil {
				return nil, nil, err
			}
			path := title.folder + "/" + file.Path
			if err := places.put(path, file); err != nil {
				return nil, nil, err
			}
			title.size += file.Size
			planned = append(planned, plannedFile{path: path, file: file})
		}
		titles = append(titles, title)
	}
	return planned, titles, nil
}

// placeKey is what tells two paths of a folder apart: not their case where the system does not.
func placeKey(path string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// extractable tells whether a path of a game can be written as it is under a folder.
func extractable(path string) error {
	for _, name := range strings.Split(path, "/") {
		bad := name == "" || name == "." || name == ".." || strings.ContainsRune(name, '\\')
		for _, r := range name {
			bad = bad || r < 0x20
		}
		if runtime.GOOS == "windows" {
			stem, _, _ := strings.Cut(name, ".")
			bad = bad || strings.ContainsAny(name, `<>:"|?*`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") ||
				reservedName.MatchString(strings.TrimRight(stem, " "))
		}
		if bad {
			return fmt.Errorf("the game holds a file whose name cannot be written here: %q", path)
		}
	}
	return nil
}

// writeExtracted writes the files of a game under root, which it makes, several at once, and
// tells the bytes written. The first one that fails stops the others.
func writeExtracted(ctx context.Context, root string, files []plannedFile, workers int, progress func(done int64, total int64)) error {
	if err := os.Mkdir(root, 0o755); err != nil {
		return err
	}
	made, total := map[string]bool{}, int64(0)
	for _, file := range files {
		total += file.file.Size
		folder := filepath.Dir(filepath.Join(root, filepath.FromSlash(file.path)))
		if made[folder] {
			continue
		}
		made[folder] = true
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	progress(0, total)
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var (
		mutex sync.Mutex
		wait  sync.WaitGroup
		done  int64
		next  int
	)
	wrote := func(size int64) {
		mutex.Lock()
		defer mutex.Unlock()
		done += size
		progress(done, total)
	}
	for range max(1, min(workers, len(files))) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			buffer := make([]byte, 1<<20)
			for {
				mutex.Lock()
				i := next
				next++
				mutex.Unlock()
				if i >= len(files) || ctx.Err() != nil {
					return
				}
				if err := extractFile(ctx, filepath.Join(root, filepath.FromSlash(files[i].path)), files[i].file, buffer, wrote); err != nil {
					stop(fmt.Errorf("%s: %w", files[i].path, err))
					return
				}
			}
		}()
	}
	wait.Wait()
	return context.Cause(ctx)
}

// extractFile writes one file of a game, all of its bytes, to a path nothing has.
func extractFile(ctx context.Context, path string, file nup.PackedFile, buffer []byte, wrote func(size int64)) (err error) {
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closed := target.Close(); err == nil {
			err = closed
		}
	}()
	for left := file.Size; left > 0; {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		piece := buffer[:min(left, int64(len(buffer)))]
		if _, err := io.ReadFull(source, piece); err != nil {
			return err
		}
		if _, err := target.Write(piece); err != nil {
			return err
		}
		left -= int64(len(piece))
		wrote(int64(len(piece)))
	}
	return nil
}

// extractedInfo is the info.txt of the folder of a game: a section for the game, one for its
// update and one for each DLC, then the files they come from.
func extractedInfo(read []*switchfs.ContentMetaAttributes, titles []extractedTitle, files []string) string {
	name, publisher := "", ""
	display := func(title extractedTitle) string {
		for _, found := range read {
			if strings.EqualFold(found.TitleId, title.id) && found.Version == int(title.version) && found.Ncap != nil {
				return oneLine(found.Ncap.DisplayVersion)
			}
		}
		return ""
	}
	// the name of the game, else the one of its update
	for _, kind := range []string{"BASE", "UPD"} {
		for _, title := range read {
			if title.Type == kind && name == "" {
				name, publisher = reportName(title.Ncap)
			}
		}
	}
	var out strings.Builder
	line := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&out, "%s = %s\n", key, value)
		}
	}
	for i, title := range titles {
		if i > 0 {
			out.WriteString("\n")
		}
		switch title.kind {
		case nup.KindBase:
			out.WriteString("[game]\n")
			line("name", oneLine(name))
			line("publisher", oneLine(publisher))
		case nup.KindUpdate:
			out.WriteString("[update]\n")
		default:
			fmt.Fprintf(&out, "[dlc %s]\n", title.id)
		}
		line("title_id", title.id)
		line("version", fmt.Sprint(title.version))
		line("display_version", display(title))
		if title.left {
			line("extracted", "no")
			continue
		}
		line("build_id", title.build)
		if title.files > len(title.apart) {
			line("folder", title.folder)
		}
		if len(title.apart) > 0 {
			line("not_merged_folder", title.apartFolder())
		}
		for i, name := range title.apart {
			line(fmt.Sprintf("not_merged_%d", i+1), oneLine(name))
		}
		// merged, the files of the game are told with its update
		if !title.within {
			line("files", fmt.Sprint(title.files))
			line("size", fmt.Sprint(title.size))
		}
	}
	out.WriteString("\n[sources]\n")
	for i, file := range files {
		line(fmt.Sprint(i+1), filepath.Base(file))
	}
	return out.String()
}

// oneLine is a text of the control data of a game on one line.
func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F {
			return ' '
		}
		return r
	}, text)), " ")
}
