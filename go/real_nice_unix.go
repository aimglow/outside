//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package outside

import "syscall"

// この file も 本物の実装 (real)。setpriority(2) を持つ OS で優先度を決める。

func setNice(pid, nice int) error {
	return sentOf(syscall.Setpriority(syscall.PRIO_PROCESS, pid, nice))
}

func setGroupNice(pgid, nice int) error {
	return sentOf(syscall.Setpriority(syscall.PRIO_PGRP, pgid, nice))
}
