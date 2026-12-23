//go:build unix

package outside_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-SYSINFO-PIDALIVE (real): test が起こした子を 待つ前 (止めた直後を含む) と 待った後で見る。
func TestPidAlive_TC_OUT_SYSINFO_PIDALIVE_real(t *testing.T) {
	s := outside.NewSysInfo()
	pidAliveContract(t, s)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "outside-helper", "sleep", filepath.Join(testDir(t), "ready"), "term")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	wantAlive(t, s, cmd.Process.Pid, true, "走っている子")
	_ = cmd.Process.Kill()
	wantAlive(t, s, cmd.Process.Pid, true, "止めたが 待ち終えていない子")
	_ = cmd.Wait()
	wantAlive(t, s, cmd.Process.Pid, false, "待ち終えた子")
}
