//go:build !(darwin || dragonfly || freebsd || netbsd || openbsd || linux)

package outside

import "os"

// この file も 本物の実装 (real)。端末の ioctl を持たない OS では file が 文字 device かで答える。

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
