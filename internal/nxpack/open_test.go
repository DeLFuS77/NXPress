package nxpack

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestOpenAheadGivesTheFilesInOrder(t *testing.T) {
	dir := t.TempDir()
	paths := []File{}
	for i := 0; i < 50; i++ {
		path := filepath.Join(dir, strconv.Itoa(i))
		if err := os.WriteFile(path, []byte(strconv.Itoa(i)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, File{Source: path})
	}
	paths = append(paths, File{Source: filepath.Join(dir, "missing")})
	a := openAhead(paths, 4)
	defer a.stop()
	for i := 0; i < 50; i++ {
		file, err := a.next(i)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(file)
		file.Close()
		if string(data) != strconv.Itoa(i) {
			t.Fatalf("file %d read %q", i, data)
		}
	}
	if _, err := a.next(50); err == nil {
		t.Fatal("a missing file opened")
	}
}

func TestOpenAheadStopsHalfway(t *testing.T) {
	dir := t.TempDir()
	paths := []File{}
	for i := 0; i < 20; i++ {
		path := filepath.Join(dir, strconv.Itoa(i))
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, File{Source: path})
	}
	a := openAhead(paths, 8)
	file, err := a.next(0)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	a.stop()
	// the files opened ahead are closed: on Windows an open file cannot be removed
	for _, f := range paths {
		if err := os.Remove(f.Source); err != nil {
			t.Fatal(err)
		}
	}
}
