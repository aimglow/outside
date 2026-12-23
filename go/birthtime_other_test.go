//go:build !darwin

package outside_test

import (
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-BIRTHTIME (real、darwin の外): 零の時刻 (測れない)。
func TestFSBirthTime_TC_OUT_FS_BIRTHTIME_real(t *testing.T) {
	f, err := outside.NewFS(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile("d/a", nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"d", "d/a"} {
		if got := birthOfPath(t, f.Stat, p); !got.IsZero() {
			t.Errorf("%s の BirthTime = %v (want 零の時刻)", p, got)
		}
	}
}
