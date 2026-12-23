//go:build !unix

package outside

import "io/fs"

// この file も 本物の実装 (real)。unix でない OS では 持ち主の番号を持たない (Known = false = 測れない)。
func fileOwner(fs.FileInfo) FileOwner { return FileOwner{} }
