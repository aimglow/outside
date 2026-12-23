package rule

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// maxSignal は signal の番号の上限 (linux の実時間 signal の終わり)。
const maxSignal = 64

// CheckSignal は sig が process へ送れる signal かを確かめ OS の型で返す (real と mock で同じ)。
// 0 は 何も送らず 居るかだけを見る番号 = 送る signal ではない。
func CheckSignal(sig os.Signal) (syscall.Signal, error) {
	s, ok := sig.(syscall.Signal)
	if !ok || s <= 0 || s > maxSignal {
		return 0, fmt.Errorf("outside: %v (%T) は 送れる signal でない: %w", sig, sig, fs.ErrInvalid)
	}
	return s, nil
}
