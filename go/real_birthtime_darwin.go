package outside

import (
	"io/fs"
	"syscall"
	"time"
)

// この file も 本物の実装 (real)。作成時刻を stat の birthtime から読む。

func birthTime(info fs.FileInfo) time.Time {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return time.Time{}
	}
	return birthOf(st.Birthtimespec)
}

// birthOf は 1970 年より後の時刻だけを 作成時刻と読む。作成時刻を持たない file system (/dev の devfs 等) は 0 を返す。
func birthOf(ts syscall.Timespec) time.Time {
	if ts.Sec <= 0 {
		return time.Time{}
	}
	return time.Unix(ts.Sec, ts.Nsec)
}
