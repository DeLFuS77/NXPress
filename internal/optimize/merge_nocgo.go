//go:build !cgo

package optimize

import (
	"context"

	"github.com/DeLFuS77/NXPress/internal/nup"
)

// Built tells this build has Optimize for install: it needs cgo.
const Built = false

// Run tells this build cannot optimize.
func Run(ctx context.Context, files []string, target string, o Options) (Result, error) {
	return Result{}, ErrNotBuilt
}

// NupGame is a game read as the packages of a NUP: this build cannot read one.
type NupGame struct {
	Packages     []nup.PackedPackage
	TitleID      uint64
	Version      uint32
	OlderUpdates int
	Dlcs         int
	Sparse       bool
}

// Close does nothing.
func (g *NupGame) Close() {}

// OpenNupGame tells this build cannot read a game as a NUP.
func OpenNupGame(ctx context.Context, files []string, work string, progress func(string, int64, int64)) (*NupGame, error) {
	return nil, ErrNotBuilt
}

// CheckMerged tells this build cannot check an optimized NSP.
func CheckMerged(ctx context.Context, path string, want [32]byte, progress func(string, int64, int64)) error {
	return ErrNotBuilt
}

// Rebuild tells this build cannot rebuild a package.
func Rebuild(ctx context.Context, file string, target string, o Options) (RebuildResult, error) {
	return RebuildResult{}, ErrNotBuilt
}

// CheckRebuilt tells this build cannot check a rebuilt NSP.
func CheckRebuilt(ctx context.Context, path string, progress func(string, int64, int64)) error {
	return ErrNotBuilt
}
