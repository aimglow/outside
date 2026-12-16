//go:build darwin

package outside

// この file も 本物の実装 (real)。darwin の ru_maxrss は byte で返る ゆえ KiB へ割って揃える。

// maxrssKB は ru_maxrss を KiB にする。
func maxrssKB(maxrss int64) int64 { return maxrss / 1024 }
