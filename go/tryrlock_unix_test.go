//go:build darwin || linux

package outside_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-TRYRLOCK (real): 契約・直の flock・別の process・GC・読めない file・named pipe。
func TestFSTryRLock_TC_OUT_FS_TRYRLOCK_real(t *testing.T) {
	newReal := func(t *testing.T) (string, outside.FS) {
		t.Helper()
		dir := testDir(t)
		f, err := outside.NewFS(dir)
		mustOK(t, err)
		return dir, f
	}
	t.Run("契約", func(t *testing.T) {
		dir, f := newReal(t)
		other, err := outside.NewFS(dir)
		mustOK(t, err)
		ro, err := outside.NewReadOnlyFS(dir)
		mustOK(t, err)
		tryRLockContract(t, f, other, ro)
	})
	t.Run("直の flock と取り合う", func(t *testing.T) {
		dir, f := newReal(t)
		mustOK(t, f.WriteFile("l", nil))
		raw, err := os.Open(filepath.Join(dir, "l"))
		mustOK(t, err)
		defer raw.Close()
		fd := int(raw.Fd())
		mustOK(t, syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB))
		wantRHeld(t, f, "l", "LOCK_EX の間")
		mustOK(t, syscall.Flock(fd, syscall.LOCK_UN), syscall.Flock(fd, syscall.LOCK_SH|syscall.LOCK_NB))
		u := mustRLock(t, f, "l")
		mustOK(t, syscall.Flock(fd, syscall.LOCK_UN))
		if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != syscall.EWOULDBLOCK {
			t.Errorf("TryRLock の間の LOCK_EX = %v (want EWOULDBLOCK)", err)
		}
		u()
		mustOK(t, syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB))
	})
	t.Run("別の process が排他を握り SIGKILL で外れる", func(t *testing.T) {
		dir, f := newReal(t)
		self, err := os.Executable()
		mustOK(t, err)
		ready := filepath.Join(dir, "ready")
		cmd := exec.Command(self, "outside-helper", "lock-hold", dir, "d/l", ready, "alone")
		mustOK(t, cmd.Start())
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		readPid(t, ready)
		wantRHeld(t, f, "d/l", "別の process が握ったまま")
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		mustRLock(t, f, "d/l")()
	})
	t.Run("捨てた unlock の印は GC の後も残る", func(t *testing.T) {
		_, f := newReal(t)
		mustOK(t, f.WriteFile("l", nil))
		func() { mustRLock(t, f, "l") }()
		for range 5 {
			runtime.GC()
			time.Sleep(10 * time.Millisecond)
		}
		wantHeld(t, f, "l", "GC の後")
	})
	t.Run("読めない file", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root は 権限の bit で止まらない")
		}
		dir, f := newReal(t)
		mustOK(t, f.WriteFile("l", nil), os.Chmod(filepath.Join(dir, "l"), 0o200))
		wantRErr(t, f, "l", fs.ErrPermission)
	})
	t.Run("named pipe は 止まらずに誤り", func(t *testing.T) {
		dir, f := newReal(t)
		abs := filepath.Join(dir, "pipe")
		mustOK(t, syscall.Mkfifo(abs, 0o600))
		done := make(chan error, 1)
		go func() { _, _, err := f.TryRLock("pipe"); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Error("named pipe の TryRLock が 誤りを返さない")
			}
		case <-time.After(5 * time.Second):
			t.Error("named pipe の TryRLock が 5s 止まった")
			if w, err := os.OpenFile(abs, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				<-done
				w.Close()
			}
		}
	})
}
