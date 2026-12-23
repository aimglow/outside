package rule

import (
	"fmt"
	"io/fs"
)

// CheckNice は nice が 優先度の値 (-20 から 19。大きいほど譲る) かを確かめる (real と mock で同じ。OS は 範囲の外を黙って丸める)。
func CheckNice(nice int) error {
	if nice < -20 || nice > 19 {
		return fmt.Errorf("outside: nice %d は -20 から 19 の外: %w", nice, fs.ErrInvalid)
	}
	return nil
}
