package outside_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-EXEC (誤りの組): real と mock が 同じ Cmd で 置き換えずに 誤りを返す。
// real は この process で撃つ (誤りの組は 置き換えの前に止まる = この test の process は 置き換わらない)。

var execBadCmds = map[string]outside.Cmd{
	"Dir":         {Name: "helper", Dir: "x"},
	"Stdin":       {Name: "helper", Stdin: []byte("s")},
	"StdoutLimit": {Name: "helper", StdoutLimit: 1},
	"KillGroup":   {Name: "helper", KillGroup: true},
	"KillGrace":   {Name: "helper", KillGrace: 1},
	"NewSession":  {Name: "helper", NewSession: true},
	"Stdout":      {Name: "helper", Stdout: &bytes.Buffer{}},
	"Stderr":      {Name: "helper", Stderr: &bytes.Buffer{}},
}

func execErrContract(t *testing.T, p outside.Proc) {
	t.Helper()
	if err := p.Exec(outside.Cmd{Name: "other"}); !errors.Is(err, outside.ErrUndeclaredProgram) {
		t.Errorf("宣言に無い名前の Exec = %v (want ErrUndeclaredProgram)", err)
	}
	for field, c := range execBadCmds {
		if err := p.Exec(c); err == nil {
			t.Errorf("%s を渡した Exec が 誤りを返さない", field)
		}
	}
}

func TestProcExec_TC_OUT_PROC_EXEC_errors(t *testing.T) {
	t.Run("real", func(t *testing.T) {
		execErrContract(t, outside.NewProc(map[string]string{"helper": "/nonexistent/helper"}))
	})
	t.Run("mock", func(t *testing.T) {
		p := outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{"helper": nil})
		execErrContract(t, p)
		if got := p.Execs(); len(got) != 0 {
			t.Errorf("誤りの Exec を記録した: %v", got)
		}
		c := outside.Cmd{Name: "helper", Args: []string{"a"}, Env: []string{"C=3"}, Unset: []string{"B"}}
		if err := p.Exec(c); err != nil {
			t.Fatalf("宣言の名前の mock の Exec = %v (want nil = 置き換えた事)", err)
		}
		if got := p.Execs(); !reflect.DeepEqual(got, []outside.Cmd{c}) {
			t.Errorf("Execs = %+v (want %+v)", got, c)
		}
	})
}
