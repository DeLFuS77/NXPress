package jobs

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"

	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/optimize"

	"github.com/dtrunk90/switch-library-manager-web/settings"
)

// --extract is an action of its own, and what it cannot do with it is refused.
func TestExtractOptions(t *testing.T) {
	for args, want := range map[string]string{
		"--extract x":                    "",
		"--extract --pack-name {name} x": "",
		"--extract -o out x":             "",
		"--extract -D x":                 "choose one of",
		"--extract --pack-nup x":         "choose one of",
		"--extract --optimize x":         "choose one of",
		"--extract --watch x":            "--watch does not go with",
		"--extract --rm-source x":        "--rm-source does not go with --extract",
	} {
		o, err := ParseOptions(strings.Fields(args))
		if err == nil {
			err = o.Check()
		}
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: %v", args, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: told %v, not %q", args, err, want)
		case want == "" && o.Action() != "extract":
			t.Errorf("%s: the action is %s", args, o.Action())
		case want == "" && len(o.Notes) > 0:
			t.Errorf("%s: %v", args, o.Notes)
		}
	}
	if !strings.Contains(Usage, "--extract") || !strings.Contains(Usage, "info.txt") {
		t.Error("the help does not tell --extract and its info.txt")
	}
}

// madeUpGame writes the synthetic game, its update and its DLC into folder and takes their keys.
func madeUpGame(t *testing.T, folder string) (*testgame.Game, *testgame.Title) {
	t.Helper()
	testkit.Isolate(t)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	game, dlc := testgame.Build(t, folder), testgame.BuildDlc(t, folder)
	if err := settings.UseSwitchKeys(game.Keys.Write(t, t.TempDir())); err != nil {
		t.Fatal(err)
	}
	return game, dlc
}

// needsCgo leaves out a test of the reading of games, which the C++ code does.
func needsCgo(t *testing.T) {
	t.Helper()
	if !optimize.Built {
		t.Skip("reading a game needs cgo")
	}
}

