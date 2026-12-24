//go:build unix

package outside_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

func init() { helperExtra["trap-exit"] = helperTrapExit }

// helperTrapExit は args = [支度の file, code]。SIGTERM を受けたら code で 自分から終える。
func helperTrapExit(args []string) {
	code, err := strconv.Atoi(args[1])
	if err != nil {
		os.Exit(70)
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM)
	writeAtomic(args[0], "ready")
	<-ch
	os.Exit(code)
}

// runUntilReady は helper の役 role を起こし 支度が済んだら act に子の pid を渡し Run の結果を返す。
// act の後 20 秒で終わらなければ ctx で止める (結果は Killed になり 呼び手の確かめで落ちる)。
func runUntilReady(t *testing.T, role, arg string, group bool, act func(p outside.Proc, pid int, cancel func())) (outside.Result, error) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(testDir(t), "ready")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := outside.NewProc(map[string]string{"helper": self})
	pids, done := make(chan int, 1), make(chan runOut, 1)
	go func() {
		res, err := p.Run(ctx, outside.Cmd{
			Name: "helper", Args: []string{"outside-helper", role, ready, arg},
			KillGroup: group, OnStart: func(pid int) { pids <- pid },
		})
		done <- runOut{res, err}
	}()
	waitFor(t, "子の支度", func() bool { _, err := os.Stat(ready); return err == nil })
	act(p, <-pids, cancel)
	bound := time.AfterFunc(20*time.Second, cancel)
	defer bound.Stop()
	out := <-done
	return out.res, out.err
}

// TC-OUT-PROC-SIGNALED (real): signal で死んだ子は 誤りで返り ExitCode は -1。signal を送る相手は この test が起こした子だけ。
func TestProc_TC_OUT_PROC_SIGNALED_Real(t *testing.T) {
	send := func(sig syscall.Signal) func(outside.Proc, int, func()) {
		return func(p outside.Proc, pid int, _ func()) {
			if err := p.Signal(pid, sig); err != nil {
				t.Errorf("子へ %v を送れない: %v", sig, err)
			}
		}
	}
	for _, group := range []bool{false, true} {
		for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGKILL} {
			t.Run(fmt.Sprintf("%v で死んだ子 KillGroup=%v", sig, group), func(t *testing.T) {
				if sig == syscall.SIGHUP && signal.Ignored(sig) {
					t.Skip("この process が SIGHUP を無視して起こされた (nohup 等) ため 子も継ぎ SIGHUP で死なない")
				}
				res, err := runUntilReady(t, "sleep", "term", group, send(sig))
				if err == nil || res.ExitCode != -1 || res.Killed || errors.Is(err, context.Canceled) {
					t.Errorf("Run = %+v, %v (want ctx でない誤り・ExitCode -1・Killed = false)", res, err)
				}
				var ee *exec.ExitError
				if !errors.As(err, &ee) {
					t.Fatalf("誤り = %v (want exec.ExitError を包む)", err)
				}
				if st, ok := ee.Sys().(syscall.WaitStatus); !ok || !st.Signaled() || st.Signal() != sig {
					t.Errorf("子の終わり方 = %v (want %v)", ee, sig)
				}
			})
		}
	}
	t.Run("signal を受けて自分で終えた子は その code", func(t *testing.T) {
		res, err := runUntilReady(t, "trap-exit", "5", false, send(syscall.SIGTERM))
		if err != nil || res.ExitCode != 5 || res.Killed {
			t.Errorf("Run = %+v, %v (want ExitCode 5・誤り無し)", res, err)
		}
	})
	t.Run("ctx で止めた子が code を返しても ExitCode に入れない", func(t *testing.T) {
		// KillGroup は SIGTERM から始めるので 子は 5 で終える。
		res, err := runUntilReady(t, "trap-exit", "5", true, func(_ outside.Proc, _ int, cancel func()) { cancel() })
		if !errors.Is(err, context.Canceled) || res.ExitCode != -1 || !res.Killed {
			t.Errorf("Run = %+v, %v (want context.Canceled・ExitCode -1・Killed)", res, err)
		}
	})
}
