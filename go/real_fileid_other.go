//go:build !unix

package outside

import "io/fs"

// この file も 本物の実装 (real)。unix でない OS では 識別を持たない (零 = 判定不能)。
func fileID(fs.FileInfo) FileID { return FileID{} }
