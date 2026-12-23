//go:build unix

package outside

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"testing"
)

// TC-OUT-PROC-SIGNAL (読み替え): ESRCH は 居ない、EPERM は 権限が無い、他は どちらでもない誤り。
func TestSentOf_TC_OUT_PROC_SIGNAL_errno(t *testing.T) {
	for _, c := range []struct {
		err           error
		gone, refused bool
	}{{syscall.ESRCH, true, false}, {syscall.EPERM, false, true}, {syscall.EINVAL, false, false}} {
		err := sentOf(c.err)
		if err == nil || errors.Is(err, os.ErrProcessDone) != c.gone || errors.Is(err, fs.ErrPermission) != c.refused {
			t.Errorf("sentOf(%v) = %v (want 居ない = %v・権限が無い = %v)", c.err, err, c.gone, c.refused)
		}
	}
	if err := sentOf(nil); err != nil {
		t.Errorf("sentOf(nil) = %v", err)
	}
}
