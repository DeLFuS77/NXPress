package jobs

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"

	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/optimize"
)

// --extract-only and --extract-merged tell what is extracted and how, all of it and each title in
// its folder without them; what makes no sense is refused or told.
func TestExtractPartsOptions(t *testing.T) {
	for args, want := range map[string]ExtractParts{
		"--extract x": {},
		"--extract --extract-only game,update,dlc x":          {},
		"--extract --extract-only game x":                     {NoUpdate: true, NoDlc: true},
		"--extract --extract-only=Update,DLC x":               {NoGame: true},
		"--extract --extract-merged x":                        {Merged: true},
		"--extract --extract-merged --extract-only update x":  {NoGame: true, NoDlc: true, Merged: true},
		"--extract --extract-only update --extract-merged x":  {NoGame: true, NoDlc: true, Merged: true},
		"--extract --extract-only game,0100000000ab1001 x":    {NoUpdate: true, OnlyDlc: []string{"0100000000AB1001"}},
		"--extract --extract-only dlc,0100000000ab1001 x":     {NoGame: true, NoUpdate: true},
		"--extract --extract-only 0100000000ab1001,update, x": {NoGame: true, OnlyDlc: []string{"0100000000AB1001"}},
	} {
		o, err := ParseOptions(strings.Fields(args))
		if err == nil {
			err = o.Check()
		}
		if err != nil || !reflect.DeepEqual(o.ExtractParts, want) || len(o.Notes) > 0 {
			t.Errorf("%s: %+v, %v, %v", args, o.ExtractParts, o.Notes, err)
		}
	}
	for args, want := range map[string]string{
		"--extract --extract-only games x":                "--extract-only takes",
		"--extract --extract-only , x":                    "--extract-only takes",
		"--extract --extract-only 0100 x":                 "--extract-only takes",
		"--extract --extract-only dlc --extract-merged x": "--extract-merged needs the game or its update",
	} {
		o, err := ParseOptions(strings.Fields(args))
		if err == nil {
			err = o.Check()
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: told %v, not %q", args, err, want)
		}
	}
	for _, args := range []string{"-V --extract-only game x", "-V --extract-merged x"} {
		o, err := ParseOptions(strings.Fields(args))
		if err == nil {
			err = o.Check()
		}
		if err != nil || len(o.Notes) != 1 || !strings.Contains(o.Notes[0], "has no effect without --extract") {
			t.Errorf("%s: %v, %v", args, o.Notes, err)
		}
	}
	// the window with every box cleared
	o := Options{Extract: true, Files: []string{"x"}, ExtractParts: ExtractParts{NoGame: true, NoUpdate: true, NoDlc: true}}
	if err := o.Check(); err == nil || !strings.Contains(err.Error(), "nothing to extract") {
		t.Errorf("nothing chosen: %v", err)
	}
	for _, name := range []string{"--extract-only", "--extract-merged"} {
		if !strings.Contains(Usage, name) {
			t.Errorf("the help does not tell %s", name)
		}
	}
}

const (
	secondDlc = testgame.DlcID + 1
	thirdDlc  = testgame.DlcID + 2
)

// extractedTo extracts the files given and tells the folder written, its files without the
// info.txt, the info.txt and the results.
func extractedTo(t *testing.T, parts ExtractParts, files ...string) (string, map[string][]byte, string, *testkit.Results) {
	t.Helper()
	to, out := t.TempDir(), &testkit.Results{}
	if failed := RunJobs(context.Background(), Options{Extract: true, ExtractParts: parts, Files: files, Output: to}, out); failed != 0 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	made := testkit.List(to)
	if len(made) != 1 {
		t.Fatalf("written: %v", made)
	}
	got := tree(t, filepath.Join(to, made[0]))
	info := string(got[extractInfo])
	delete(got, extractInfo)
	return made[0], got, info, out
}

// under are the files of a title as they go under a folder.
func under(want map[string][]byte, folder string, title *testgame.Title) {
	for name, data := range title.Exefs {
		want[folder+"/exefs/"+name] = data
	}
	for name, data := range title.Romfs {
		want[folder+"/romfs/"+name] = data
	}
}

