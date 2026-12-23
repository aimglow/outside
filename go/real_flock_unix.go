//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package outside

import (
	"errors"
	"os"
	"syscall"
)

// この file も 本物の実装 (real)。flock(2) を持つ OS で FS.TryLock を扱う。
// 印は 開いた file ごとに付く = 同じ process の別の open とも排他し、最後の fd が閉じれば (process の終わりを含む) OS が外す。

// flockTry は file に 排他の印を 待たずに付ける。他が握っていれば (false, nil)。
func flockTry(file *os.File) (bool, error) {
	err := flock(file, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}

// flockRelease は file の印を外す。
func flockRelease(file *os.File) { _ = flock(file, syscall.LOCK_UN) }

func flock(file *os.File, how int) error {
	for {
		if err := syscall.Flock(int(file.Fd()), how); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
