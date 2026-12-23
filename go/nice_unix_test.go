//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package outside_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/aimglow/outside/go"
)

// niceOf は ps が答える pid の nice。
func niceOf(t *testing.T, pid int) int {
	t.Helper()
	out, err := exec.Command("ps", "-o", "nice=", "-p", strconv.Itoa(pid)).Output()
	var nice int
	if _, serr := fmt.Sscan(string(out), &nice); err != nil || serr != nil {
		t.Fatalf("pid %d の nice が読めない: %q, %v, %v", pid, out, err, serr)
	}
	return nice
}

// TC-OUT-PROC-NICE (real): test が起こした子と孫だけを変え ps で読む。
func TestSetNice_TC_OUT_PROC_NICE_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mine := niceOf(t, os.Getpid())
	low, mid, high := mine+1, mine+2, mine+4
	if high > 19 {
		t.Fatalf("この test の nice が %d (15 以下で走らせる: 子の値を 3 段 上げられない)", mine)
	}
	pidFile := filepath.Join(testDir(t), "pids")
	cmd := exec.Command(self, "outside-helper", "spawn", pidFile, "term")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	stop := func() { _ = syscall.Kill(-pgid, syscall.SIGKILL); _ = cmd.Wait() }
	t.Cleanup(stop)
	var child, grandchild int
	waitFor(t, "子と孫の支度", func() bool {
		b, err := os.ReadFile(pidFile)
		n, _ := fmt.Sscan(string(b), &child, &grandchild)
		return err == nil && n == 2
	})
	p := outside.NewProc(nil)
	niceContract(t, p, child)
	want := func(what string, c, g int) {
		t.Helper()
		if gotC, gotG, me := niceOf(t, child), niceOf(t, grandchild), niceOf(t, os.Getpid()); gotC != c || gotG != g || me != mine {
			t.Errorf("%s の nice = 子 %d・孫 %d・自分 %d (want %d・%d・%d)", what, gotC, gotG, me, c, g, mine)
		}
	}
	want("番号と nice の誤りの後", mine, mine)
	if err := p.SetNice(child, mid); err != nil {
		t.Fatal(err)
	}
	want("SetNice の後", mid, mine)
	if err := p.SetNiceGroup(pgid, high); err != nil {
		t.Fatal(err)
	}
	want("SetNiceGroup の後", high, high)
	if os.Getuid() != 0 {
		wantSignalErr(t, "値を小さくする SetNice", p.SetNice(child, low), fs.ErrPermission)
		want("値を小さくできなかった後", high, high)
	}
	stop()
	wantSignalErr(t, "待ち終えた子", p.SetNice(child, high), os.ErrProcessDone)
}
