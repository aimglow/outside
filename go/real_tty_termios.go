//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package outside

import (
	"os"
	"syscall"
	"unsafe"
)

// この file も 本物の実装 (real)。標準入力が 端末かを 端末の属性を読む ioctl で決める (isatty と同じ)。

func stdinIsTerminal() bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), uintptr(ioctlGetTermios), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}
