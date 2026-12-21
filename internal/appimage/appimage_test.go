package appimage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheck(t *testing.T) {
	temporary := t.TempDir()
	file := filepath.Join(temporary, "NXPress.AppImage")
	if err := os.WriteFile(file, []byte("an AppImage"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(temporary, ".mount_NXPres")
	program := filepath.Join(dir, "usr", "bin", "nxpress")
	if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("the program"), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(temporary, "elsewhere", "nxpress")

	for _, c := range []struct {
		name                string
		file, dir, executed string
		want                string
	}{
		{"the program inside the AppImage", file, dir, program, file},
		{"a program started from another AppImage", file, dir, other, ""},
		{"the folder itself", file, dir, dir, ""},
		{"a folder beside it with the same start", file, dir + "x", program, ""},
		{"an AppImage that is not there", filepath.Join(temporary, "gone.AppImage"), dir, program, ""},
		{"a folder for the AppImage", temporary, dir, program, ""},
	} {
		if got := check(c.file, c.dir, c.executed); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOutsideAnAppImage(t *testing.T) {
	t.Setenv("APPIMAGE", "")
	t.Setenv("APPDIR", "")
	if Path() != "" {
		t.Fatal("an AppImage without its variables")
	}
	executable, err := Executable()
	if want, _ := os.Executable(); err != nil || executable != want {
		t.Fatalf("Executable: %q %v, want %q", executable, err, want)
	}
	files := []string{"relative.nsp"}
	if got := WindowFolder(files); len(got) != 1 || got[0] != "relative.nsp" {
		t.Fatalf("WindowFolder changed the files: %q", got)
	}
}
