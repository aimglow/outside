//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package outside

import (
	"errors"
	"os"
)

// flockTry は flock(2) を持たない OS では 誤り (黙って 取れた事にしない)。
func flockTry(*os.File) (bool, error) {
	return false, errors.New("TryLock は flock を持たない OS では使えない")
}

func flockRelease(*os.File) {}
