//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package outside

import "errors"

// この file も 本物の実装 (real)。setpriority(2) を使わない OS では 誤り。

var errNoNice = errors.New("SetNice・SetNiceGroup は この OS では使えない")

func setNice(int, int) error { return errNoNice }

func setGroupNice(int, int) error { return errNoNice }
