package jobs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testgame"
	"github.com/DeLFuS77/NXPress/internal/testkit"
	"github.com/dtrunk90/switch-library-manager-web/switchfs"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
)

// A DLC whose RomFS holds no files goes into the NUP of its game, which lists it, and the files of
// the game go with --rm-source. A .nx has no place for it: it is told, and no file of the game is
// deleted, or the DLC would be lost.
func TestPackEmuWithAnEmptyDlc(t *testing.T) {
	needsCgo(t)
	pack := func(t *testing.T, o Options, empty bool) (string, []string, *testkit.Results) {
		t.Helper()
		folder := t.TempDir()
		game, dlc := madeUpGame(t, folder)
		if empty {
			dlc = testgame.BuildEmptyDlc(t, folder)
		}
		o.PackEmu, o.RmSource, o.Output = true, true, t.TempDir()
		o.Files = []string{game.Base.Path, game.Update.Path, dlc.Path}
		out := &testkit.Results{}
		if failed := RunJobs(context.Background(), o, out); failed != 0 {
			t.Fatalf("%d failed: %v", failed, out.Results)
		}
		return out.Results[game.Base.Path].Output(), o.Files, out
	}
	stay := func(t *testing.T, files []string, want bool) {
		t.Helper()
		for _, file := range files {
			if _, err := os.Stat(file); (err == nil) != want {
				t.Errorf("%s: there %v, not %v", filepath.Base(file), err == nil, want)
			}
		}
	}
	t.Run("nup", func(t *testing.T) {
		made, files, _ := pack(t, Options{}, true)
		container, check, err := nup.Verify(t.Context(), made, 1, 1, nil)
		if err != nil || len(check.Damaged) > 0 {
			t.Fatalf("the NUP: %v %v", check.Damaged, err)
		}
		if len(container.Packages) != 3 || container.Packages[2].TitleIDText() != "0100000000AB1001" {
			t.Errorf("the NUP holds %d titles: %+v", len(container.Packages), container.Packages)
		}
		stay(t, files, false)
	})
	t.Run("nx", func(t *testing.T) {
		made, files, out := pack(t, Options{PackNx: true}, true)
		if _, err := switchfs.ReadNx(made); err != nil {
			t.Fatal(err)
		}
		stay(t, files, true)
		if note := out.Results[files[0]].Note(); !strings.Contains(note, "1 DLC without files left out") || strings.Contains(note, "v65536, 1 DLC") {
			t.Errorf("the row of the game: %q", note)
		}
		for _, file := range files {
			if note := out.Results[file].Note(); !strings.Contains(note, "the original is kept: the .nx lacks a DLC of the game") {
				t.Errorf("%s: %q", filepath.Base(file), note)
			}
		}
	})
	t.Run("nx, a DLC with files", func(t *testing.T) {
		_, files, out := pack(t, Options{PackNx: true}, false)
		stay(t, files, false)
		if note := out.Results[files[0]].Note(); strings.Contains(note, "left out") || !strings.Contains(note, "1 DLC") {
			t.Errorf("the row of the game: %q", note)
		}
	})
}

func TestPackEmuOptions(t *testing.T) {
	o, err := ParseOptions([]string{"--pack-nup", "games"})
	if err != nil || !o.PackEmu || o.PackNx || o.Action() != "pack" {
		t.Fatalf("--pack-nup: %+v %v", o, err)
	}
	o, err = ParseOptions([]string{"--pack-nx", "games"})
	if err != nil || !o.PackEmu || !o.PackNx || o.Action() != "pack" {
		t.Fatalf("--pack-nx: %+v %v", o, err)
	}
	for _, other := range []string{"-D", "--pack-games", "--nup", "--optimize"} {
		o, _ := ParseOptions([]string{"--pack-nup", other, "games"})
		if err := o.Check(); err == nil {
			t.Errorf("--pack-nup with %s is taken", other)
		}
	}
	o, _ = ParseOptions([]string{"--pack-nx", "--watch", "games"})
	if err := o.Check(); err == nil {
		t.Error("--pack-nx with --watch is taken")
	}
	if !strings.Contains(Usage, "--pack-nup") || !strings.Contains(Usage, "--pack-nx") {
		t.Error("--help does not tell --pack-nup and --pack-nx")
	}
}
