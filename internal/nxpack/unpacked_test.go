package nxpack

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/nup"
)

func TestFromUnpackedKeepsTheControlData(t *testing.T) {
	const id = 0x0100000000010000
	dump := filepath.Join(t.TempDir(), "Test Game [0100000000010000]")
	icon := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, noise(50, 9)...)
	writeTree(t, dump, map[string][]byte{
		"base/exefs/main.npdm":                  npdm(id, 1),
		"base/exefs/main":                       noise(4000, 1),
		"base/romfs/data/a.bin":                 noise(3000, 2),
		"base/control/control.nacp":             nacpOf("Test Game", "1.0.0"),
		"base/control/icon_AmericanEnglish.dat": icon,
		"updates/65536/exefs/main.npdm":         npdm(id, 1),
		"updates/65536/exefs/main":              noise(4100, 4),
		"updates/65536/control/control.nacp":    nacpOf("Test Game", "1.1.0"),
		"dlc/0100000000011001/0/romfs/dlc.bin":  noise(2000, 6),
	})
	// as a NUP of an NSP is made: the control data kept apart, in the metadata of each package
	withoutControl := func(pkg nup.PackedPackage) nup.PackedPackage {
		files := []nup.PackedFile{}
		for _, f := range pkg.Files {
			if !strings.HasPrefix(f.Path, "control/") {
				files = append(files, f)
			}
		}
		pkg.Files = files
		return pkg
	}
	packages := []nup.PackedPackage{
		withoutControl(packedOf(t, filepath.Join(dump, "base"), nup.Source{Kind: nup.KindBase, TitleID: id})),
		withoutControl(packedOf(t, filepath.Join(dump, "updates", "65536"), nup.Source{Kind: nup.KindUpdate, TitleID: id, Version: 65536})),
		packedOf(t, filepath.Join(dump, "dlc", "0100000000011001", "0"), nup.Source{Kind: nup.KindAddon, TitleID: 0x0100000000011001}),
	}
	// the icon goes with the game alone, as a NUP keeps it
	delete(packages[1].Source.ControlFiles, "icon_AmericanEnglish.dat")
	packed := filepath.Join(t.TempDir(), "game.nup")
	if _, err := nup.PackFiles(t.Context(), packages, "Test Game", packed, nup.PackOptions{Level: 3, Workers: 2, Readers: 1}, nil); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "folder")
	if _, err := nup.Unpack(t.Context(), packed, folder, 2, 1, nil); err != nil {
		t.Fatal(err)
	}
	container, err := nup.Open(packed)
	if err != nil {
		t.Fatal(err)
	}
	// the folder alone has no control data
	bare, _, err := FromDump(folder)
	if err != nil {
		t.Fatal(err)
	}
	if bare.Versions[1].Nacp != nil {
		t.Fatal("the unpacked folder holds control data: the test proves nothing")
	}
	game, _, err := FromUnpacked(folder, container)
	if err != nil {
		t.Fatal(err)
	}
	if len(game.Versions) != 3 {
		t.Fatalf("%d versions", len(game.Versions))
	}
	base, update, dlc := game.Versions[0], game.Versions[1], game.Versions[2]
	if base.Display != "1.0.0" || base.Title != "Test Game" || !bytes.Equal(base.Icon, icon) {
		t.Errorf("game: %q %q icon %d", base.Display, base.Title, len(base.Icon))
	}
	// the NUP keeps the icon with the game only: the update takes it
	if update.Display != "1.1.0" || update.Title != "Test Game" || !bytes.Equal(update.Icon, icon) {
		t.Errorf("update: %q %q icon %d", update.Display, update.Title, len(update.Icon))
	}
	if dlc.Kind != Dlc || dlc.Nacp != nil {
		t.Errorf("DLC: %+v", dlc)
	}
	nx := filepath.Join(t.TempDir(), "game.nx")
	if _, err := Write(t.Context(), nx, []Game{game}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	referenceCheck(t, nx)
}
