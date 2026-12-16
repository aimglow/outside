//go:build linux || freebsd || netbsd || openbsd || dragonfly

package outside

// この file も 本物の実装 (real)。この OS の ru_maxrss は KiB で返る。

// maxrssKB は ru_maxrss を KiB にする (そのまま)。
func maxrssKB(maxrss int64) int64 { return maxrss }
