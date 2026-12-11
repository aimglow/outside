//go:build linux

package outside

import "syscall"

// この file も 本物の実装 (real)。端末の属性を読む ioctl の要求 (linux)。
const ioctlGetTermios = syscall.TCGETS