// section is the part of an info.txt under a header.
func section(t *testing.T, info string, header string) string {
	t.Helper()
	_, told, found := strings.Cut("\n"+info, "\n"+header+"\n")
	if !found {
		t.Fatalf("info.txt has no %s:\n%s", header, info)
	}
	told, _, _ = strings.Cut(told, "\n\n")
	return "\n" + told + "\n"
}

// Without a choice nothing changes: the info.txt is, byte for byte, the one of always (its files
// are checked by TestExtractGame and TestExtractAsNup).
func TestExtractInfoOfAlways(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	weigh := func(title *testgame.Title) (files int, size int) {
		for _, held := range []map[string][]byte{title.Exefs, title.Romfs} {
			for _, data := range held {
				files, size = files+1, size+len(data)
			}
		}
		return files, size
	}
	want := ""
	add := func(format string, values ...any) { want += fmt.Sprintf(format, values...) }
	files, size := weigh(game.Base)
	add("[game]\nname = Synthetic Game\npublisher = Synthetic Publisher\ntitle_id = 0100000000AB0000\nversion = 0\ndisplay_version = 1.0.0\nbuild_id = %X\nfolder = base\nfiles = %d\nsize = %d\n", game.Base.Exefs["main"][0x40:0x60], files, size)
	files, size = weigh(game.Update)
	add("\n[update]\ntitle_id = 0100000000AB0800\nversion = 65536\ndisplay_version = 1.1.0\nbuild_id = %X\nfolder = updates/65536\nfiles = %d\nsize = %d\n", game.Update.Exefs["main"][0x40:0x60], files, size)
	files, size = weigh(dlc)
	add("\n[dlc 0100000000AB1001]\ntitle_id = 0100000000AB1001\nversion = 131072\nfolder = dlc/0100000000ab1001/131072/base\nfiles = %d\nsize = %d\n", files, size)
	add("\n[sources]\n1 = game.nsp\n2 = update.nsp\n3 = dlc.nsp\n")
	name, _, info, out := extractedTo(t, ExtractParts{}, game.Base.Path, game.Update.Path, dlc.Path)
	if name != extractedName || info != want {
		t.Errorf("%s with\n%s\nnot\n%s", name, info, want)
	}
	if note := out.Results[game.Base.Path].Note(); !strings.HasPrefix(note, "the game, its update v65536, 1 DLC: 15 files, ") || strings.Contains(note, ";") {
		t.Errorf("told %q", note)
	}
}

// Every choice of the game, its update and its DLC, each in its folder: only what is chosen is
// written, the info.txt tells what was left out, and the folder is named by what it holds.
func TestExtractParts(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	for bits := 1; bits < 8; bits++ {
		parts := ExtractParts{NoGame: bits&1 == 0, NoUpdate: bits&2 == 0, NoDlc: bits&4 == 0}
		t.Run(fmt.Sprintf("%+v", parts), func(t *testing.T) {
			want, contents := map[string][]byte{}, []string{}
			if !parts.NoGame {
				under(want, "base", game.Base)
				contents = append(contents, "the game")
			}
			if !parts.NoUpdate {
				under(want, "updates/65536", game.Update)
				contents = append(contents, "its update v65536")
			}
			if !parts.NoDlc {
				under(want, "dlc/0100000000ab1001/131072/base", dlc)
				contents = append(contents, "1 DLC")
			}
			name, got, info, out := extractedTo(t, parts, game.Base.Path, game.Update.Path, dlc.Path)
			sameTree(t, got, want)
			if parts.NoUpdate != strings.HasSuffix(name, "[v0]") || !strings.HasPrefix(name, "Synthetic Game [0100000000AB0000][v") {
				t.Errorf("the folder is %s", name)
			}
			for header, left := range map[string]bool{"[game]": parts.NoGame, "[update]": parts.NoUpdate, "[dlc 0100000000AB1001]": parts.NoDlc} {
				told := section(t, info, header)
				if left != strings.Contains(told, "\nextracted = no\n") || left == strings.Contains(told, "\nfolder = ") || left == strings.Contains(told, "\nfiles = ") {
					t.Errorf("%s:%s", header, told)
				}
			}
			if !strings.Contains(section(t, info, "[game]"), "\nname = Synthetic Game\n") {
				t.Errorf("the game is not named:\n%s", info)
			}
			if note := out.Results[game.Base.Path].Note(); !strings.HasPrefix(note, strings.Join(contents, ", ")+": ") {
				t.Errorf("told %q", note)
			}
			// a file nothing was taken of is told so, and the others where they went
			for path, left := range map[string]bool{game.Update.Path: parts.NoUpdate, dlc.Path: parts.NoDlc} {
				result := out.Results[path]
				if left != IsSkipped(result.Err) || !left && result.Note() != "extracted into "+name {
					t.Errorf("%s: %+v", filepath.Base(path), result)
				}
			}
		})
	}
}

