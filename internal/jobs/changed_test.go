package jobs

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testkit"

	"github.com/dtrunk90/switch-library-manager-web/switchfs"
)

// A game with an NCA a tool changed is compressed all the same and ends MODIFIED, in orange,
// with what installers that check it say and how to make it clean; with --skip-modified it is
// left as it is (#171).
func TestCompressTellsAFileChangedByATool(t *testing.T) {
	testkit.Isolate(t)
	folder := t.TempDir()
	nsp := safetyPartialNsp(t, filepath.Join(folder, "game.nsp"))
	name, note, err := compress(context.Background(), nsp, Options{Level: 3}, 1, testkit.Quiet{})
	if !IsModified(err) || isFailure(err) || note != "" || name == "" || !testkit.Exists(name) {
		t.Fatalf("compress: %q %q %v", name, note, err)
	}
	for _, part := range []string{"smaller", "1 NCA changed by a tool", "report them as damaged", "Rebuild (--rebuild)"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("the note lacks %q: %v", part, err)
		}
	}

	other := t.TempDir()
	nsp = safetyPartialNsp(t, filepath.Join(other, "game.nsp"))
	name, _, err = compress(context.Background(), nsp, Options{Level: 3, SkipModified: true}, 1, testkit.Quiet{})
	if !IsSkipped(err) || !strings.Contains(err.Error(), "--skip-modified") || name != "" {
		t.Fatalf("skipped: %q %v", name, err)
	}
	if left := testkit.List(other); len(left) != 1 {
		t.Fatalf("left: %v", left)
	}

	// a clean game is OK, as before
	clean := testkit.TitleNsp(t, filepath.Join(t.TempDir(), "clean.nsp"), testkit.BaseID, 0, switchfs.ContentMetaType_Application, 1, nil)
	if _, _, err := compress(context.Background(), clean, Options{Level: 3, SkipModified: true}, 1, testkit.Quiet{}); err != nil {
		t.Fatalf("a clean game: %v", err)
	}
}

func TestSkipModifiedOption(t *testing.T) {
	o, err := ParseOptions([]string{"-C", "--skip-modified", "game.nsp"})
	if err != nil || !o.SkipModified {
		t.Fatalf("%+v %v", o.SkipModified, err)
	}
}