// tree gives the files under folder by their path in it, with /.
func tree(t *testing.T, folder string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(folder, path)
		files[filepath.ToSlash(name)] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// sameTree tells the files that are missing, that are not expected or that differ.
func sameTree(t *testing.T, got, want map[string][]byte) {
	t.Helper()
	for name, data := range want {
		if found, ok := got[name]; !ok {
			t.Errorf("%s is missing", name)
		} else if !bytes.Equal(found, data) {
			t.Errorf("%s differs: %d bytes, not the %d of the game", name, len(found), len(data))
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is not of the game", name)
		}
	}
}

// expected are the files the folder of the synthetic game holds, as the test wrote them into it.
func expected(game *testgame.Game, dlc *testgame.Title) map[string][]byte {
	want := map[string][]byte{}
	add := func(folder string, title *testgame.Title) {
		for name, data := range title.Exefs {
			want[folder+"/exefs/"+name] = data
		}
		for name, data := range title.Romfs {
			want[folder+"/romfs/"+name] = data
		}
	}
	add("base", game.Base)
	add("updates/65536", game.Update)
	if dlc != nil {
		add("dlc/0100000000ab1001/131072/base", dlc)
	}
	return want
}

const extractedName = "Synthetic Game [0100000000AB0000][v65536]"

// The folder of a game holds the ExeFS and the RomFS of the game and of its update (whole, not
// only what it changes), the RomFS of its DLC and what they are, whatever the files are in.
func TestExtractGame(t *testing.T) {
	needsCgo(t)
	for _, kind := range []string{"nsp", "nsz", "xci", "xcz"} {
		t.Run(kind, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "games")
			game, dlc := madeUpGame(t, folder)
			files := []string{dlc.Path, game.Update.Path, game.Base.Path}
			convert := func(o Options) {
				t.Helper()
				o.Files, o.Multi, o.Threads, o.Level = files, 1, 1, 3
				out := &testkit.Results{}
				if failed := RunJobs(context.Background(), o, out); failed != 0 {
					t.Fatalf("%d failed: %v", failed, out.Results)
				}
				for i, file := range files {
					os.Remove(file)
					files[i] = out.Results[file].Output()
				}
			}
			if kind == "xci" || kind == "xcz" {
				convert(Options{Convert: true, ToCard: true})
			}
			if kind == "nsz" || kind == "xcz" {
				convert(Options{Compress: true})
			}
			for _, file := range files {
				if filepath.Ext(file) != "."+kind {
					t.Fatalf("the test gives %s", file)
				}
			}
			before := testkit.List(folder)
			to := filepath.Join(t.TempDir(), "out")
			out := &testkit.Results{}
			if failed := RunJobs(context.Background(), Options{Extract: true, Files: files, Output: to}, out); failed != 0 {
				t.Fatalf("%d failed: %v", failed, out.Results)
			}
			made := filepath.Join(to, extractedName)
			if got := out.Results[files[2]]; got.Output() != made || got.Err != nil {
				t.Fatalf("the row of the game: %+v", got)
			}
			if got := out.Results[files[0]]; got.Output() != "" || got.Note() != "extracted into "+extractedName {
				t.Fatalf("the row of the DLC: %+v", got)
			}
			got := tree(t, made)
			info := string(got["info.txt"])
			delete(got, "info.txt")
			sameTree(t, got, expected(game, dlc))
			for _, line := range []string{"[game]", "name = Synthetic Game", "title_id = 0100000000AB0000", "[update]",
				"title_id = 0100000000AB0800", "version = 65536", "folder = updates/65536", "[dlc 0100000000AB1001]",
				"version = 131072", "folder = dlc/0100000000ab1001/131072/base"} {
				if !strings.Contains(info, line+"\n") {
					t.Errorf("info.txt does not tell %q:\n%s", line, info)
				}
			}
			for _, title := range []*testgame.Title{game.Base, game.Update} {
				if build := fmt.Sprintf("build_id = %X\n", title.Exefs["main"][0x40:0x60]); !strings.Contains(info, build) {
					t.Errorf("info.txt does not tell %q:\n%s", build, info)
				}
			}
			// nothing else is left, neither beside the folder nor where the files are
			if left := testkit.List(to); !reflect.DeepEqual(left, []string{extractedName}) {
				t.Errorf("left beside it: %v", left)
			}
			if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
				t.Errorf("the folder of the files: %v, before %v", after, before)
			}
		})
	}
}

// The folder is the one a NUP of the same files unpacks to, and makes the same NUP again.
func TestExtractAsNup(t *testing.T) {
	needsCgo(t)
	folder := filepath.Join(t.TempDir(), "games")
	game, dlc := madeUpGame(t, folder)
	files := []string{game.Base.Path, game.Update.Path, dlc.Path}
	run := func(o Options) string {
		t.Helper()
		out := &testkit.Results{}
		if failed := RunJobs(context.Background(), o, out); failed != 0 {
			t.Fatalf("%d failed: %v", failed, out.Results)
		}
		return out.Results[o.Files[0]].Output()
	}
	packed := run(Options{PackEmu: true, Files: files, Output: t.TempDir()})
	unpacked := run(Options{Decompress: true, Multi: 1, Threads: 1, Files: []string{packed}, Output: t.TempDir()})
	extracted := run(Options{Extract: true, Files: files, Output: t.TempDir()})
	want, got := tree(t, unpacked), tree(t, extracted)
	delete(got, "info.txt")
	sameTree(t, got, want)

	again := run(Options{Nup: true, Multi: 1, Threads: 1, NoNupIcon: true, Files: []string{extracted}, Output: t.TempDir()})
	titles := func(path string) []string {
		container, err := nup.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		list := []string{}
		for i, p := range container.Packages {
			files := []string{}
			if err := container.Walk(i, func(name string, _ int) error { files = append(files, name); return nil }); err != nil {
				t.Fatal(err)
			}
			sort.Strings(files)
			list = append(list, p.TitleIDText()+" "+container.PackageFolder(i)+" "+strings.Join(files, ","))
		}
		return list
	}
	if first, second := titles(packed), titles(again); !reflect.DeepEqual(first, second) || len(first) != 3 {
		t.Fatalf("the NUP made of the folder holds\n%v\nnot\n%v", second, first)
	}
}

