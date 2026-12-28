package testgame_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/jobs"
	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"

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

// The game and its update read as the library reads them: the CNMT of each (title ID, version,
// kind, its contents) from its meta NCA, and the NACP of the game from its control NCA, decrypted
// with the keys of the test. The NACP of the update, under a title key, is not read (see
// TestSyntheticUpdateNacp).
func TestSyntheticGameMetadata(t *testing.T) {
	g := build(t)
	for _, c := range []struct {
		title   *testgame.Title
		kind    string
		display string
	}{{g.Base, "BASE", "1.0.0"}, {g.Update, "UPD", "1.1.0"}} {
		metadata, err := switchfs.ReadNspMetadata(c.title.Path)
		if err != nil {
			t.Fatal(err)
		}
		if len(metadata) != 1 {
			t.Fatalf("%s: %d titles", filepath.Base(c.title.Path), len(metadata))
		}
		for id, m := range metadata {
			if !strings.EqualFold(id, fmt.Sprintf("%016x", c.title.TitleID)) || m.Version != int(c.title.Version) || m.Type != c.kind || len(m.Contents) != 2 {
				t.Fatalf("%s: %s %+v", filepath.Base(c.title.Path), id, m)
			}
			if c.title == g.Update {
				continue
			}
			if m.Ncap == nil || m.Ncap.DisplayVersion != c.display {
				t.Fatalf("%s: the NACP %+v", filepath.Base(c.title.Path), m.Ncap)
			}
			named := false
			for _, name := range m.Ncap.TitleName {
				named = named || name.Title == c.title.Name
			}
			if !named {
				t.Fatalf("%s: the names %+v", filepath.Base(c.title.Path), m.Ncap.TitleName)
			}
		}
	}
}

// The NACP of a title whose control NCA is under a title key (a rights ID and a ticket, as the
// updates and the games of the eShop are) is read with the title key of the ticket of its package.
// Without the ticket the title is still read, without its NACP.
func TestSyntheticUpdateNacp(t *testing.T) {
	g := build(t)
	id := fmt.Sprintf("%016x", g.Update.TitleID)
	metadata, err := switchfs.ReadNspMetadata(g.Update.Path)
	if err != nil {
		t.Fatal(err)
	}
	m := metadata[id]
	if m == nil || m.Ncap == nil || m.Ncap.DisplayVersion != "1.1.0" {
		t.Fatalf("the NACP of the update: %+v", m)
	}
	named := false
	for _, name := range m.Ncap.TitleName {
		named = named || name.Title == g.Update.Name
	}
	if !named {
		t.Fatalf("the names of the update: %+v", m.Ncap.TitleName)
	}
	// the same update without its ticket
	files := map[string][]byte{}
	order := []string{}
	for _, name := range g.Update.Order {
		if !strings.HasSuffix(name, ".tik") && !strings.HasSuffix(name, ".cert") {
			files[name] = g.Update.Files[name]
			order = append(order, name)
		}
	}
	path := filepath.Join(t.TempDir(), "no ticket.nsp")
	testgame.WriteNsp(t, path, order, files)
	metadata, err = switchfs.ReadNspMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	if m := metadata[id]; m == nil || m.Version != testgame.UpdateVersion || m.Type != "UPD" || len(m.Contents) != 2 || m.Ncap != nil {
		t.Fatalf("the update without its ticket: %+v", m)
	}
}

// The DLC reads as the DLC of the game and checks as good: its data NCA by its content ID, in the
// CNMT as data, and its bytes the same every time.
func TestSyntheticDlc(t *testing.T) {
	g := build(t)
	dlc := testgame.BuildDlc(t, t.TempDir())
	if again := testgame.BuildDlc(t, t.TempDir()); !bytes.Equal(again.Files[again.Data], dlc.Files[dlc.Data]) {
		t.Fatal("the DLC is not the same the second time")
	}
	check, err := switchfs.VerifyFile(context.Background(), dlc.Path, nil)
	if err != nil || len(check.Modified) > 0 || check.Partial {
		t.Fatalf("%v %+v", err, check)
	}
	titles, err := jobs.ReadTitles(dlc.Path)
	if err != nil || len(titles) != 1 {
		t.Fatalf("%v %+v", err, titles)
	}
	title := titles[0]
	if title.Type != "DLC" || title.Version != testgame.DlcVersion || !strings.EqualFold(title.TitleId, fmt.Sprintf("%016x", testgame.DlcID)) || title.Contents["Data"].ID+".nca" != dlc.Data {
		t.Fatalf("%+v", title)
	}
	// of the same game as the others
	game, err := switchfs.GameTitleID(title.TitleId, title.Type)
	if err != nil || game != g.Base.TitleID {
		t.Fatalf("the game of the DLC: %016X %v", game, err)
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

// The game and its update combined into one NSP by game (a SuperNSP, as Combine makes it): it
// checks as good and holds every file of both, byte for byte. TestPackPlanOfRealGames does it with
// real games, when given.
func TestSyntheticGameCombined(t *testing.T) {
	testkit.Isolate(t)
	g := build(t)
	folder := filepath.Dir(g.Base.Path)
	out := &testkit.Results{}
	if failed := jobs.PackGames(context.Background(), jobs.Options{PackGames: true, Files: []string{folder}}, out); failed != 0 {
		t.Fatalf("%d failed: %+v", failed, out.Results)
	}
	// next to the folder of the game, named by its NACP
	packs := []string{}
	for _, name := range testkit.List(filepath.Dir(folder)) {
		path := filepath.Join(filepath.Dir(folder), name)
		if titles, err := jobs.ReadTitles(path); err == nil && len(titles) == 2 {
			packs = append(packs, path)
		}
	}
	if len(packs) != 1 || filepath.Base(packs[0]) != "Synthetic Game [0100000000AB0000][v65536] (1G+1U).nsp" {
		t.Fatalf("the packs %v: %+v", packs, out.Results)
	}
	if check, err := switchfs.VerifyFile(context.Background(), packs[0], nil); err != nil || len(check.Modified) > 0 {
		t.Fatalf("%v %+v", err, check)
	}
	pfs, err := switchfs.ReadPfs0File(packs[0])
	if err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile(packs[0])
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{}
	for _, title := range []*testgame.Title{g.Base, g.Update} {
		for name, data := range title.Files {
			want[name] = data
		}
	}
	if len(pfs.Files) != len(want) {
		t.Fatalf("%d files in it, not %d", len(pfs.Files), len(want))
	}
	for _, f := range pfs.Files {
		if !bytes.Equal(whole[f.StartOffset:f.StartOffset+f.Size], want[f.Name]) {
			t.Fatalf("%s is not the one of the game", f.Name)
		}
	}
}