// A choice of DLC takes them by their title ID: the ones left out by the window, or the ones named
// by --extract-only.
func TestExtractSomeDlc(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, first := madeUpGame(t, folder)
	second := testgame.BuildDlcOf(t, folder, secondDlc, testgame.File{Path: "data/second.bin", Data: []byte("second")})
	files := []string{game.Base.Path, first.Path, second.Path}
	for _, parts := range []ExtractParts{{LeftDlc: []string{"0100000000ab1001"}}, {OnlyDlc: []string{"0100000000AB1002"}}} {
		want := map[string][]byte{}
		under(want, "base", game.Base)
		under(want, "dlc/0100000000ab1002/131072/base", second)
		_, got, info, _ := extractedTo(t, parts, files...)
		sameTree(t, got, want)
		if told := section(t, info, "[dlc 0100000000AB1001]"); !strings.Contains(told, "\nextracted = no\n") {
			t.Errorf("the DLC left out:%s", told)
		}
		if strings.Index(info, "AB1001]") > strings.Index(info, "AB1002]") {
			t.Errorf("the DLC are not in order:\n%s", info)
		}
	}
}

// A game none of whose titles was chosen writes nothing, and it is no failure.
func TestExtractNothingOfAGame(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	before := testkit.List(folder)
	out := &testkit.Results{}
	if failed := RunJobs(context.Background(), Options{Extract: true, ExtractParts: ExtractParts{NoGame: true, NoDlc: true}, Files: []string{game.Base.Path}}, out); failed != 0 {
		t.Fatalf("%d failed: %v", failed, out.Results)
	}
	if err := out.Results[game.Base.Path].Err; !IsSkipped(err) || !strings.Contains(err.Error(), "nothing of what was chosen") {
		t.Errorf("told %v", err)
	}
	if after := testkit.List(folder); !reflect.DeepEqual(after, before) {
		t.Errorf("left: %v", after)
	}
}

// What is left out is not read: a damaged update or DLC does not stop the game from being
// extracted, and an NSZ of it is not decompressed.
func TestExtractDoesNotReadWhatIsLeftOut(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	for _, path := range []string{game.Update.Path, dlc.Path} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		testgame.Flip(t, path, info.Size()/2)
	}
	seen := []string{}
	reader := openGame
	defer func() { openGame = reader }()
	openGame = func(ctx context.Context, files []string, work string, progress func(string, int64, int64)) (*optimize.NupGame, error) {
		seen = append(seen, files...)
		return reader(ctx, files, work, progress)
	}
	want := map[string][]byte{}
	under(want, "base", game.Base)
	_, got, info, _ := extractedTo(t, ExtractParts{NoUpdate: true, NoDlc: true}, game.Base.Path, game.Update.Path, dlc.Path)
	sameTree(t, got, want)
	if !reflect.DeepEqual(seen, []string{game.Base.Path}) {
		t.Errorf("read %v", seen)
	}
	if !strings.HasSuffix(info, "\n[sources]\n1 = game.nsp\n") {
		t.Errorf("the sources:\n%s", info)
	}
}

// A game in sparse storage holds only what its update reads: alone it is told to need it.
func TestExtractSparseGameWithoutItsUpdate(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, _ := madeUpGame(t, folder)
	reader := openGame
	defer func() { openGame = reader }()
	openGame = func(context.Context, []string, string, func(string, int64, int64)) (*optimize.NupGame, error) {
		return nil, fmt.Errorf("this game uses sparse storage: it holds only what its update reads, so its NUP needs the update too")
	}
	out := &testkit.Results{}
	RunJobs(context.Background(), Options{Extract: true, ExtractParts: ExtractParts{NoUpdate: true}, Files: []string{game.Base.Path, game.Update.Path}, Output: t.TempDir()}, out)
	if err := out.Results[game.Base.Path].Err; err == nil || !strings.Contains(err.Error(), "extract its update too") {
		t.Errorf("told %v", err)
	}
}

