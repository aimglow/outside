package rule

import (
	"fmt"
	"io/fs"
	"math"
)

// CheckPid は pid が 1 つの process を指す番号かを確かめる (real と mock で同じ)。誤りは fs.ErrInvalid に当たる。
// 0 と負は process の group を指し、32 bit を越える番号は OS が下の桁だけを読んで 別の process を指す。
func CheckPid(pid int) error {
	if pid <= 0 || pid > math.MaxInt32 {
		return fmt.Errorf("outside: %d は process の番号でない: %w", pid, fs.ErrInvalid)
	}
	return nil
}

// CheckTarget は n が signal を送ってよい process か group の番号かを確かめる (real と mock で同じ)。
// CheckPid に加えて 1 を落とす: process 1 は機体の最初の process、group 1 は OS が 全ての process と読む。
func CheckTarget(n int) error {
	if n == 1 {
		return fmt.Errorf("outside: 1 へは signal を送らない: %w", fs.ErrInvalid)
	}
	return CheckPid(n)
}
