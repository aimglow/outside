//go:build unix

package outside_test

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-PROC-EXEC (real): 子 (この test の実行 file) が pid を書いてから Exec で helper に置き換わる。
// TC-OUT-SYSINFO-ISTTY (real): 子の標準入力を /dev/null・pipe・pty にして IsTTY を読む。

func init() {
	helperExtra["exec-into"] = helperExecInto
	helperExtra["exec-report"] = helperExecReport
	helperExtra["istty"] = func([]string) { fmt.Print(outside.NewSysInfo().IsTTY()) }
}

func helperExecInto([]string) {
	fmt.Fprintf(os.Stderr, "pid:%d\n", os.Getpid())
	self, err := os.Executable()
	if err != nil {
		os.Exit(8)
	}
	p := outside.NewProc(map[string]string{"helper": self})
	err = p.Exec(outside.Cmd{Name: "helper", Args: []string{"outside-helper", "exec-report"}, Env: []string{"C=3"}, Unset: []string{"B"}})
	fmt.Fprintf(os.Stderr, "置き換わらずに戻った: %v\n", err)
	os.Exit(9)
}

func helperExecReport([]string) {
	_, b := os.LookupEnv("B")
	fmt.Printf("pid:%d A=%s B=%v C=%s", os.Getpid(), os.Getenv("A"), b, os.Getenv("C"))
}

func TestProcExec_TC_OUT_PROC_EXEC_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "outside-helper", "exec-into")
	cmd.Env = append(os.Environ(), "A=1", "B=2")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("子 = %v\nstdout %q\nstderr %q", err, stdout.String(), stderr.String())
	}
	before := strings.TrimSpace(stderr.String())
	if !strings.HasPrefix(before, "pid:") {
		t.Fatalf("置き換わる前の pid が無い: %q", before)
	}
	want := before + " A=1 B=false C=3"
	if got := stdout.String(); got != want {
		t.Errorf("置き換わった後 = %q (want %q = 同じ pid・A を継ぎ・B を外し・C を足す)", got, want)
	}
}

func TestSysInfoIsTTY_TC_OUT_SYSINFO_ISTTY(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(cmd *exec.Cmd) string {
		t.Helper()
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v", cmd.Args, err)
		}
		return strings.TrimSpace(string(out))
	}
	devnull := exec.Command(self, "outside-helper", "istty") // Stdin が nil = /dev/null
	if got := run(devnull); got != "false" {
		t.Errorf("標準入力 = /dev/null の IsTTY = %s (want false)", got)
	}
	pipe := exec.Command(self, "outside-helper", "istty")
	pipe.Stdin = strings.NewReader("x")
	if got := run(pipe); got != "false" {
		t.Errorf("標準入力 = pipe の IsTTY = %s (want false)", got)
	}
	var pty *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		pty = exec.Command("script", "-q", "/dev/null", self, "outside-helper", "istty")
	case "linux":
		pty = exec.Command("script", "-qc", self+" outside-helper istty", "/dev/null")
	default:
		t.Fatalf("pty を開く script(1) の形を この OS (%s) で持たない", runtime.GOOS)
	}
	if got := run(pty); !strings.Contains(got, "true") {
		t.Errorf("標準入力 = pty の IsTTY = %q (want true)", got)
	}
}
