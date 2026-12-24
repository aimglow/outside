//go:build darwin

package outside_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// spawnFor は path を 環境 env・作業 dir で起こし 支度の file が書かれるまで待つ。終わりに止める。
func spawnFor(t *testing.T, cmd *exec.Cmd) *exec.Cmd {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd
}

// sleeper は helper の sleep 役の Cmd と 支度の file を返す。argv0 が空の文字でも よい。
func sleeper(t *testing.T, exe, argv0 string, env []string) (*exec.Cmd, func()) {
	t.Helper()
	ready := filepath.Join(testDir(t), "ready")
	cmd := &exec.Cmd{Path: exe, Args: []string{argv0, "outside-helper", "sleep", ready, "term"}, Env: env}
	return cmd, func() {
		waitFor(t, "子の支度", func() bool { _, err := os.Stat(ready); return err == nil })
	}
}

func infoOf(t *testing.T, p outside.ProcTable, pid int) (outside.ProcInfo, bool) {
	t.Helper()
	list, err := p.List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(x outside.ProcInfo) bool { return x.PID == pid })
	if i < 0 {
		return outside.ProcInfo{}, false
	}
	return list[i], true
}

// TC-OUT-PROCTABLE (real): test が起こした子と この process・process 1 だけを名指して読む。
func TestProcTable_TC_OUT_PROCTABLE_Real(t *testing.T) {
	p := outside.NewProcTable()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for k, v := range procEnv {
		env = append(env, k+"="+v)
	}

	t.Run("走っている子・終わったが待たれていない子・待ち終えた子", func(t *testing.T) {
		// 名が 16 byte で切れる長さの実行 file。
		long := filepath.Join(testDir(t), "a-very-long-program-name")
		copyFile(t, self, long)
		dir, err := filepath.EvalSymlinks(testDir(t))
		if err != nil {
			t.Fatal(err)
		}
		cmd, ready := sleeper(t, long, long, env)
		cmd.Dir, cmd.SysProcAttr = dir, &syscall.SysProcAttr{Setsid: true}
		before := time.Now().Truncate(time.Microsecond)
		spawnFor(t, cmd)
		after := time.Now()
		ready()
		pid := cmd.Process.Pid
		got := procTableContract(t, p, procWant{pid: pid, ppid: os.Getpid(), pgid: pid, sid: pid, uid: os.Geteuid(), name: filepath.Base(long), cwd: dir})
		if got.Start.Before(before) || got.Start.After(after) {
			t.Errorf("Start = %v (want %v と %v の間)", got.Start, before, after)
		}

		_ = cmd.Process.Kill()
		waitFor(t, "子の終わり", func() bool { z, ok := infoOf(t, p, pid); return ok && z.Exited })
		z, _ := infoOf(t, p, pid)
		if !z.Start.Equal(got.Start) || z.PPID != os.Getpid() {
			t.Errorf("待たれていない子 = %+v (want Start %v)", z, got.Start)
		}
		if _, err := z.SID.Get(); !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("待たれていない子の SID = %v", err)
		}
		if _, err := z.CPU.Get(); !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("待たれていない子の CPU = %v", err)
		}
		doneContract(t, p, got.ProcID, "待たれていない子")
		_ = cmd.Wait()
		if _, ok := infoOf(t, p, pid); ok {
			t.Error("待ち終えた子が List に居る")
		}
		doneContract(t, p, got.ProcID, "待ち終えた子")
	})

	t.Run("環境の見え方", func(t *testing.T) {
		envOf := func(cmd *exec.Cmd) (map[string]string, error) {
			info, ok := infoOf(t, p, cmd.Process.Pid)
			if !ok {
				t.Fatal("子が List に居ない")
			}
			return p.EnvOf(info.ProcID, "PT_FOO")
		}
		// 先頭の引数が空の文字でも 最初の環境変数を 取りこぼさない。
		cmd, ready := sleeper(t, self, "", []string{"PT_FOO=first"})
		spawnFor(t, cmd)
		ready()
		if got, err := envOf(cmd); err != nil || got["PT_FOO"] != "first" {
			t.Errorf("先頭の引数が空の子の EnvOf = %v, %v", got, err)
		}
		// 環境が 1 つも無い process は 名が無い。OS 付属の binary は 見せない。
		cmd, ready = sleeper(t, self, self, []string{})
		spawnFor(t, cmd)
		ready()
		if got, err := envOf(cmd); err != nil || got == nil || len(got) != 0 {
			t.Errorf("環境が空の子の EnvOf = %v, %v (want 空の map)", got, err)
		}
		// 標準入力が閉じるまで 何もしない OS の program。
		hidden := &exec.Cmd{Path: "/bin/cat", Args: []string{"cat"}, Env: env}
		in, err := hidden.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := hidden.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		spawnFor(t, hidden)
		// 1 byte が返れば exec は済んでいる。
		if _, err := in.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(out, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		if got, err := envOf(hidden); !errors.Is(err, outside.ErrEnvHidden) || got != nil || strings.Contains(err.Error(), secretValue) {
			t.Errorf("OS の program の EnvOf = %v, %v (want ErrEnvHidden)", got, err)
		}
	})

	t.Run("他の user の process", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root は 他の user の process も読める")
		}
		one, ok := infoOf(t, p, 1)
		if !ok || one.UID != 0 {
			t.Fatalf("process 1 = %+v, %v", one, ok)
		}
		if _, err := one.CPU.Get(); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("process 1 の CPU = %v (want fs.ErrPermission)", err)
		}
		dirs, err := p.Cwds([]outside.ProcID{one.ProcID})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dirs[0].Get(); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("process 1 の作業 dir = %v (want fs.ErrPermission)", err)
		}
		if _, err := p.EnvOf(one.ProcID, "PT_FOO"); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("process 1 の EnvOf = %v (want fs.ErrPermission)", err)
		}
	})

	t.Run("CPU は getrusage と合う", func(t *testing.T) {
		usage := func() time.Duration {
			var r syscall.Rusage
			if err := syscall.Getrusage(syscall.RUSAGE_SELF, &r); err != nil {
				t.Fatal(err)
			}
			return time.Duration(r.Utime.Nano() + r.Stime.Nano())
		}
		for base := usage(); usage()-base < 100*time.Millisecond; {
		}
		lo := usage()
		me, ok := infoOf(t, p, os.Getpid())
		hi := usage()
		cpu, err := me.CPU.Get()
		if slack := 20 * time.Millisecond; !ok || err != nil || cpu < lo-slack || cpu > hi+slack {
			t.Errorf("CPU = %v, %v (want %v から %v の間、前後 20ms まで)", cpu, err, lo, hi)
		}
	})
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o755); err != nil {
		t.Fatal(err)
	}
}
