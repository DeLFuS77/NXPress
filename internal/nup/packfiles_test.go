package nup

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// nopSeekCloser is the data of a file in memory, as PackFiles reads it.
type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }

// packedOf are the packages of a dump folder as PackFiles takes them: each file read from memory.
func packedOf(t *testing.T, root string) []PackedPackage {
	t.Helper()
	sources, _, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	out := []PackedPackage{}
	for _, source := range sources {
		pkg := PackedPackage{Source: source}
		pkg.Source.Dir = ""
		if source.Control != "" {
			pkg.Source.Control, pkg.Source.ControlFiles = "", map[string][]byte{}
			entries, _ := os.ReadDir(source.Control)
			for _, entry := range entries {
				data, _ := os.ReadFile(filepath.Join(source.Control, entry.Name()))
				pkg.Source.ControlFiles[entry.Name()] = data
			}
		}
		err := filepath.WalkDir(source.Dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || entry.Name() == artifact {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(source.Dir, path)
			pkg.Files = append(pkg.Files, PackedFile{Path: filepath.ToSlash(rel), Size: int64(len(data)),
				Open: func() (io.ReadSeekCloser, error) { return nopSeekCloser{bytes.NewReader(data)}, nil }})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, pkg)
	}
	return out
}

// A NUP of files not read from a folder (from NSP and XCI files) is the NUP of the same files in a
// dump folder, byte for byte, whatever the options.
func TestPackFilesIsThePackOfTheSameFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "dump")
	same := noise(9<<20+3, 31)
	writeTree(t, root, map[string][]byte{
		"base/exefs/main":                      nso(1),
		"base/exefs/main.npdm":                 npdm(0x0100000000010000),
		"base/control/control.nacp":            make([]byte, 0x4000),
		"base/romfs/a/same.bin":                same,
		"base/romfs/a/text.bin":                bytes.Repeat([]byte("text zstd makes smaller "), 500_000),
		"base/romfs/Sound/Wave 01 ñ.bwav":      noise(5000, 32),
		"base/romfs/empty.txt":                 nil,
		"updates/65536/exefs/main":             nso(2),
		"updates/65536/exefs/main.npdm":        npdm(0x0100000000010000),
		"updates/65536/romfs/a/same.bin":       same,
		"updates/65536/romfs/b.bin":            []byte("patched"),
		"dlc/0100000000011001/0/romfs/dlc.bin": noise(3000, 33),
	})
	for _, o := range []PackOptions{{Level: 3, Workers: 4, Readers: 1}, {Level: 0, Workers: 2, Readers: 2}, {Level: 3, Workers: 3, Readers: 3, RawOver: 4 << 20}} {
		want, wantResult := pack(t, root, o)
		got := filepath.Join(t.TempDir(), "game.nup")
		result, err := PackFiles(context.Background(), packedOf(t, root), "dump", got, o, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := os.ReadFile(want)
		b, _ := os.ReadFile(got)
		if !bytes.Equal(a, b) {
			t.Errorf("%+v: the NUPs differ (%d and %d bytes)", o, len(a), len(b))
		}
		if result.Files != wantResult.Files || result.Shared != wantResult.Shared || result.Size != wantResult.Size {
			t.Errorf("%+v: %+v, not %+v", o, result, wantResult)
		}
		if _, _, err := Verify(context.Background(), got, 2, 1, nil); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
}

// A file given twice, or as a file and a folder, is refused before anything is written.
func TestPackFilesRefusesATreeThatIsNotOne(t *testing.T) {
	open := func() (io.ReadSeekCloser, error) { return nopSeekCloser{bytes.NewReader(nil)}, nil }
	for _, files := range [][]PackedFile{
		{{Path: "romfs/a", Open: open}, {Path: "romfs/a", Open: open}},
		{{Path: "romfs/a", Open: open}, {Path: "romfs/a/b", Open: open}},
		{{Path: "romfs/a/b", Open: open}, {Path: "romfs/a", Open: open}},
		{{Path: "romfs/a"}},
	} {
		out := filepath.Join(t.TempDir(), "game.nup")
		if _, err := PackFiles(context.Background(), []PackedPackage{{Source: Source{Kind: KindBase}, Files: files}}, "x", out, PackOptions{Level: 3}, nil); err == nil {
			t.Errorf("%v packed", files)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%v: a NUP is written", files)
		}
	}
}
