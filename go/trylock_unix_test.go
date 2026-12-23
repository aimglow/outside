//go:build darwin || linux

package outside_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-TRYLOCK (real): 別の process・process の終わり・GC・hard link・named pipe・根の外を指す symlink。

func init() { helperExtra["lock-hold"] = helperLockHold }

// helperLockHold <根> <lock の path> <支度の file> <alone|child>: 印を握り (child なら Proc.Start で子を残し) 支度の file に 子の pid (無ければ 0) を書いて眠る。
func helperLockHold(args []string) {
	f, err := outside.NewFS(args[0])
	if err != nil {
		os.Exit(80)
	}
	if _, ok, err := f.TryLock(args[1]); err != nil || !ok {
		os.Exit(81)
	}
	child := 0
	if args[3] == "child" {
		self, err := os.Executable()
		if err != nil {
			os.Exit(82)
		}
		ready := args[2] + ".child"
		p := outside.NewProc(map[string]string{"helper": self})
		child, err = p.Start(outside.Cmd{Name: "helper", Args: []string{"outside-helper", "sleep", ready, "term"}}, f, "child.log")
		if err != nil {
			os.Exit(83)
		}
		// 子が 実行 file へ入れ替わるのを待つ (起こしかけの間は 印の fd を持つ)。
		for {
			if _, err := os.Stat(ready); err == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	writeAtomic(args[2], fmt.Sprint(child))
	for {
		time.Sleep(time.Hour)
	}
}

func TestFSTryLock_TC_OUT_FS_TRYLOCK_real(t *testing.T) {
	newReal := func(t *testing.T) (string, outside.FS) {
		t.Helper()
		dir := testDir(t)
		f, err := outside.NewFS(dir)
		if err != nil {
			t.Fatal(err)
		}
		return dir, f
	}
	t.Run("契約", func(t *testing.T) {
		dir, f := newReal(t)
		other, err := outside.NewFS(dir)
		if err != nil {
			t.Fatal(err)
		}
		ro, err := outside.NewReadOnlyFS(dir)
		if err != nil {
			t.Fatal(err)
		}
		tryLockContract(t, f, other, ro)
	})
	for _, mode := range []string{"alone", "child"} {
		t.Run("別の process が握り SIGKILL で外れる ("+mode+")", func(t *testing.T) {
			dir, f := newReal(t)
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ready := filepath.Join(dir, "ready")
			cmd := exec.Command(self, "outside-helper", "lock-hold", dir, "d/l", ready, mode)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
			child := readPid(t, ready)
			if child > 0 {
				defer func() { _ = syscall.Kill(child, syscall.SIGKILL) }()
			}
			wantHeld(t, f, "d/l", "別の process が握ったまま")
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if child > 0 && !alive(child) {
				t.Fatal("残した子が居ない (子が継がない事を確かめられない)")
			}
			mustLock(t, f, "d/l")()
		})
	}
	t.Run("捨てた unlock の印は GC の後も残る", func(t *testing.T) {
		_, f := newReal(t)
		func() { mustLock(t, f, "l") }()
		for range 5 {
			runtime.GC()
			time.Sleep(10 * time.Millisecond)
		}
		wantHeld(t, f, "l", "GC の後")
	})
	t.Run("hard link 越しも 同じ実体", func(t *testing.T) {
		dir, f := newReal(t)
		unlock := mustLock(t, f, "l")
		if err := os.Link(filepath.Join(dir, "l"), filepath.Join(dir, "hard")); err != nil {
			t.Fatal(err)
		}
		wantHeld(t, f, "hard", "hard link")
		unlock()
		mustLock(t, f, "hard")()
	})
	t.Run("named pipe は 止まらずに誤り", func(t *testing.T) {
		dir, f := newReal(t)
		abs := filepath.Join(dir, "pipe")
		if err := syscall.Mkfifo(abs, 0o600); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, _, err := f.TryLock("pipe"); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Error("named pipe の TryLock が 誤りを返さない")
			}
		case <-time.After(5 * time.Second):
			t.Error("named pipe の TryLock が 5s 止まった")
			// 止まった open を 書き手を付けて放す。
			if w, err := os.OpenFile(abs, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				<-done
				w.Close()
			}
		}
	})
	t.Run("根の外を指す symlink", func(t *testing.T) {
		dir, f := newReal(t)
		out := testDir(t)
		if err := os.Symlink(filepath.Join(out, "l"), filepath.Join(dir, "out")); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := f.TryLock("out"); err == nil || ok {
			t.Errorf("根の外の TryLock = %v, %v (want 誤り)", ok, err)
		}
		if _, err := os.Lstat(filepath.Join(out, "l")); !os.IsNotExist(err) {
			t.Errorf("根の外に file を作った (%v)", err)
		}
	})
}
