package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DeLFuS77/NXPress/internal/testkit"
	"github.com/DeLFuS77/NXPress/internal/testnup"
	"github.com/dtrunk90/switch-library-manager-web/switchfs/nup"
)

// nx2-flow opens a NUP of up to 64 titles and refuses one with more as a whole: NXPress says so of
// such a NUP, and of no other.
func TestNx2flowNoteOnlyPastSixtyFourTitles(t *testing.T) {
	for _, packages := range []int{1, 2, 63, 64} {
		if note := nx2flowNote(packages); note != "" {
			t.Errorf("%d titles: %q", packages, note)
		}
	}
	note := nx2flowNote(65)
	for _, part := range []string{"nx2-flow does not open it", "up to 64 titles", "this one has 65"} {
		if !strings.Contains(note, part) {
			t.Errorf("the note lacks %q: %q", part, note)
		}
	}
}

// Verify says it of a NUP of 65 titles, and says nothing of nx2-flow for one of 64.
func TestVerifyTellsANupNx2flowDoesNotOpen(t *testing.T) {
	testkit.Isolate(t)
	nupOf := func(titles int) string {
		t.Helper()
		packages := []testnup.Package{{TitleId: 0x0100000000010000, Kind: nup.KindBase}}
		for i := 1; i < titles; i++ {
			packages = append(packages, testnup.Package{TitleId: 0x0100000000011000 + uint64(i), Kind: nup.KindAddon})
		}
		path := filepath.Join(t.TempDir(), "game.nup")
		if err := os.WriteFile(path, testnup.Build(packages), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	_, note, err := verifyNup(t.Context(), nupOf(64), Options{NoCache: true}, testkit.Quiet{})
	if err != nil || strings.Contains(note, "nx2-flow") {
		t.Fatalf("64 titles: %q %v", note, err)
	}
	_, note, err = verifyNup(t.Context(), nupOf(65), Options{NoCache: true}, testkit.Quiet{})
	if err != nil || !strings.Contains(note, "nx2-flow does not open it") {
		t.Fatalf("65 titles: %q %v", note, err)
	}
}
