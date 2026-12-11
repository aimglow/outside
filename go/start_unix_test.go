//go:build unix

package outside_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-PROC-START・TC-OUT-SESSION-DETACH (real): helper は この test の実行 file。

func init() {
	helperExtra["start-child"] = helperStartChild
	helperExtra["detach"] = helperDetach
}

// stdinState は 標準入力を 1 回読み すぐ EOF なら eof を返す。
func stdinState() string {
	n, err := os.Stdin.Read(make([]byte, 8))
	if n == 0 && errors.Is(err, io.EOF) {
		return "eof"
	}
	return fmt.Sprintf("n=%d err=%v", n, err)
}

// helperStartChild <印の path>: pid・process group・標準入力を書き 印が置かれるまで待って 終わる。
func helperStartChild(args []string) {
	pgid, _ := syscall.Getpgid(0)
	fmt.Printf("pid:%d pgid:%d stdin:%s\n", os.Getpid(), pgid, stdinState())
	fmt.Fprintln(os.Stderr, "err-line")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(args[0]); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	os.Exit(5)
}

// helperDetach <根>: Detach の後に 書き・標準入力を読み・自分へ SIGHUP を送り・また書く。
func helperDetach(args []string) {
	out, err := outside.NewFS(args[0])
	if err != nil {
		os.Exit(6)
	}
	if err := outside.NewSession().Detach(out, "d/d.log"); err != nil {
		fmt.Println("detach:", err)
		os.Exit(7)
	}
	fmt.Println("out-after")
	fmt.Fprintln(os.Stderr, "err-after")
	fmt.Println("stdin:" + stdinState())
	_ = syscall.Kill(os.Getpid(), syscall.SIGHUP)
	time.Sleep(200 * time.Millisecond)
	fmt.Println("alive")
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("10s の内に %s にならない", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestProcStart_TC_OUT_PROC_START_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := testDir(t)
	out, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := out.WriteFile("logs/out.log", []byte("before\n")); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(dir, "release")
	p := outside.NewProc(map[string]string{"helper": self})
	pid, err := p.Start(outside.Cmd{Name: "helper", Args: []string{"outside-helper", "start-child", release}}, out, "logs/out.log")
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("Start が戻った時 子が居ない (待たずに戻っていない): %v", err)
	}
	read := func() string {
		b, _ := out.ReadFile("logs/out.log")
		return string(b)
	}
	waitFor(t, "子の出力が file に届く", func() bool { return strings.Contains(read(), "err-line") })
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "子が終わる", func() bool { return syscall.Kill(pid, 0) != nil })
	got := read()
	want := fmt.Sprintf("pid:%d pgid:%d stdin:eof\n", pid, pid)
	if !strings.HasPrefix(got, "before\n") || !strings.Contains(got, want) || !strings.Contains(got, "err-line\n") {
		t.Errorf("file = %q (want 前の行の後に %q と err-line)", got, want)
	}
}

func TestSessionDetach_TC_OUT_SESSION_DETACH_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := testDir(t)
	cmd := exec.Command(self, "outside-helper", "detach", dir)
	cmd.Stdin = strings.NewReader("data")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("Detach の後の子 = %v (SIGHUP で終わったか)\nstdout %q stderr %q", err, stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("Detach の後の出力が 親の pipe に来た: stdout %q stderr %q", stdout.String(), stderr.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, "d", "d.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"out-after\n", "err-after\n", "stdin:eof\n", "alive\n"} {
		if !strings.Contains(string(b), line) {
			t.Errorf("file = %q に %q が無い", b, line)
		}
	}
}
