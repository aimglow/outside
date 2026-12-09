//go:build unix

package outside_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-STOPSIGNAL (real): signal は この test の process 自身へ送る (受けている間は process が終わらない事も 同時に確かめる)。
// stop の後に 既定の終わり方へ戻る事は 子 (この test の実行 file) で確かめる (この process で確かめると test が終わる)。

func init() {
	helperExtra["stopsignal-after-stop"] = helperStopSignalAfterStop
}

// helperStopSignalAfterStop は Watch・stop の後に 自分へ SIGTERM を送る。既定の終わり方に戻っていれば ここで終わり 下の exit に届かない。
func helperStopSignalAfterStop([]string) {
	_, stop := outside.NewStopSignal().Watch(context.Background())
	stop()
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	time.Sleep(stopWait)
	os.Exit(7)
}

func TestStopSignal_TC_OUT_STOPSIGNAL_real(t *testing.T) {
	stopSignalContract(t, outside.NewStopSignal(), func(sig os.Signal) {
		if err := syscall.Kill(os.Getpid(), sig.(syscall.Signal)); err != nil {
			t.Fatal(err)
		}
	})

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	err = exec.Command(self, "outside-helper", "stopsignal-after-stop").Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("stop の後の子 = %v (want SIGTERM で終わる)", err)
	}
	if ws, ok := ee.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Errorf("stop の後の子の終わり = %v (want SIGTERM で終わった状態)", ee)
	}
}
