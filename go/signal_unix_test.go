//go:build unix

package outside_test

import (
	"fmt"
	"io/fs"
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

// TC-OUT-PROC-SIGNAL (real): test が起こした子だけへ SIGTERM を送る。他の番号へは 既定で無視される SIGURG だけを使う。
func TestSignal_TC_OUT_PROC_SIGNAL_real(t *testing.T) {
	p := outside.NewProc(nil)
	signalContract(t, p, os.Getpid(), syscall.SIGURG)

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(testDir(t), "ready")
	cmd := exec.Command(self, "outside-helper", "sleep", ready, "term")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	waitFor(t, "子の支度", func() bool { _, err := os.Stat(ready); return err == nil })
	if err := p.Signal(cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	// 届いていなければ 10 秒で SIGKILL になり 下の確かめで落ちる (待ち続けない)。
	bound := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
	_ = cmd.Wait()
	bound.Stop()
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !st.Signaled() || st.Signal() != syscall.SIGTERM {
		t.Errorf("子の終わり方 = %v (want SIGTERM)", cmd.ProcessState)
	}
	wantSignalErr(t, "待ち終えた子", p.Signal(cmd.Process.Pid, syscall.SIGTERM), os.ErrProcessDone)

	if runtime.GOOS == "darwin" && os.Getuid() != 0 {
		wantSignalErr(t, "root の process", p.Signal(rootPid(t), syscall.SIGURG), fs.ErrPermission)
	}
}

// rootPid は root の process の番号を 1 つ返す (1 は送る前に落ちるので 除く)。
func rootPid(t *testing.T) int {
	t.Helper()
	out, err := exec.Command("ps", "-axo", "pid=,uid=").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		var pid, uid int
		if n, _ := fmt.Sscan(line, &pid, &uid); n == 2 && uid == 0 && pid > 1 {
			return pid
		}
	}
	t.Fatal("root の process が 1 つも見えない")
	return 0
}

// TC-OUT-PROC-SIGNAL (real の group): 新しい group の子と孫が 1 回で止まり 消えた group は 居ない。
func TestSignalGroup_TC_OUT_PROC_SIGNAL_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(testDir(t), "pids")
	cmd := exec.Command(self, "outside-helper", "spawn", pidFile, "term")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-pgid, syscall.SIGKILL); _ = cmd.Wait() })
	var child, grandchild int
	waitFor(t, "子と孫の支度", func() bool {
		b, err := os.ReadFile(pidFile)
		n, _ := fmt.Sscan(string(b), &child, &grandchild)
		return err == nil && n == 2
	})
	p, sys := outside.NewProc(nil), outside.NewSysInfo()
	if err := p.SignalGroup(pgid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	bound := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
	_ = cmd.Wait()
	bound.Stop()
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || st.Signal() != syscall.SIGTERM {
		t.Errorf("子の終わり方 = %v (want SIGTERM)", cmd.ProcessState)
	}
	waitFor(t, "孫の終わり", func() bool { alive, err := sys.PidAlive(grandchild); return err == nil && !alive })
	wantSignalErr(t, "消えた group", p.SignalGroup(pgid, syscall.SIGTERM), os.ErrProcessDone)
}
