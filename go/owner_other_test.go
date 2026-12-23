//go:build !unix

package outside_test

import (
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-OWNER (real、unix でない): Known = false (測れない)。
func TestFSOwner_TC_OUT_FS_OWNER_real(t *testing.T) {
	f, err := outside.NewFS(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile("a", nil); err != nil {
		t.Fatal(err)
	}
	wantOwner(t, f.Stat, "a", "作った後", outside.FileOwner{})
}
