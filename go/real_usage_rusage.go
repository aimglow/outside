//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package outside

import (
	"os"
	"syscall"
	"time"
)

// この file も 本物の実装 (real)。子を待ち終えた時の rusage から Usage を作る。

// processUsage は 待ち終えた子の rusage を Usage にする。待ち終えていなければ (起こせなかった) Known = false。
func processUsage(ps *os.ProcessState) Usage {
	if ps == nil {
		return Usage{}
	}
	ru, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok || ru == nil {
		return Usage{}
	}
	return usageOf(time.Duration(ru.Utime.Nano())+time.Duration(ru.Stime.Nano()), int64(ru.Maxrss))
}

// usageOf は CPU 時間と ru_maxrss (OS の単位) から Usage を作る。
func usageOf(cpu time.Duration, maxrss int64) Usage {
	return Usage{CPU: cpu, PeakRSSKB: maxrssKB(maxrss), Known: true}
}
