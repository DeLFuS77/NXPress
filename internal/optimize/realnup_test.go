//go:build cgo

package optimize

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DeLFuS77/NXPress/internal/nup"

	"github.com/dtrunk90/switch-library-manager-web/settings"
)

// TestRealNupGames makes the NUP of real games, when given: NXPRESS_NUP_GAMES lists games
// separated by "|", each its files separated by ";" (NSP, NSZ, XCI or XCZ), and NXPRESS_KEYS the
// prod.keys (default ~/.switch/prod.keys). Each NUP is read back whole and checked by the SHA-256
// of its files, then removed (kept in NXPRESS_NUP_KEEP when given); its sizes are logged.
func TestRealNupGames(t *testing.T) {
	games := os.Getenv("NXPRESS_NUP_GAMES")
	if games == "" {
		t.Skip("no real games given (NXPRESS_NUP_GAMES)")
	}
	keys := os.Getenv("NXPRESS_KEYS")
	if keys == "" {
		home, _ := os.UserHomeDir()
		keys = filepath.Join(home, ".switch", "prod.keys")
	}
	if err := settings.UseSwitchKeys(keys); err != nil {
		t.Fatalf("keys: %v", err)
	}
	folder := os.Getenv("NXPRESS_NUP_KEEP")
	if folder == "" {
		folder = t.TempDir()
	}
	for _, game := range strings.Split(games, "|") {
		files := strings.Split(game, ";")
		name := filepath.Base(files[0])
		t.Run(name, func(t *testing.T) {
			started := time.Now()
			g, err := OpenNupGame(context.Background(), files, folder, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer g.Close()
			out := filepath.Join(folder, strings.TrimSuffix(name, filepath.Ext(name))+".nup")
			os.Remove(out)
			result, err := nup.PackFiles(context.Background(), g.Packages, name, out, nup.PackOptions{Level: 3, Workers: 8, Readers: 8, RawOver: nup.RawBig}, nil)
			if err != nil {
				t.Fatal(err)
			}
			packed := time.Since(started)
			container, check, err := nup.Verify(context.Background(), out, 8, 8, nil)
			if err != nil || len(check.Damaged) > 0 {
				t.Fatalf("verify: %v %+v", err, check.Damaged)
			}
			emulators := container.Emulators()
			t.Logf("%d packages, %d files, %d MB -> %d MB, %d shared, packed in %s; emulators: refused %v, no start %q",
				len(result.Packages), result.Files, result.Size>>20, result.FileSize>>20, result.Shared, packed.Round(time.Second), emulators.Refused, emulators.NoStart)
			for i, pkg := range container.Packages {
				s, _ := container.Summarize(i)
				t.Logf("  %s %s v%d %q: %d MB", pkg.TitleIDText(), pkg.KindName(), pkg.Version, pkg.Name(), s.Size>>20)
			}
			if os.Getenv("NXPRESS_NUP_KEEP") == "" {
				os.Remove(out)
			}
		})
	}
}
