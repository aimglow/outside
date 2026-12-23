//go:build unix

package outside_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aimglow/outside/go"
)

func init() {
	helperExtra["inherit-outer"] = helperInheritOuter
	helperExtra["inherit-child"] = func([]string) {
		if outside.NewSysInfo().IsTTY() {
			fmt.Print("tty")
			return
		}
		b, _ := io.ReadAll(os.Stdin)
		fmt.Printf("in:%s", b)
	}
}

// helperInheritOuter は args = [none|inherit|group|session, 答えの file]。Run で子を起こし 子の答えか 誤りを file に書く。
func helperInheritOuter(args []string) {
	self, err := os.Executable()
	if err != nil {
		os.Exit(70)
	}
	c := outside.Cmd{Name: "self", Args: []string{"outside-helper", "inherit-child"}, InheritStdin: args[0] != "none", KillGroup: args[0] == "group", NewSession: args[0] == "session"}
	res, err := outside.NewProc(map[string]string{"self": self}).Run(context.Background(), c)
	answer := string(res.Stdout)
	if err != nil {
		answer = "err:" + answer
	}
	writeAtomic(args[1], answer)
}

// TC-OUT-PROC-INHERITSTDIN (real)。
func TestInheritStdin_TC_OUT_PROC_INHERITSTDIN_real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := testDir(t)
	out, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	inheritStdinContract(t, outside.NewProc(map[string]string{"self": self}), "self", out)

	answer := filepath.Join(dir, "answer")
	run := func(cmd *exec.Cmd) string {
		t.Helper()
		_ = os.Remove(answer)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", cmd.Args, err, b)
		}
		b, err := os.ReadFile(answer)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, c := range []struct{ mode, pipe, null, pty string }{
		{"none", "in:", "in:", "in:"},
		{"inherit", "in:hello", "in:", "tty"},
		{"group", "in:hello", "in:", "err:"},
		{"session", "in:hello", "in:", "err:"},
	} {
		piped := exec.Command(self, "outside-helper", "inherit-outer", c.mode, answer)
		piped.Stdin = strings.NewReader("hello")
		null := exec.Command(self, "outside-helper", "inherit-outer", c.mode, answer)
		pty := exec.Command("script", "-q", "/dev/null", self, "outside-helper", "inherit-outer", c.mode, answer)
		if runtime.GOOS == "linux" {
			pty = exec.Command("script", "-qc", fmt.Sprintf("'%s' outside-helper inherit-outer %s '%s'", self, c.mode, answer), "/dev/null")
		}
		for _, r := range []struct {
			what string
			cmd  *exec.Cmd
			want string
		}{{"pipe", piped, c.pipe}, {"/dev/null", null, c.null}, {"疑似端末", pty, c.pty}} {
			if got := run(r.cmd); got != r.want {
				t.Errorf("親の標準入力 = %s・%s の子の答え = %q (want %q)", r.what, c.mode, got, r.want)
			}
		}
	}
}