// Merged, base holds the game as its update leaves it, once, with the files of its DLC; what the
// choice leaves out is not in it.
func TestExtractMerged(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	for bits := 1; bits < 8; bits++ {
		parts := ExtractParts{NoGame: bits&1 == 0, NoUpdate: bits&2 == 0, NoDlc: bits&4 == 0, Merged: true}
		if parts.NoGame && parts.NoUpdate {
			continue
		}
		t.Run(fmt.Sprintf("%+v", parts), func(t *testing.T) {
			want := map[string][]byte{}
			if parts.NoUpdate {
				under(want, "base", game.Base)
			} else {
				under(want, "base", game.Update)
			}
			if !parts.NoDlc {
				under(want, "base", dlc)
			}
			_, got, info, out := extractedTo(t, parts, game.Base.Path, game.Update.Path, dlc.Path)
			sameTree(t, got, want)
			if note := out.Results[game.Base.Path].Note(); !strings.HasSuffix(note, "; merged into one folder") || !strings.Contains(note, fmt.Sprintf(": %d files, ", len(want))) {
				t.Errorf("told %q", note)
			}
			for header, left := range map[string]bool{"[game]": parts.NoGame, "[update]": parts.NoUpdate, "[dlc 0100000000AB1001]": parts.NoDlc} {
				if told := section(t, info, header); left == strings.Contains(told, "\nfolder = base\n") || left != strings.Contains(told, "\nextracted = no\n") {
					t.Errorf("%s:%s", header, told)
				}
			}
			// the files of the game are the ones of its update: they are told once
			if told := section(t, info, "[game]"); !parts.NoGame && parts.NoUpdate != strings.Contains(told, "\nfiles = ") {
				t.Errorf("[game]:%s", told)
			}
		})
	}
}

// Merged, a file of a DLC with the name of one already in base and other data goes apart, alone,
// and is told; the rest of its DLC is merged. One with the same data is written once.
func TestExtractMergedClash(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, first := madeUpGame(t, folder)
	same := testgame.File{Path: "readme.txt", Data: first.Romfs["readme.txt"]}
	second := testgame.BuildDlcOf(t, folder, secondDlc, testgame.File{Path: "data/second.bin", Data: []byte("second")}, same)
	third := testgame.BuildDlcOf(t, folder, thirdDlc, testgame.File{Path: "data/third.bin", Data: []byte("third")}, testgame.File{Path: "readme.txt", Data: []byte("MADE UP")})
	want := map[string][]byte{}
	under(want, "base", third)
	under(want, "base", game.Update)
	under(want, "base", first)
	under(want, "base", second)
	want["not_merged/0100000000ab1003/romfs/readme.txt"] = third.Romfs["readme.txt"]
	_, got, info, out := extractedTo(t, ExtractParts{Merged: true}, game.Base.Path, game.Update.Path, first.Path, second.Path, third.Path)
	sameTree(t, got, want)
	note := out.Results[game.Base.Path].Note()
	if !strings.Contains(note, "3 DLC: ") || !strings.Contains(note, "; 1 file of the DLC in not_merged: there is another of the same name, with other data") {
		t.Errorf("told %q", note)
	}
	if told := section(t, info, "[dlc 0100000000AB1003]"); !strings.Contains(told, "\nfolder = base\nnot_merged_folder = not_merged/0100000000ab1003\nnot_merged_1 = romfs/readme.txt\nfiles = 2\n") {
		t.Errorf("the DLC with a file apart:%s", told)
	}
	if told := section(t, info, "[dlc 0100000000AB1002]"); !strings.Contains(told, "\nfolder = base\nfiles = 2\n") {
		t.Errorf("the DLC with the same file:%s", told)
	}
}

// A DLC none of whose files could be merged is told only with the folder they are in.
func TestExtractInfoOfNothingMerged(t *testing.T) {
	info := extractedInfo(nil, []extractedTitle{{kind: nup.KindAddon, id: "0100000000AB1003", version: 1, folder: "base", files: 2, size: 5, apart: []string{"romfs/a", "romfs/b\nc"}}}, nil)
	want := "[dlc 0100000000AB1003]\ntitle_id = 0100000000AB1003\nversion = 1\nnot_merged_folder = not_merged/0100000000ab1003\nnot_merged_1 = romfs/a\nnot_merged_2 = romfs/b c\nfiles = 2\nsize = 5\n\n[sources]\n"
	if info != want {
		t.Errorf("told\n%s", info)
	}
}

