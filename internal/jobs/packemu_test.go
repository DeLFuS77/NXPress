package jobs

import (
	"strings"
	"testing"
)

func TestPackEmuOptions(t *testing.T) {
	o, err := ParseOptions([]string{"--pack-nup", "games"})
	if err != nil || !o.PackEmu || o.PackNx || o.Action() != "pack" {
		t.Fatalf("--pack-nup: %+v %v", o, err)
	}
	o, err = ParseOptions([]string{"--pack-nx", "games"})
	if err != nil || !o.PackEmu || !o.PackNx || o.Action() != "pack" {
		t.Fatalf("--pack-nx: %+v %v", o, err)
	}
	for _, other := range []string{"-D", "--pack-games", "--nup", "--optimize"} {
		o, _ := ParseOptions([]string{"--pack-nup", other, "games"})
		if err := o.Check(); err == nil {
			t.Errorf("--pack-nup with %s is taken", other)
		}
	}
	o, _ = ParseOptions([]string{"--pack-nx", "--watch", "games"})
	if err := o.Check(); err == nil {
		t.Error("--pack-nx with --watch is taken")
	}
	if !strings.Contains(Usage, "--pack-nup") || !strings.Contains(Usage, "--pack-nx") {
		t.Error("--help does not tell --pack-nup and --pack-nx")
	}
}
