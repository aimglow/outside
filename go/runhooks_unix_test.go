//go:build unix

package outside_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-PROC-RUN-HOOKS (real): helper (この test の実行 file) が 自分の pid を書いて眠る。
// OnStart の pid = helper の pid、ctx を切ると 止める前に BeforeKill が 生きている子の pid で 1 度呼ばれる。

func init() {
	helperExtra["pid-sleep"] = func(args []string) {
		writeAtomic(args[0], strconv.Itoa(os.Getpid()))
		for {
			time.Sleep(time.Hour)
		}
	}
}

// readPid は helper が書いた pid を 上限まで待って読む。
func readPid(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if data, err := os.ReadFile(path); err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatalf("pid の file = %q: %v", data, err)
			}
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatal("helper が pid を書かない")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestProc_TC_OUT_PROC_RUN_HOOKS_Real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := outside.NewProc(map[string]string{"helper": self, "quick": self})

	for _, group := range []bool{true, false} {
		t.Run(fmt.Sprintf("KillGroup=%v", group), func(t *testing.T) {
			pidFile := filepath.Join(testDir(t), "pid")
			var log hookLog
			var aliveAtKill atomic.Bool
			cmd := log.cmd("helper")
			cmd.Args = []string{"outside-helper", "pid-sleep", pidFile}
			cmd.KillGroup = group
			onKill := cmd.BeforeKill
			cmd.BeforeKill = func(pid int) {
				aliveAtKill.Store(alive(pid))
				onKill(pid)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan runOut, 1)
			go func() {
				res, err := p.Run(ctx, cmd)
				done <- runOut{res, err}
			}()
			child := readPid(t, pidFile)
			cancel()
			out := <-done
			if !out.res.Killed || !errors.Is(out.err, context.Canceled) {
				t.Errorf("Run = %+v, %v (want Killed と context.Canceled)", out.res, out.err)
			}
			started, killed := log.counts()
			if !equalInts(started, []int{child}) || !equalInts(killed, []int{child}) {
				t.Errorf("OnStart = %v・BeforeKill = %v (want 共に [%d])", started, killed, child)
			}
			if !aliveAtKill.Load() {
				t.Error("BeforeKill の時に 子が もう止まっていた (止める前に呼ばれていない)")
			}
			if !waitGone(child, 5*time.Second) {
				t.Errorf("pid %d が 止まっていない", child)
			}
		})
	}

	t.Run("BeforeKill は OnStart が戻るまで待つ", func(t *testing.T) {
		var returned, seen atomic.Bool
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ready := filepath.Join(testDir(t), "ready")
		res, err := p.Run(ctx, outside.Cmd{
			Name: "helper", Args: []string{"outside-helper", "sleep", ready, "term"},
			OnStart: func(int) {
				cancel()
				time.Sleep(200 * time.Millisecond)
				returned.Store(true)
			},
			BeforeKill: func(int) { seen.Store(returned.Load()) },
		})
		if !res.Killed || !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %+v, %v (want Killed)", res, err)
		}
		if !seen.Load() {
			t.Error("BeforeKill が OnStart の戻る前に呼ばれた")
		}
	})

	t.Run("自分で終える子・起こせない子", func(t *testing.T) {
		var log hookLog
		cmd := log.cmd("quick")
		cmd.Args = []string{"outside-helper", "exit", "3"}
		ctx, cancel := context.WithCancel(context.Background())
		res, err := p.Run(ctx, cmd)
		cancel()
		if err != nil || res.Killed || res.ExitCode != 3 {
			t.Errorf("自分で終える子の Run = %+v, %v", res, err)
		}
		if _, err := p.Run(ctx, cmd); err == nil {
			t.Error("終わった ctx の Run が 誤りでない")
		}
		if _, err := p.Run(context.Background(), log.cmd("nope")); !errors.Is(err, outside.ErrUndeclaredProgram) {
			t.Errorf("宣言に無い名前の Run = %v", err)
		}
		started, killed := log.counts()
		if len(started) != 1 || started[0] <= 0 || len(killed) != 0 {
			t.Errorf("OnStart = %v・BeforeKill = %v (want 1 回・0 回)", started, killed)
		}
		out, err := outside.NewFS(testDir(t))
		if err != nil {
			t.Fatal(err)
		}
		hooksRejected(t, p, out)
	})
}
