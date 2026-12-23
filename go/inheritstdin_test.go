package outside_test

import (
	"context"
	"strings"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-INHERITSTDIN (real と mock に共通の契約): 一緒に渡せない組と 使えない口は 子を起こさず誤り。
func inheritStdinContract(t *testing.T, p outside.Proc, name string, out outside.FS) {
	t.Helper()
	// 確かめが壊れて起きた時 (Exec は この process が置き換わる) に test が通らないよう 0 でない exit で終わる役を名乗らせる。
	args := []string{"outside-helper", "exit", "9"}
	for what, c := range map[string]outside.Cmd{
		"Stdin":       {Name: name, Args: args, InheritStdin: true, Stdin: []byte("x")},
		"空の Stdin":    {Name: name, Args: args, InheritStdin: true, Stdin: []byte{}},
		"StdinReader": {Name: name, Args: args, InheritStdin: true, StdinReader: strings.NewReader("x")},
	} {
		if _, err := p.Run(context.Background(), c); err == nil || !strings.Contains(err.Error(), "InheritStdin") {
			t.Errorf("InheritStdin と %s の Run = %v (want 誤り)", what, err)
		}
	}
	if err := p.Exec(outside.Cmd{Name: name, Args: args, InheritStdin: true}); err == nil {
		t.Error("InheritStdin の Exec が 誤りにならない")
	}
	if _, err := p.Start(outside.Cmd{Name: name, Args: args, InheritStdin: true}, out, "log"); err == nil {
		t.Error("InheritStdin の Start が 誤りにならない")
	}
}

func TestInheritStdin_TC_OUT_PROC_INHERITSTDIN_mock(t *testing.T) {
	out, err := outsidemock.NewFS(nil)
	if err != nil {
		t.Fatal(err)
	}
	programs := map[string]func(outside.Cmd) outside.Result{"p": nil}
	inheritStdinContract(t, outsidemock.NewProc(programs), "p", out)
	cmds := []outside.Cmd{
		{Name: "p", InheritStdin: true},
		{Name: "p", InheritStdin: true, KillGroup: true},
		{Name: "p", InheritStdin: true, NewSession: true},
	}
	plain, tty := outsidemock.NewProc(programs), outsidemock.NewProc(programs).WithTerminalStdin()
	for i, c := range cmds {
		if _, err := plain.Run(context.Background(), c); err != nil {
			t.Errorf("端末でない親の Run(%+v) = %v", c, err)
		}
		if _, err := tty.Run(context.Background(), c); (err != nil) != (i > 0) {
			t.Errorf("端末の親の Run(%+v) = %v (want KillGroup・NewSession と一緒の時だけ誤り)", c, err)
		}
	}
	for i, c := range plain.Cmds() {
		if !c.InheritStdin {
			t.Errorf("Cmds()[%d] に InheritStdin が残っていない", i)
		}
	}
}
