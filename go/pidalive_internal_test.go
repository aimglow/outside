//go:build unix

package outside

import (
	"syscall"
	"testing"
)

// TC-OUT-SYSINFO-PIDALIVE (読み替え): 他の user の process は EPERM で返る = 居る。
func TestAliveOf_TC_OUT_SYSINFO_PIDALIVE_errno(t *testing.T) {
	for _, c := range []struct {
		err       error
		alive, ok bool
	}{{nil, true, true}, {syscall.EPERM, true, true}, {syscall.ESRCH, false, true}, {syscall.EINVAL, false, false}} {
		if alive, err := aliveOf(c.err); alive != c.alive || (err == nil) != c.ok {
			t.Errorf("aliveOf(%v) = %v, %v (want %v、誤り無し = %v)", c.err, alive, err, c.alive, c.ok)
		}
	}
}
