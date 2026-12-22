package outside_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-START・TC-OUT-SESSION-DETACH (誤りの組と mock): real と mock が 同じ入力で 同じ誤りを返す。
// real の誤りの組は 子を起こす前に止まる (宣言の path は 在らない file)。

func startErrContract(t *testing.T, p outside.Proc, out outside.FS) {
	t.Helper()
	if _, err := p.Start(outside.Cmd{Name: "other"}, out, "o.log"); !errors.Is(err, outside.ErrUndeclaredProgram) {
		t.Errorf("宣言に無い名前の Start = %v (want ErrUndeclaredProgram)", err)
	}
	for field, c := range map[string]outside.Cmd{
		"Stdin": {Name: "helper", Stdin: []byte("s")}, "StdoutLimit": {Name: "helper", StdoutLimit: 1},
		"KillGroup": {Name: "helper", KillGroup: true}, "NewSession": {Name: "helper", NewSession: true}, "Stdout": {Name: "helper", Stdout: &bytes.Buffer{}},
	} {
		if _, err := p.Start(c, out, "o.log"); err == nil {
			t.Errorf("%s を渡した Start が 誤りを返さない", field)
		}
	}
	if _, err := p.Start(outside.Cmd{Name: "helper"}, out, "../x.log"); !errors.Is(err, outside.ErrOutsideRoot) {
		t.Errorf("根の外の path の Start = %v (want ErrOutsideRoot)", err)
	}
}

func detachErrContract(t *testing.T, s outside.Session, out outside.FS) {
	t.Helper()
	if err := s.Detach(out, "../x.log"); !errors.Is(err, outside.ErrOutsideRoot) {
		t.Errorf("根の外の path の Detach = %v (want ErrOutsideRoot)", err)
	}
}

func TestProcStart_TC_OUT_PROC_START_errors(t *testing.T) {
	t.Run("real", func(t *testing.T) {
		out, err := outside.NewFS(testDir(t))
		if err != nil {
			t.Fatal(err)
		}
		p := outside.NewProc(map[string]string{"helper": "/nonexistent/helper"})
		startErrContract(t, p, out)
		mockFS, err := outsidemock.NewFS(outsidemock.Tree{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Start(outside.Cmd{Name: "helper"}, mockFS, "o.log"); err == nil {
			t.Errorf("real の Start に mock の FS を渡して 誤りにならない")
		}
		detachErrContract(t, outside.NewSession(), out)
		if err := outside.NewSession().Detach(mockFS, "d.log"); err == nil {
			t.Errorf("real の Detach に mock の FS を渡して 誤りにならない")
		}
	})
	t.Run("mock", func(t *testing.T) {
		out, err := outsidemock.NewFS(outsidemock.Tree{})
		if err != nil {
			t.Fatal(err)
		}
		p := outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{"helper": nil})
		startErrContract(t, p, out)
		if got := p.Starts(); len(got) != 0 {
			t.Errorf("誤りの Start を記録した: %v", got)
		}
		c := outside.Cmd{Name: "helper", Args: []string{"a"}, Env: []string{"C=3"}, Dir: "w"}
		for i, want := range []int{1001, 1002} {
			pid, err := p.Start(c, out, "logs/o.log")
			if err != nil || pid != want {
				t.Errorf("%d 回目の Start = %d, %v (want %d)", i+1, pid, err, want)
			}
		}
		if got := p.Starts(); !reflect.DeepEqual(got, []outsidemock.StartCall{{Cmd: c, Path: "logs/o.log", Pid: 1001}, {Cmd: c, Path: "logs/o.log", Pid: 1002}}) {
			t.Errorf("Starts = %+v", got)
		}
		if _, err := out.Stat("logs/o.log"); err != nil {
			t.Errorf("mock の Start が out の file を作らない: %v", err)
		}

		s := outsidemock.NewSession()
		detachErrContract(t, s, out)
		if err := s.Detach(out, "d/d.log"); err != nil {
			t.Fatal(err)
		}
		if got := s.Detaches(); !reflect.DeepEqual(got, []string{"d/d.log"}) {
			t.Errorf("Detaches = %v", got)
		}
		if _, err := out.Stat("d/d.log"); err != nil {
			t.Errorf("mock の Detach が out の file を作らない: %v", err)
		}
	})
}
