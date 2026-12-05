package nxpack

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/nup"
)

type readSeekNopCloser struct{ io.ReadSeeker }

func (readSeekNopCloser) Close() error { return nil }

// packedOf is the package of the files of a folder of a dump, read from memory.
func packedOf(t *testing.T, dir string, source nup.Source) nup.PackedPackage {
	t.Helper()
	pkg := nup.PackedPackage{Source: source}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "control/") {
			if pkg.Source.ControlFiles == nil {
				pkg.Source.ControlFiles = map[string][]byte{}
			}
			pkg.Source.ControlFiles[strings.TrimPrefix(rel, "control/")] = data
		}
		pkg.Files = append(pkg.Files, nup.PackedFile{Path: rel, Size: int64(len(data)),
			Open: func() (io.ReadSeekCloser, error) { return readSeekNopCloser{bytes.NewReader(data)}, nil }})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestFromPackagesIsFromDump(t *testing.T) {
	const id = 0x0100000000010000
	dump := filepath.Join(t.TempDir(), "Test Game [0100000000010000]")
	icon := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, noise(50, 9)...)
	main := noise(4000, 1)
	copy(main, "NSO0")
	writeTree(t, dump, map[string][]byte{
		"base/exefs/main.npdm":                   npdm(id, 1),
		"base/exefs/main":                        main,
		"base/romfs/data/a.bin":                  noise(300<<10, 2),
		"base/romfs/data/deep/er/same.bin":       noise(9000, 3),
		"base/control/control.nacp":              nacpOf("Test Game", "1.0.0"),
		"base/control/icon_AmericanEnglish.dat":  icon,
		"updates/65536/exefs/main.npdm":          npdm(id, 1),
		"updates/65536/exefs/main":               noise(4100, 4),
		"updates/65536/romfs/data/a.bin":         noise(300<<10, 5),
		"updates/65536/control/control.nacp":     nacpOf("Test Game", "1.1.0"),
		"dlc/0100000000011002/0/romfs/dlc.bin":   noise(2000, 6),
		"dlc/0100000000011001/0/romfs/x/dlc.bin": noise(2000, 7),
	})
	want, _, err := FromDump(dump)
	if err != nil {
		t.Fatal(err)
	}
	// in another order than a folder is read in, and with the title ID of the NCA of the update
	packages := []nup.PackedPackage{
		packedOf(t, filepath.Join(dump, "dlc", "0100000000011002", "0"), nup.Source{Kind: nup.KindAddon, TitleID: 0x0100000000011002}),
		packedOf(t, filepath.Join(dump, "updates", "65536"), nup.Source{Kind: nup.KindUpdate, TitleID: id | 0x800, Version: 65536}),
		packedOf(t, filepath.Join(dump, "base"), nup.Source{Kind: nup.KindBase, TitleID: id}),
		packedOf(t, filepath.Join(dump, "dlc", "0100000000011001", "0"), nup.Source{Kind: nup.KindAddon, TitleID: 0x0100000000011001}),
		{Source: nup.Source{Kind: nup.KindAddon, TitleID: 0x0100000000011003}},
	}
	got, err := FromPackages(packages)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != want.ID || got.Platform != want.Platform || len(got.Versions) != len(want.Versions) {
		t.Fatalf("game %x/%d with %d versions, want %x/%d with %d", got.ID, got.Platform, len(got.Versions), want.ID, want.Platform, len(want.Versions))
	}
	for i := range want.Versions {
		g, w := got.Versions[i], want.Versions[i]
		if g.Kind != w.Kind || g.Version != w.Version || g.Program != w.Program || g.Addon != w.Addon || !bytes.Equal(g.BuildID, w.BuildID) ||
			!bytes.Equal(g.Nacp, w.Nacp) || !bytes.Equal(g.Icon, w.Icon) || g.Display != w.Display || g.Title != w.Title ||
			!reflect.DeepEqual(g.Names, w.Names) || !reflect.DeepEqual(g.Dirs, w.Dirs) {
			t.Fatalf("version %d:\n got %+v\nwant %+v", i, g, w)
		}
		if len(g.Files) != len(w.Files) {
			t.Fatalf("version %d: %d files, want %d", i, len(g.Files), len(w.Files))
		}
		for j := range w.Files {
			if g.Files[j].Path != w.Files[j].Path || g.Files[j].Size != w.Files[j].Size {
				t.Fatalf("version %d file %d: %s %d, want %s %d", i, j, g.Files[j].Path, g.Files[j].Size, w.Files[j].Path, w.Files[j].Size)
			}
		}
	}
	// the same .nx, whichever it is made of
	dir := t.TempDir()
	fromDump, fromPackages := filepath.Join(dir, "dump.nx"), filepath.Join(dir, "packages.nx")
	if _, err := Write(t.Context(), fromDump, []Game{want}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(t.Context(), fromPackages, []Game{got}, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(fromDump)
	b, _ := os.ReadFile(fromPackages)
	if !bytes.Equal(a, b) {
		t.Fatal("the .nx of the packages is not the one of the folder")
	}
	referenceCheck(t, fromPackages)
}
