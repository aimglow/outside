//go:build unix && !linux

package outside

import "syscall"

// この file も 本物の実装 (real)。fd を向け直す。
func dupFd(from, to int) error { return syscall.Dup2(from, to) }
