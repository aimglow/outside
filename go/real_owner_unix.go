//go:build unix

package outside

import (
	"io/fs"
	"syscall"
)

// この file も 本物の実装 (real)。持ち主を stat の uid と gid から読む。
func fileOwner(info fs.FileInfo) FileOwner {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return FileOwner{}
	}
	return FileOwner{UID: int(st.Uid), GID: int(st.Gid), Known: true}
}
