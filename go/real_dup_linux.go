//go:build linux

package outside

import "syscall"

// この file も 本物の実装 (real)。fd を向け直す (linux は 全ての arch に Dup3 が在る)。
func dupFd(from, to int) error { return syscall.Dup3(from, to, 0) }
