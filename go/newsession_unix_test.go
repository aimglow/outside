//go:build darwin || linux

package outside_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-PROC-NEW-SESSION (real): helper は この test の実行 file。

func init() {
	helperExtra["session-report"] = helperSessionReport
	helperExtra["session-outer"] = helperSessionOuter
}

// getsid は pid の session の番号 (0 = 自分)。
func getsid(pid int) int {
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	if errno != 0 {
		return -1
	}
	return int(sid)
}

// hasTTY は 制御端末 (/dev/tty) を開けるか。
func hasTTY() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// helperSessionReport は pid・session・process group・/dev/tty を開けるか・標準入力の中身を書き exit 3 で終える。
func helperSessionReport([]string) {
	pgid, _ := syscall.Getpgid(0)
	in, _ := io.ReadAll(os.Stdin)
	fmt.Printf("pid=%d sid=%d pgid=%d tty=%v in=%s\n", os.Getpid(), getsid(0), pgid, hasTTY(), in)
	fmt.Fprint(os.Stderr, "err-line")
	os.Exit(3)
}

// helperSessionOuter は 自分が 制御端末を持つかを書き、session-report を NewSession = false と true で起こして 答えを書く。
func helperSessionOuter([]string) {
	self, err := os.Executable()
	if err != nil {
		os.Exit(70)
	}
	fmt.Printf("outer tty=%v\n", hasTTY())
	p := outside.NewProc(map[string]string{"helper": self})
	for _, on := range []bool{false, true} {
		res, err := p.Run(context.Background(), outside.Cmd{Name: "helper", Args: []string{"outside-helper", "session-report"}, Stdin: []byte("x"), NewSession: on})
		fmt.Printf("new=%v err=%v %s", on, err, res.Stdout)
	}
}

type sessionReport struct {
	pid, sid, pgid int
	tty            bool
	in             string
}

func parseSessionReport(t *testing.T, out []byte) sessionReport {
	t.Helper()
	var r sessionReport
	if _, err := fmt.Sscanf(string(out), "pid=%d sid=%d pgid=%d tty=%t in=%s\n", &r.pid, &r.sid, &r.pgid, &r.tty, &r.in); err != nil {
		t.Fatalf("helper の答え = %q: %v", out, err)
	}
	return r
}

func TestProc_TC_OUT_PROC_NEW_SESSION_Real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := outside.NewProc(map[string]string{"helper": self})

	t.Run("新しい session の頭で起き 入出力と終了 code は false と同じ", func(t *testing.T) {
		mine := getsid(0)
		if mine <= 0 {
			t.Fatalf("自分の session = %d", mine)
		}
		for _, c := range []struct{ session, group bool }{{false, false}, {false, true}, {true, false}, {true, true}} {
			res, err := p.Run(context.Background(), outside.Cmd{
				Name: "helper", Args: []string{"outside-helper", "session-report"}, Stdin: []byte("hello"),
				NewSession: c.session, KillGroup: c.group,
			})
			if err != nil || res.Killed || res.ExitCode != 3 || string(res.Stderr) != "err-line" {
				t.Errorf("%+v の Run = %+v, %v (want exit 3 と err-line)", c, res, err)
				continue
			}
			r := parseSessionReport(t, res.Stdout)
			if r.in != "hello" {
				t.Errorf("%+v の標準入力 = %q", c, r.in)
			}
			if c.session {
				if r.sid != r.pid || r.pgid != r.pid || r.sid == mine || r.tty {
					t.Errorf("%+v の子 = %+v (want session = group = pid・親の session %d と違う・tty 無し)", c, r, mine)
				}
			} else if r.sid != mine {
				t.Errorf("%+v の子の session = %d (want 親と同じ %d)", c, r.sid, mine)
			}
		}
	})

	t.Run("制御端末を持つ親から起こしても /dev/tty を開けない", func(t *testing.T) {
		var pty *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			pty = exec.Command("script", "-q", "/dev/null", self, "outside-helper", "session-outer")
		case "linux":
			pty = exec.Command("script", "-qc", self+" outside-helper session-outer", "/dev/null")
		}
		raw, err := pty.Output()
		if err != nil {
			t.Fatalf("%v: %v", pty.Args, err)
		}
		out := string(raw)
		if !strings.Contains(out, "outer tty=true") {
			t.Fatalf("pty の中の親が 制御端末を持たない (確かめが成り立たない): %q", out)
		}
		seen := map[string]string{}
		for _, line := range strings.Split(out, "\n") {
			for _, on := range []string{"new=false", "new=true"} {
				if i := strings.Index(line, on+" err=<nil> "); i >= 0 {
					seen[on] = line[i:]
				}
			}
		}
		if !strings.Contains(seen["new=false"], "tty=true") {
			t.Errorf("NewSession = false の子 = %q (want tty=true)", seen["new=false"])
		}
		if !strings.Contains(seen["new=true"], "tty=false") {
			t.Errorf("NewSession = true の子 = %q (want tty=false)", seen["new=true"])
		}
	})

	for _, mode := range []string{"term", "ignore"} {
		t.Run("KillGroup と一緒でも孫まで止まる ("+mode+")", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			child, grandchild, done := startSpawnCmd(t, ctx, mode, outside.Cmd{NewSession: true, KillGroup: true, KillGrace: 300 * time.Millisecond})
			if c, g := getsid(child), getsid(grandchild); c != child || g != child {
				t.Errorf("session = 子 %d・孫 %d (want どちらも子の pid %d)", c, g, child)
			}
			cancel()
			out := <-done
			if !out.res.Killed || !errors.Is(out.err, context.Canceled) {
				t.Errorf("Run = %+v, %v (want Killed と context.Canceled)", out.res, out.err)
			}
			for _, pid := range []int{child, grandchild} {
				if !waitGone(pid, 5*time.Second) {
					t.Errorf("pid %d が 止まっていない", pid)
				}
			}
		})
	}

	t.Run("NewSession だけの子も ctx の終わりで止まる", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		res, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "sleep", filepath.Join(testDir(t), "ready"), "term"}, NewSession: true})
		if !res.Killed || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Run = %+v, %v (want Killed と context.DeadlineExceeded)", res, err)
		}
	})
}
