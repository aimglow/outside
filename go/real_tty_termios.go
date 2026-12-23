//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package outside

import (
	"os"
	"syscall"
	"unsafe"
)

// この file も 本物の実装 (real)。file が 端末かを 端末の属性を読む ioctl で決める (isatty と同じ)。
// f.Fd() は使わない (相手と共有する pipe を blocking に変えてしまう)。

func isTerminal(f *os.File) bool {
	conn, err := f.SyscallConn()
	if err != nil {
		return false
	}
	var errno syscall.Errno
	err = conn.Control(func(fd uintptr) {
		var t syscall.Termios
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(ioctlGetTermios), uintptr(unsafe.Pointer(&t)))
	})
	return err == nil && errno == 0
}
