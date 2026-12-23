package outside

import "os"

// WorktreeRoot は test から .git を探す上限 (ceiling) を渡して 木の根の探し方を確かめる口。
// test の dir は この repo の .work/ の下に在り 上へ探すと この repo の .git に当たるため 上限で区切る。
var WorktreeRoot = worktreeRoot

// SwapSyncFile は fsync の呼び出しを fn に差し替え 戻す関数を返す (何を fsync したかは 外から見えない)。並列にしない test だけが使う。
func SwapSyncFile(fn func(*os.File) error) (restore func()) {
	old := syncFile
	syncFile = fn
	return func() { syncFile = old }
}
