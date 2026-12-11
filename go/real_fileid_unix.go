//go:build unix

package outside

import (
	"io/fs"
	"syscall"
)

// この file も 本物の実装 (real)。実体の識別を stat の device と inode から読む。
func fileID(info fs.FileInfo) FileID {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return FileID{}
	}
	return FileID{Dev: uint64(st.Dev), Ino: uint64(st.Ino)}
}