// The DLC of a game without an update, with only the update and the DLC chosen: there is nothing
// to merge them into, so they go in their folders, and it is told.
func TestExtractMergedWithNothingToMergeInto(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	want := map[string][]byte{}
	under(want, "dlc/0100000000ab1001/131072/base", dlc)
	_, got, _, out := extractedTo(t, ExtractParts{NoGame: true, Merged: true}, game.Base.Path, dlc.Path)
	sameTree(t, got, want)
	if note := out.Results[game.Base.Path].Note(); !strings.Contains(note, "not merged: the game has no update here") {
		t.Errorf("told %q", note)
	}
}

// made is a package made up of files by path and data.
func made(kind byte, id uint64, files ...string) nup.PackedPackage {
	pkg := nup.PackedPackage{Source: nup.Source{Kind: kind, TitleID: id}}
	for i := 0; i < len(files); i += 2 {
		data := []byte(files[i+1])
		pkg.Files = append(pkg.Files, nup.PackedFile{Path: files[i], Size: int64(len(data)), Open: func() (io.ReadSeekCloser, error) { return memory{bytes.NewReader(data)}, nil }})
	}
	return pkg
}

type memory struct{ *bytes.Reader }

func (memory) Close() error { return nil }

// What clashes when a DLC is merged: a file with the same name and other data, whatever its size, a
// file where there is a folder and a folder where there is a file, with the game as with another
// DLC; and names that differ only in case, where the system takes them for one. Only what clashes
// goes apart, in the order of the DLC.
func TestMergeClashes(t *testing.T) {
	base := made(nup.KindBase, testgame.TitleID, "exefs/main", "code", "romfs/data/a.bin", "aaaa", "romfs/b", "bb")
	other := made(nup.KindAddon, testgame.DlcID, "romfs/data/c.bin", "cccc")
	folds := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	for _, test := range []struct {
		name  string
		files []string
		apart []string
	}{
		{"nothing in common", []string{"romfs/data/d.bin", "dddd", "romfs/e", ""}, nil},
		{"the same file", []string{"romfs/data/a.bin", "aaaa", "romfs/data/d.bin", "d"}, nil},
		{"other data", []string{"romfs/d", "d", "romfs/data/a.bin", "aaab"}, []string{"romfs/data/a.bin"}},
		{"another size", []string{"romfs/data/a.bin", "aaaaa", "romfs/d", "d"}, []string{"romfs/data/a.bin"}},
		{"another DLC", []string{"romfs/data/c.bin", "xxxx", "romfs/d", "d"}, []string{"romfs/data/c.bin"}},
		{"several", []string{"romfs/b", "xx", "romfs/d", "d", "romfs/data/a.bin", "aaaaa", "romfs/data/c.bin", "xxxx"}, []string{"romfs/b", "romfs/data/a.bin", "romfs/data/c.bin"}},
		{"one of the same and one of other data", []string{"romfs/data/a.bin", "aaaa", "romfs/data/c.bin", "xxxx"}, []string{"romfs/data/c.bin"}},
		{"all of it", []string{"romfs/b", "xx", "romfs/data/a.bin", "xxxx"}, []string{"romfs/b", "romfs/data/a.bin"}},
		{"a file where there is a folder", []string{"romfs/data", "d", "romfs/d", "d"}, []string{"romfs/data"}},
		{"a folder where there is a file", []string{"romfs/b/c/d", "d", "romfs/d", "d"}, []string{"romfs/b/c/d"}},
		{"another case", []string{"romfs/DATA/A.bin", "aaaa"}, map[bool][]string{true: {"romfs/DATA/A.bin"}}[folds]},
	} {
		dlc := made(nup.KindAddon, secondDlc, test.files...)
		planned, titles, err := planMerged(context.Background(), []nup.PackedPackage{base, other, dlc}, func(int64, int64) {})
		if err != nil {
			t.Errorf("%s: %v", test.name, err)
			continue
		}
		if last := titles[2]; !slices.Equal(last.apart, test.apart) || last.folder != "base" {
			t.Errorf("%s: %+v", test.name, last)
		}
		// every file is written once: the ones of the game and of the first DLC as they are, and
		// each one of the DLC merged or apart, with its data
		want := map[string]string{"base/exefs/main": "code", "base/romfs/data/a.bin": "aaaa", "base/romfs/b": "bb", "base/romfs/data/c.bin": "cccc"}
		for i := 0; i < len(test.files); i += 2 {
			folder := "base/"
			if slices.Contains(test.apart, test.files[i]) {
				folder = "not_merged/0100000000ab1002/"
			}
			want[folder+test.files[i]] = test.files[i+1]
		}
		got := map[string]string{}
		for _, file := range planned {
			if _, twice := got[file.path]; twice {
				t.Errorf("%s: %s is written twice", test.name, file.path)
			}
			opened, err := file.file.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(opened)
			got[file.path] = string(data)
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: written %v, not %v", test.name, got, want)
		}
	}
	// a DLC that holds the same name twice fails as it does in its own folder
	if _, _, err := planMerged(context.Background(), []nup.PackedPackage{base, made(nup.KindAddon, secondDlc, "romfs/d", "d", "romfs/d", "d")}, func(int64, int64) {}); err == nil {
		t.Error("the same file twice is taken")
	}
	// a file that cannot be read to be compared fails the game
	broken := made(nup.KindAddon, secondDlc, "romfs/data/a.bin", "aaaa")
	broken.Files[0].Open = func() (io.ReadSeekCloser, error) { return nil, fmt.Errorf("made up") }
	if _, _, err := planMerged(context.Background(), []nup.PackedPackage{base, broken}, func(int64, int64) {}); err == nil || !strings.Contains(err.Error(), "made up") {
		t.Errorf("a file that cannot be read: %v", err)
	}
	// and a work stopped ends
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := planMerged(ctx, []nup.PackedPackage{base, made(nup.KindAddon, secondDlc, "romfs/data/a.bin", "aaaa")}, func(int64, int64) {}); err == nil {
		t.Error("a work stopped goes on")
	}
}

