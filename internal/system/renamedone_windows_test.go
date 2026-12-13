//go:build windows

package system

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A folder whose file is still open is renamed once it is closed, as Windows lets it then: the
// antivirus reading the files just written holds them so for a moment.
func TestRenameDoneWaitsForTheFolder(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, ".written"), filepath.Join(dir, "Game")
	if err := os.Mkdir(from, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(from, "data.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err == nil || !refused(err) {
		t.Skipf("Windows renamed the folder with its file open: %v", err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		file.Close()
	}()
	if err := RenameDone(from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(to, "data.bin")); err != nil {
		t.Fatal(err)
	}
}

// What Windows refuses for good is told, not tried for ever: a folder that is not there.
func TestRenameDoneTellsWhatIsNotThere(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	if err := RenameDone(filepath.Join(dir, "none"), filepath.Join(dir, "other")); err == nil {
		t.Fatal("a folder that is not there renamed")
	}
	if time.Since(start) > time.Second {
		t.Fatal("tried again a rename that cannot be done")
	}
}