// A folder there already is never written into, with -w neither.
func TestExtractLeavesTheFolderThere(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	made := filepath.Join(folder, "Synthetic Game [0100000000AB0000][v0]")
	if err := os.Mkdir(made, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(made, "mine.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, overwrite := range []bool{false, true} {
		out := &testkit.Results{}
		if failed := RunJobs(context.Background(), Options{Extract: true, Overwrite: overwrite, Files: []string{game.Base.Path}}, out); failed != 0 {
			t.Fatalf("%d failed: %v", failed, out.Results)
		}
		if err := out.Results[game.Base.Path].Err; !IsSkipped(err) || !strings.Contains(err.Error(), "is already there: move or rename it") {
			t.Fatalf("told %v", err)
		}
		if left := testkit.List(made); !reflect.DeepEqual(left, []string{"mine.txt"}) {
			t.Fatalf("the folder holds %v", left)
		}
	}
}

// An update or a DLC without its game is told plainly and nothing is written.
func TestExtractWithoutTheGame(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	before := testkit.List(folder)
	out := &testkit.Results{}
	if failed := RunJobs(context.Background(), Options{Extract: true, Files: []string{game.Update.Path, dlc.Path}}, out); failed != 2 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	for path, got := range out.Results {
		if got.Err == nil || !strings.Contains(got.Err.Error(), "the game itself is not among the files given") {
			t.Errorf("%s: %v", filepath.Base(path), got.Err)
		}
	}
	if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
		t.Errorf("left: %v", after)
	}
}

// A game damaged is told, a work stopped ends, and neither leaves anything behind.
func TestExtractLeavesNothingHalfDone(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	data, err := os.ReadFile(game.Base.Path)
	if err != nil {
		t.Fatal(err)
	}
	before := testkit.List(folder)
	data[game.Base.RomfsDataAt+100] ^= 0xFF
	if err := os.WriteFile(game.Base.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	out := &testkit.Results{}
	if failed := RunJobs(context.Background(), Options{Extract: true, Files: []string{game.Base.Path}}, out); failed != 1 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
		t.Errorf("a damaged game leaves %v", after)
	}
	data[game.Base.RomfsDataAt+100] ^= 0xFF
	if err := os.WriteFile(game.Base.Path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	// stopped once the files are being written
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopping := &stopAt{step: "Extracting", stop: cancel}
	ExtractGames(ctx, Options{Extract: true, NoCache: true, Files: []string{game.Base.Path, game.Update.Path}}, stopping)
	if !stopping.met {
		t.Fatal("the files were never being written")
	}
	if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
		t.Errorf("a work stopped leaves %v", after)
	}
	if err := stopping.Results.Results[game.Base.Path].Err; err == nil {
		t.Error("a work stopped tells no error")
	}
}

// stopAt stops the work the first time a step is told.
type stopAt struct {
	testkit.Results
	step string
	stop func()
	met  bool
}

func (s *stopAt) Progress(path string, step string) func(int64, int64) {
	return func(int64, int64) {
		if step == s.step {
			s.met = true
			s.stop()
		}
	}
}

