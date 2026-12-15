//go:build unix

package outside_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-STOPSIGNAL (real): signal は この test の process 自身へ送る (受けている間は process が終わらない事も 同時に確かめる)。
// stop の後に 既定の終わり方へ戻る事は 子 (この test の実行 file) で確かめる (この process で確かめると test が終わる)。

func init() {
	helperExtra["stopsignal-after-stop"] = helperStopSignalAfterStop
	helperExtra["hangup-after-stop"] = helperHangupAfterStop
}

// helperHangupAfterStop は args = [ignore|default]。ignore なら 先に SIGHUP を無視する (nohup・Detach の形)。
// WatchWithHangup を 2 つ並べ 自分へ SIGHUP を送って受け (無視していても受ける)、1 つ目の stop の後は まだ無視に戻らない事を
// 2 つ目の stop の後は 前の扱いに戻る事を 自分へ SIGHUP を送って確かめる。生き残れば exit 0 (無視に戻った)。
func helperHangupAfterStop(args []string) {
	if args[0] == "ignore" {
		signal.Ignore(syscall.SIGHUP)
	}
	ss := outside.NewStopSignal()
	a, stopA := ss.WatchWithHangup(context.Background())
	_, stopB := ss.WatchWithHangup(context.Background())
	_ = syscall.Kill(os.Getpid(), syscall.SIGHUP)
	select {
	case <-a.Done():
	case <-time.After(stopWait):
		os.Exit(80)
	}
	stopA()
	if signal.Ignored(syscall.SIGHUP) {
		os.Exit(81)
	}
	stopB()
	if signal.Ignored(syscall.SIGHUP) != (args[0] == "ignore") {
		os.Exit(82)
	}
	_ = syscall.Kill(os.Getpid(), syscall.SIGHUP)
	time.Sleep(300 * time.Millisecond)
	os.Exit(0)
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

func TestStopSignal_TC_OUT_STOPSIGNAL_hangup_real(t *testing.T) {
	hangupContract(t, outside.NewStopSignal(), func(sig os.Signal) {
		if err := syscall.Kill(os.Getpid(), sig.(syscall.Signal)); err != nil {
			t.Fatal(err)
		}
	})

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// 無視していた子は stop の後も SIGHUP で終わらない。
	if out, err := exec.Command(self, "outside-helper", "hangup-after-stop", "ignore").CombinedOutput(); err != nil {
		t.Errorf("無視していた子 = %v %s (want exit 0 = 無視に戻った)", err, out)
	}
	// 無視していなかった子は stop の後 SIGHUP で終わる。
	err = exec.Command(self, "outside-helper", "hangup-after-stop", "default").Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("無視していなかった子 = %v (want SIGHUP で終わる)", err)
	}
	if ws, ok := ee.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGHUP {
		t.Errorf("無視していなかった子の終わり = %v (want SIGHUP で終わった状態)", ee)
	}
}
