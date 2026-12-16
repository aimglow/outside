//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package outside

import (
	"runtime"
	"testing"
	"time"
)

// TC-OUT-PROC-USAGE (単位): ru_maxrss は darwin が byte・他が KiB。どの OS でも PeakRSSKB は KiB。
func TestUsageOf_TC_OUT_PROC_USAGE_unit(t *testing.T) {
	raw := int64(64 << 10) // この OS の単位で 64 MiB を表す値
	if runtime.GOOS == "darwin" {
		raw = 64 << 20
	}
	if got := usageOf(time.Second, raw); got.PeakRSSKB != 64<<10 || got.CPU != time.Second || !got.Known {
		t.Errorf("usageOf(1s, %d) = %+v (want PeakRSSKB %d・CPU 1s・Known)", raw, got, 64<<10)
	}
	if got := processUsage(nil); got != (Usage{}) {
		t.Errorf("待ち終えていない子の Usage = %+v (want Known = false で 0)", got)
	}
}