// What Combine makes of the folder: with parts left out a NUP of the ones there; merged, one title
// with everything, which is what the window warns about, and never a DLC of the files apart alone.
func TestCombineOfAChoice(t *testing.T) {
	needsCgo(t)
	folder := t.TempDir()
	game, dlc := madeUpGame(t, folder)
	clashes := testgame.BuildDlcOf(t, folder, secondDlc, testgame.File{Path: "data/second.bin", Data: []byte("second")}, testgame.File{Path: "readme.txt", Data: []byte("MADE UP")})
	for want, parts := range map[string]ExtractParts{
		"BASE v0, DLC v131072":    {NoUpdate: true},
		"UPD v65536, DLC v131072": {NoGame: true},
		"DLC v131072":             {NoGame: true, NoUpdate: true},
		"BASE v0":                 {Merged: true},
	} {
		files := []string{game.Base.Path, game.Update.Path, dlc.Path}
		if parts.Merged {
			files = append(files, clashes.Path)
		}
		to := t.TempDir()
		out := &testkit.Results{}
		if failed := RunJobs(context.Background(), Options{Extract: true, ExtractParts: parts, Files: files, Output: to}, out); failed != 0 {
			t.Fatalf("%d failed: %v", failed, out.Results)
		}
		dump := out.Results[game.Base.Path].Output()
		if failed := RunJobs(context.Background(), Options{Nup: true, Multi: 1, Threads: 1, NoNupIcon: true, Files: []string{dump}, Output: t.TempDir()}, out); failed != 0 {
			t.Errorf("%s: %v", want, out.Results[dump].Err)
			continue
		}
		container, err := nup.Open(out.Results[dump].Output())
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, pkg := range container.Packages {
			got = append(got, fmt.Sprintf("%s v%d", pkg.KindName(), pkg.Version))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("the NUP holds %v, not %s", got, want)
		}
	}
}

