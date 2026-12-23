package rule

import (
	"fmt"
	"math"
)

// CheckPid は pid が 1 つの process を指す番号かを確かめる (real と mock で同じ)。
// 0 と負は process の group を指し、32 bit を越える番号は OS が下の桁だけを読んで 別の process を指す。
func CheckPid(pid int) error {
	if pid <= 0 || pid > math.MaxInt32 {
		return fmt.Errorf("outside: %d は process の番号でない", pid)
	}
	return nil
}
