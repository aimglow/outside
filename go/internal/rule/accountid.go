package rule

import (
	"fmt"
	"io/fs"
	"math"
)

// CheckAccountID は id が user か group の番号 (0 から 32 bit の終わり) かを確かめる (real と mock で同じ)。誤りは fs.ErrInvalid に当たる。
func CheckAccountID(id int) error {
	if id < 0 || uint64(id) > math.MaxUint32 {
		return fmt.Errorf("outside: %d は user・group の番号でない: %w", id, fs.ErrInvalid)
	}
	return nil
}
