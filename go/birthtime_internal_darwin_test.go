package outside

import (
	"syscall"
	"testing"
	"time"
)

// TC-OUT-FS-BIRTHTIME: 秒が 0・負の birthtime は 零の時刻 (測れない)。
func TestBirthOf_TC_OUT_FS_BIRTHTIME(t *testing.T) {
	for _, c := range []struct {
		ts   syscall.Timespec
		want time.Time
	}{
		{syscall.Timespec{}, time.Time{}},
		{syscall.Timespec{Sec: -1}, time.Time{}},
		{syscall.Timespec{Sec: 1, Nsec: 5}, time.Unix(1, 5)},
	} {
		if got := birthOf(c.ts); !got.Equal(c.want) {
			t.Errorf("birthOf(%+v) = %v (want %v)", c.ts, got, c.want)
		}
	}
}
