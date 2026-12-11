//go:build !(darwin || dragonfly || freebsd || netbsd || openbsd || linux)

package outside

import "os"

// この file も 本物の実装 (real)。端末の ioctl を持たない OS では 標準入力が 文字 device かで答える。

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
