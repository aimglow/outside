//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package outside

import "os"

// この file も 本物の実装 (real)。資源の使い方を測る口を持たない OS では Known = false (0 を 測った 0 と読ませない)。

func processUsage(*os.ProcessState) Usage { return Usage{} }
