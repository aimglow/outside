//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package outside

import "syscall"

// この file も 本物の実装 (real)。端末の属性を読む ioctl の要求 (BSD 系)。
const ioctlGetTermios = syscall.TIOCGETA