// A DLC whose RomFS holds no files, which only unlocks something of its game, has no folder: the
// info.txt tells it, and the rest of the game is extracted as always.
func TestExtractWithAnEmptyDlc(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	dlc := testgame.BuildEmptyDlc(t, folder)
	out := &testkit.Results{}
	to := t.TempDir()
	if failed := RunJobs(context.Background(), Options{Extract: true, Files: []string{game.Base.Path, game.Update.Path, dlc.Path}, Output: to}, out); failed != 0 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	got := tree(t, filepath.Join(to, extractedName))
	info := string(got["info.txt"])
	delete(got, "info.txt")
	sameTree(t, got, expected(game, nil))
	_, told, _ := strings.Cut(info, "[dlc 0100000000AB1001]\n")
	told, _, _ = strings.Cut(told, "\n\n")
	if !strings.Contains(told, "version = 131072\n") || !strings.Contains(told, "files = 0\n") || strings.Contains(told, "folder") {
		t.Errorf("info.txt tells the DLC so:\n%s", info)
	}
}

// A game that trips its reader fails and not the whole program, and leaves nothing behind.
func TestExtractWhenTheReaderTrips(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	before := testkit.List(folder)
	reader := openGame
	defer func() { openGame = reader }()
	openGame = func(context.Context, []string, string, func(string, int64, int64)) (*optimize.NupGame, error) {
		panic("made up")
	}
	want := "the game could not be read: made up"
	for _, files := range [][]string{{game.Base.Path, dlc.Path}, {game.Base.Path, game.Update.Path}} {
		out := &testkit.Results{}
		if failed := RunJobs(context.Background(), Options{Extract: true, Files: files}, out); failed != 2 {
			t.Fatalf("%d failed: %v", failed, out.Results)
		}
		if err := out.Results[game.Base.Path].Err; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("told %v, not %q", err, want)
		}
	}
	if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
		t.Errorf("left: %v", after)
	}
}

// A name that would leave the folder, or that the system does not take, fails before anything is
// written; and so do two files that would be one.
func TestExtractNames(t *testing.T) {
	for _, name := range []string{"romfs/../../out.bin", "romfs//a", "romfs/./a", "/romfs/a", "romfs/a\\b", "romfs/a\x01b", ""} {
		if err := extractable(name); err == nil {
			t.Errorf("%q is taken", name)
		}
	}
	for _, name := range []string{"exefs/main", "exefs/main.npdm", "romfs/data/stage 1.bin", "romfs/.hidden", "romfs/日本語.bin"} {
		if err := extractable(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"romfs/con", "romfs/NUL.txt", "romfs/a:b", "romfs/what?", "romfs/end.", "romfs/end "} {
			if err := extractable(name); err == nil {
				t.Errorf("%q is taken", name)
			}
		}
	}
	one := func(paths ...string) []nup.PackedPackage {
		pkg := nup.PackedPackage{Source: nup.Source{Kind: nup.KindBase}}
		for _, path := range paths {
			pkg.Files = append(pkg.Files, nup.PackedFile{Path: path})
		}
		return []nup.PackedPackage{pkg}
	}
	if _, _, err := planExtract(one("romfs/a", "romfs/a")); err == nil {
		t.Error("the same file twice is taken")
	}
	if _, _, err := planExtract(one("romfs/a", "romfs/a/b")); err == nil {
		t.Error("a file and a folder of the same name are taken")
	}
	if _, _, err := planExtract(one("romfs/a/b", "romfs/a")); err == nil {
		t.Error("a folder and a file of the same name are taken")
	}
	_, _, err := planExtract(one("romfs/Readme.txt", "romfs/README.txt"))
	if folds := runtime.GOOS == "windows" || runtime.GOOS == "darwin"; folds != (err != nil) {
		t.Errorf("names that differ only in case: %v", err)
	}
}

// Without the C++ code the work tells it cannot, and why.
func TestExtractWithoutCgo(t *testing.T) {
	if optimize.Built {
		t.Skip("this build reads games")
	}
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	out := &testkit.Results{}
	if failed := RunJobs(context.Background(), Options{Extract: true, Files: []string{game.Base.Path}}, out); failed != 1 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	if err := out.Results[game.Base.Path].Err; err == nil || !strings.Contains(err.Error(), "cgo") {
		t.Fatalf("told %v", err)
	}
}
