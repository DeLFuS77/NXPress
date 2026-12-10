package testgame_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testgame"

	"github.com/dtrunk90/switch-library-manager-web/settings"
	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// build writes the synthetic game into a folder of the test and loads its keys.
func build(t *testing.T) *testgame.Game {
	t.Helper()
	g := testgame.Build(t, t.TempDir())
	if err := settings.UseSwitchKeys(g.Keys.Write(t, t.TempDir())); err != nil {
		t.Fatal(err)
	}
	return g
}

// The game is the same, byte for byte, every time it is made.
func TestBuildIsTheSameEveryTime(t *testing.T) {
	a, b := testgame.Build(t, t.TempDir()), testgame.Build(t, t.TempDir())
	for i, pair := range [][2]*testgame.Title{{a.Base, b.Base}, {a.Update, b.Update}} {
		one, err := os.ReadFile(pair[0].Path)
		if err != nil {
			t.Fatal(err)
		}
		two, err := os.ReadFile(pair[1].Path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(one, two) {
			t.Fatalf("title %d is not the same the second time", i)
		}
	}
	if a.Keys.Text() != testgame.NewKeys().Text() {
		t.Fatal("the keys are not the same the second time")
	}
}

// The game and its update check as good: every NCA by its content ID.
func TestSyntheticGameVerifies(t *testing.T) {
	g := build(t)
	for _, title := range []*testgame.Title{g.Base, g.Update} {
		check, err := switchfs.VerifyFile(context.Background(), title.Path, nil)
		if err != nil || len(check.Modified) > 0 || check.Partial {
			t.Fatalf("%s: %v %+v", filepath.Base(title.Path), err, check)
		}
	}
}

// renamed writes the NSP of a title with its program under a name that is not its content ID,
// as a tool that rewrote its header leaves it: it is then checked by the hash trees of its
// sections.
func renamed(t *testing.T, title *testgame.Title) (string, string) {
	t.Helper()
	name := strings.Repeat("ab", 16) + ".nca"
	files := map[string][]byte{}
	order := []string{}
	for _, n := range title.Order {
		files[n] = title.Files[n]
		if n == title.Program {
			files[name] = files[n]
			delete(files, n)
			n = name
		}
		order = append(order, n)
	}
	path := filepath.Join(t.TempDir(), "renamed.nsp")
	testgame.WriteNsp(t, path, order, files)
	return path, name
}

// The hash trees of the program are right: its ExeFS (a SHA-256 table) and its RomFS (an IVFC)
// check whole, and it is told modified, not damaged. The RomFS of the update is a patch, checked
// only with its game.
func TestSyntheticHashTreesCheck(t *testing.T) {
	g := build(t)
	path, name := renamed(t, g.Base)
	check, err := switchfs.VerifyFile(context.Background(), path, nil)
	if err != nil || len(check.Modified) != 1 || check.Modified[0] != name || check.Partial {
		t.Fatalf("the game: %v %+v", err, check)
	}
	path, name = renamed(t, g.Update)
	check, err = switchfs.VerifyFile(context.Background(), path, nil)
	if err != nil || len(check.Modified) != 1 || check.Modified[0] != name || !check.Partial {
		t.Fatalf("the update: %v %+v", err, check)
	}
}

// One byte changed in the data of the RomFS is told: by the content ID of the NCA, and by its
// IVFC when it has another name.
func TestSyntheticRomfsDamageFound(t *testing.T) {
	g := build(t)
	testgame.Flip(t, g.Base.Path, g.Base.RomfsDataAt+0x4321)
	if _, err := switchfs.VerifyFile(context.Background(), g.Base.Path, nil); err == nil || !strings.Contains(err.Error(), "section 1: the data does not match its hashes") {
		t.Fatalf("a changed byte of the RomFS: %v", err)
	}
	data, err := os.ReadFile(g.Base.Path)
	if err != nil {
		t.Fatal(err)
	}
	// the program as it is now, under another name: its hash trees find it
	program := g.Base.Files[g.Base.Program]
	at := bytes.Index(data, program[:0x400])
	if at < 0 {
		t.Fatal("the program is not in the NSP")
	}
	g.Base.Files[g.Base.Program] = data[at : at+len(program)]
	path, _ := renamed(t, g.Base)
	if check, err := switchfs.VerifyFile(context.Background(), path, nil); err == nil || !strings.Contains(err.Error(), "section 1: the data does not match its hashes") {
		t.Fatalf("the IVFC did not find a changed byte: %v %+v", err, check)
	}
}

// The game and its update compressed to NSZ and back give the same NCAs, byte for byte; the NSZ
// checks as good on its own.
func TestSyntheticNszBothWays(t *testing.T) {
	g := build(t)
	folder := t.TempDir()
	for _, title := range []*testgame.Title{g.Base, g.Update} {
		nsz := filepath.Join(folder, strings.TrimSuffix(filepath.Base(title.Path), ".nsp")+".nsz")
		result, err := switchfs.CompressGame(context.Background(), title.Path, nsz, switchfs.CompressOptions{Level: "3"})
		if err != nil {
			t.Fatal(err)
		}
		// the program compressed; the control and the meta NCA are small, kept as they are
		if result.Compressed != 1 || result.OutputSize >= result.InputSize {
			t.Fatalf("%s: %+v", filepath.Base(title.Path), result)
		}
		for name, data := range title.Files {
			if sum, ok := result.Hashes[name]; !ok || sum != sha(data) {
				t.Fatalf("%s: the hash taken of %s is not its own", filepath.Base(title.Path), name)
			}
		}
		if check, err := switchfs.VerifyFile(context.Background(), nsz, nil); err != nil || len(check.Modified) > 0 {
			t.Fatalf("%s: %v %+v", filepath.Base(nsz), err, check)
		}
		if err := switchfs.VerifyCompressed(context.Background(), nsz, result.Hashes, nil); err != nil {
			t.Fatal(err)
		}
		back := filepath.Join(folder, "back.nsp")
		if err := switchfs.DecompressNsz(context.Background(), nsz, back, nil); err != nil {
			t.Fatal(err)
		}
		pfs, err := switchfs.ReadPfs0File(back)
		if err != nil {
			t.Fatal(err)
		}
		if len(pfs.Files) != len(title.Files) {
			t.Fatalf("%d files back, not %d", len(pfs.Files), len(title.Files))
		}
		whole, err := os.ReadFile(back)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range pfs.Files {
			want, ok := title.Files[f.Name]
			got := whole[f.StartOffset : f.StartOffset+f.Size]
			if !ok || !bytes.Equal(got, want) {
				t.Fatalf("%s is not the same back", f.Name)
			}
		}
		os.Remove(back)
	}
}

func sha(data []byte) [32]byte { return sha256.Sum256(data) }