// The choice is the same from every kind of file: the ones compressed, which are read through what
// they hold, a game card, and everything in one file.
func TestExtractPartsOfEachFormat(t *testing.T) {
	needsCgo(t)
	for _, kind := range []string{"nsz", "xci", "xcz", "one"} {
		t.Run(kind, func(t *testing.T) {
			folder := t.TempDir()
			game, dlc := madeUpGame(t, folder)
			files := []string{game.Base.Path, game.Update.Path, dlc.Path}
			work := func(o Options) {
				t.Helper()
				o.Files, o.Multi, o.Threads, o.Level = files, 1, 1, 3
				out := &testkit.Results{}
				if failed := RunJobs(context.Background(), o, out); failed != 0 {
					t.Fatalf("%d failed: %v", failed, out.Results)
				}
				for i, file := range files {
					files[i] = out.Results[file].Output()
				}
			}
			if kind == "xci" || kind == "xcz" {
				work(Options{Convert: true, ToCard: true})
			}
			if kind == "nsz" || kind == "xcz" {
				work(Options{Compress: true})
			}
			if kind == "one" {
				one := filepath.Join(t.TempDir(), "all.nsp")
				if failed := RunJobs(context.Background(), Options{Pack: one, Files: files}, &testkit.Results{}); failed != 0 || !testkit.Exists(one) {
					t.Fatalf("%d failed", failed)
				}
				files = []string{one}
			}
			want := map[string][]byte{}
			under(want, "base", game.Update)
			under(want, "base", dlc)
			_, got, _, _ := extractedTo(t, ExtractParts{NoGame: true, Merged: true}, files...)
			sameTree(t, got, want)
			want = map[string][]byte{}
			under(want, "base", game.Base)
			name, got, info, _ := extractedTo(t, ExtractParts{NoUpdate: true, NoDlc: true}, files...)
			sameTree(t, got, want)
			if !strings.HasSuffix(name, "[v0]") || !strings.Contains(section(t, info, "[update]"), "\nextracted = no\n") {
				t.Errorf("%s with\n%s", name, info)
			}
		})
	}
}

// {layout} tells in the name of the folder whether everything went in one (#189): both layouts of a
// game go side by side under one template, and the plan finds the folder of the one chosen.
func TestExtractLayoutInTheName(t *testing.T) {
	needsCgo(t)
	folder, to := t.TempDir(), t.TempDir()
	game, dlc := madeUpGame(t, folder)
	files := []string{game.Base.Path, game.Update.Path, dlc.Path}
	options := func(parts ExtractParts) Options {
		return Options{Extract: true, ExtractParts: parts, Files: files, Output: to, PackName: "{name} ({contents}) [{layout}]"}
	}
	want := []string{}
	for _, one := range []struct {
		parts ExtractParts
		name  string
	}{
		{ExtractParts{}, "Synthetic Game (1G+1U+1D) [Split]"},
		{ExtractParts{Merged: true}, "Synthetic Game (1G+1U+1D) [Merged]"},
		{ExtractParts{NoGame: true}, "Synthetic Game (1U+1D) [Split]"},
		{ExtractParts{NoDlc: true, Merged: true}, "Synthetic Game (1G+1U) [Merged]"},
	} {
		if there := ExtractedAlready(options(one.parts), files, ""); there != "" {
			t.Errorf("%s: %s is told to be there before it is written", one.name, there)
		}
		if out := (&testkit.Results{}); RunJobs(context.Background(), options(one.parts), out) != 0 {
			t.Fatalf("%s: %v", one.name, out.Results)
		}
		want = append(want, one.name)
		if there := ExtractedAlready(options(one.parts), files, ""); filepath.Base(there) != one.name {
			t.Errorf("the folder there is %q, want %q", there, one.name)
		}
	}
	slices.Sort(want)
	if made := testkit.List(to); !reflect.DeepEqual(made, want) {
		t.Errorf("written: %q, want %q", made, want)
	}
}

// Without --pack-name the folder keeps the name of always, whatever its layout.
func TestExtractDefaultNameTellsNoLayout(t *testing.T) {
	needsCgo(t)
	game, _ := madeUpGame(t, t.TempDir())
	for _, merged := range []bool{false, true} {
		if name, _, _, _ := extractedTo(t, ExtractParts{Merged: merged}, game.Base.Path, game.Update.Path); name != extractedName {
			t.Errorf("merged %v: %q, want %q", merged, name, extractedName)
		}
	}
}
