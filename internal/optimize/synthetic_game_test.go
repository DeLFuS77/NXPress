//go:build cgo

package optimize

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/nup"
	"github.com/DeLFuS77/NXPress/internal/optimize/native"
	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"

	"github.com/dtrunk90/switch-library-manager-web/settings"
	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// The tests below use the synthetic game of testgame: a game and its update encrypted with keys
// of their own, the RomFS of the update a patch over the one of the game, as real games are.
// They run everywhere, with no game nor prod.keys of the user (TestRealGames and TestRealNupGames
// do the same with real games, when given).

func syntheticGame(t *testing.T) *testgame.Game {
	t.Helper()
	testkit.Isolate(t)
	g := testgame.Build(t, t.TempDir())
	if err := settings.UseSwitchKeys(g.Keys.Write(t, t.TempDir())); err != nil {
		t.Fatal(err)
	}
	return g
}

// readRomfs reads a whole RomFS through the code of NXDock, every block checked by its IVFC.
func readRomfs(t *testing.T, r *native.Romfs) []byte {
	t.Helper()
	data := make([]byte, r.Size())
	if _, err := r.ReadAt(data, 0); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	if r.Damaged() != 0 {
		t.Fatalf("%d blocks damaged", r.Damaged())
	}
	return data
}

// The game and its update read as the merge reads them: the pair found, the title key of the
// update from its ticket, the RomFS of the game whole and the one of the update over it the ones
// written.
func TestSyntheticGameReads(t *testing.T) {
	g := syntheticGame(t)
	k, err := loadKeys()
	if err != nil {
		t.Fatal(err)
	}
	pkgs := []*pkgFile{}
	for _, path := range []string{g.Update.Path, g.Base.Path} {
		p, err := openNsp(path)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		pkgs = append(pkgs, p)
	}
	game, err := readGame(k, pkgs, readCnmt)
	if err != nil {
		t.Fatal(err)
	}
	base, update, err := game.pair()
	if err != nil || base.titleID != testgame.TitleID || update == nil || update.titleID != testgame.UpdateID || update.version != testgame.UpdateVersion {
		t.Fatalf("the pair: %v %+v %+v", err, base, update)
	}
	if len(game.tickets) != 1 || game.tickets[g.Update.Rights] == nil {
		t.Fatalf("the tickets: %v", game.tickets)
	}
	titleKeys := map[string][]byte{g.Update.Rights: game.tickets[g.Update.Rights].titleKey}
	bprog, _, err := game.program(base, 0)
	if err != nil {
		t.Fatal(err)
	}
	uprog, _, err := game.program(update, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := bprog.unlock(k, titleKeys); err != nil {
		t.Fatal(err)
	}
	if err := uprog.unlock(k, titleKeys); err != nil {
		t.Fatal(err)
	}
	if bprog.hasRights() || !uprog.hasRights() || bprog.romfsIndex() != 1 || uprog.romfsIndex() != 1 {
		t.Fatalf("the programs: rights %v %v, RomFS in %d %d", bprog.hasRights(), uprog.hasRights(), bprog.romfsIndex(), uprog.romfsIndex())
	}
	job := &native.Job{NCAs: []io.ReaderAt{bprog, uprog}}
	bsec, usec := sectionOf(0, bprog, 1), sectionOf(1, uprog, 1)
	r, err := native.OpenRomfs(job, bsec, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := readRomfs(t, r); !bytes.Equal(got, g.Base.RomfsImage) {
		t.Fatal("the RomFS of the game is not the one written")
	}
	r.Close()
	r, err = native.OpenRomfs(job, bsec, &usec)
	if err != nil {
		t.Fatal(err)
	}
	if got := readRomfs(t, r); !bytes.Equal(got, g.Update.RomfsImage) {
		t.Fatal("the RomFS of the update over the game is not the one written")
	}
	r.Close()
}

// romfsOf reads the files of the program of an NSP as the NUP of the game would hold them, by
// path ("exefs/main", "romfs/data/stage1.bin"), through OpenNupGame.
func romfsOf(t *testing.T, path string) map[string][]byte {
	t.Helper()
	g, err := OpenNupGame(context.Background(), []string{path}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if len(g.Packages) != 1 {
		t.Fatalf("%d packages", len(g.Packages))
	}
	files := map[string][]byte{}
	for _, f := range g.Packages[0].Files {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Path] = data
	}
	return files
}

// sameFiles checks the files read are the ExeFS and the RomFS of the title, each of them.
func sameFiles(t *testing.T, what string, got map[string][]byte, title *testgame.Title) {
	t.Helper()
	want := map[string][]byte{}
	for name, data := range title.Exefs {
		want["exefs/"+name] = data
	}
	for name, data := range title.Romfs {
		want["romfs/"+name] = data
	}
	if len(got) != len(want) {
		t.Fatalf("%s: %d files, not %d", what, len(got), len(want))
	}
	for name, data := range want {
		if !bytes.Equal(got[name], data) {
			t.Fatalf("%s: %s is not the one written", what, name)
		}
	}
}

// The game and its update made into one NSP (the program merged, its RomFS packed with LZ4): it
// checks whole, every NCA by its content ID, and it holds the ExeFS and the RomFS of the update
// over the game, optimized again on its own too (its RomFS read through its LZ4 layer). Written
// in one pass or in two, it is the same NSP.
func TestOptimizeSyntheticGame(t *testing.T) {
	g := syntheticGame(t)
	folder := t.TempDir()
	sums := [2][32]byte{}
	for i, two := range []bool{false, true} {
		target := filepath.Join(folder, fmt.Sprintf("optimized-%d.nsp", i))
		res, err := Run(context.Background(), []string{g.Base.Path, g.Update.Path}, target, Options{Threads: 2, twoPasses: two})
		if err != nil {
			t.Fatal(err)
		}
		if res.TitleID != testgame.TitleID || res.Version != testgame.UpdateVersion || res.Alone || res.Dlcs != 0 || res.OnePass == two {
			t.Fatalf("%+v", res)
		}
		if res.RomfsSize != uint64(len(g.Update.RomfsImage)) || res.ProgramAfter >= res.ProgramBefore {
			t.Fatalf("RomFS %d bytes, program %d bytes from %d", res.RomfsSize, res.ProgramAfter, res.ProgramBefore)
		}
		if err := CheckMerged(context.Background(), target, sha256.Sum256(g.Update.RomfsImage), nil); err != nil {
			t.Fatal(err)
		}
		if check, err := switchfs.VerifyFile(context.Background(), target, nil); err != nil || len(check.Modified) > 0 {
			t.Fatalf("%v %+v", err, check)
		}
		pfs, err := switchfs.ReadPfs0File(target)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, f := range pfs.Files {
			names = append(names, f.Name)
		}
		// the program, the control NCA of the update, the meta NCA, the ticket of the update
		if len(names) != 5 || names[0] != res.ProgramID+".nca" || names[1] != g.Update.Control || names[3] != g.Update.Rights+".tik" || names[4] != g.Update.Rights+".cert" {
			t.Fatalf("it holds %v", names)
		}
		files := romfsOf(t, target)
		sameFiles(t, "the optimized game", files, g.Update)
		// optimized again, alone: its RomFS read through the LZ4 layer it has now
		again := filepath.Join(folder, fmt.Sprintf("again-%d.nsp", i))
		if res, err := Run(context.Background(), []string{target}, again, Options{}); err != nil || !res.Alone || res.Version != testgame.UpdateVersion {
			t.Fatalf("optimized again: %v %+v", err, res)
		}
		sameFiles(t, "the game optimized again", romfsOf(t, again), g.Update)
		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		sums[i] = sha256.Sum256(data)
	}
	if sums[0] != sums[1] {
		t.Fatal("one pass and two passes made other NSPs")
	}
}

// A game alone is made again from its own program, its RomFS packed with LZ4 as well.
func TestOptimizeSyntheticGameAlone(t *testing.T) {
	g := syntheticGame(t)
	target := filepath.Join(t.TempDir(), "alone.nsp")
	res, err := Run(context.Background(), []string{g.Base.Path}, target, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Alone || res.Version != testgame.BaseVersion {
		t.Fatalf("%+v", res)
	}
	if err := CheckMerged(context.Background(), target, sha256.Sum256(g.Base.RomfsImage), nil); err != nil {
		t.Fatal(err)
	}
	files := romfsOf(t, target)
	sameFiles(t, "the game made again", files, g.Base)
}

// One byte changed in the RomFS of the game, at a place the update reads from it: the merge
// tells it, by the IVFC of the update, and leaves nothing.
func TestOptimizeSyntheticGameFindsDamage(t *testing.T) {
	g := syntheticGame(t)
	// in data/stage1.bin, which the update reads from the game
	testgame.Flip(t, g.Base.Path, g.Base.RomfsDataAt+0x5000)
	target := filepath.Join(t.TempDir(), "optimized.nsp")
	if _, err := Run(context.Background(), []string{g.Base.Path, g.Update.Path}, target, Options{}); err == nil || !strings.Contains(err.Error(), "does not match its hashes") {
		t.Fatalf("a game with a changed byte: %v", err)
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("the NSP was left")
	}
	// the game alone: its own IVFC tells it
	if _, err := Run(context.Background(), []string{g.Base.Path}, target, Options{}); err == nil || !strings.Contains(err.Error(), "does not match its hashes") {
		t.Fatalf("a game alone with a changed byte: %v", err)
	}
}

// The game and its update packed into a NUP: it verifies, and unpacked it gives the ExeFS and
// the RomFS of each, the one of the update over the game, byte for byte. A byte changed in it is
// found.
func TestNupOfSyntheticGame(t *testing.T) {
	g := syntheticGame(t)
	folder := t.TempDir()
	game, err := OpenNupGame(context.Background(), []string{g.Base.Path, g.Update.Path}, folder, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer game.Close()
	if game.TitleID != testgame.TitleID || game.Version != testgame.UpdateVersion || len(game.Packages) != 2 || game.Sparse {
		t.Fatalf("%+v", game)
	}
	for _, pkg := range game.Packages {
		if string(pkg.Source.ControlFiles["control.nacp"][:len(g.Base.Name)]) != g.Base.Name {
			t.Fatalf("the control data of %v", pkg.Source.Kind)
		}
	}
	out := filepath.Join(folder, "game.nup")
	result, err := nup.PackFiles(context.Background(), game.Packages, "Synthetic Game", out, nup.PackOptions{Level: 3, Workers: 2, Readers: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Packages) != 2 || result.Shared == 0 {
		t.Fatalf("%+v", result)
	}
	container, check, err := nup.Verify(context.Background(), out, 2, 2, nil)
	if err != nil || len(check.Damaged) > 0 || check.Modules != 2 {
		t.Fatalf("verify: %v %+v", err, check)
	}
	dest := filepath.Join(folder, "unpacked")
	if _, err := nup.Unpack(context.Background(), out, dest, 2, 2, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		folder string
		title  *testgame.Title
	}{{"base", g.Base}, {filepath.Join("updates", "65536"), g.Update}} {
		files := map[string][]byte{}
		root := filepath.Join(dest, p.folder)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "exefs/") || strings.HasPrefix(rel, "romfs/") {
				files[rel], err = os.ReadFile(path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		sameFiles(t, p.folder, files, p.title)
	}
	// one byte changed in the middle of the data of a file of the NUP
	flipped := false
	for _, f := range container.Files {
		if f.Name == "stage2.bin" && f.ExtentSize > 0 {
			testgame.Flip(t, out, int64(f.ExtentOffset+f.ExtentSize/2))
			flipped = true
			break
		}
	}
	if !flipped {
		t.Fatal("no stage2.bin in the NUP")
	}
	if _, check, err := nup.Verify(context.Background(), out, 2, 2, nil); err == nil && len(check.Damaged) == 0 {
		t.Fatal("a changed byte of the NUP not found")
	}
}
