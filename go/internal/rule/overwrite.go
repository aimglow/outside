package rule

import "fmt"

// CheckOverwrite は 長さ size の file の off から n bytes を 長さを変えずに上書きできるかを確かめる (real と mock で同じ)。
// off+n は計算しない (int64 を溢れる off で 範囲の中と読み違えない)。
func CheckOverwrite(size, off int64, n int) error {
	if off < 0 {
		return fmt.Errorf("off が負 (%d)", off)
	}
	if off > size || int64(n) > size-off {
		return fmt.Errorf("off %d から %d bytes は file の長さ %d を越える", off, n, size)
	}
	return nil
}
