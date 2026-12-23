package outside_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-NICE (real と mock に共通の契約)。target は test が起こした process。
func niceContract(t *testing.T, p outside.Proc, target int) {
	t.Helper()
	for name, set := range map[string]func(int, int) error{"SetNice": p.SetNice, "SetNiceGroup": p.SetNiceGroup} {
		for _, n := range []int{1, 0, -1, -target, math.MaxInt32 + 1, 1<<32 + target, math.MinInt} {
			wantSignalErr(t, fmt.Sprintf("%s(%d)", name, n), set(n, 19), fs.ErrInvalid)
		}
		for _, nice := range []int{-21, 20} {
			wantSignalErr(t, fmt.Sprintf("%s の nice %d", name, nice), set(target, nice), fs.ErrInvalid)
		}
	}
}

func TestSetNice_TC_OUT_PROC_NICE_mock(t *testing.T) {
	silent := outsidemock.NewProc(nil)
	niceContract(t, silent, 10)
	wantSignalErr(t, "WithNice を宣言しない mock", silent.SetNice(10, 5), nil)
	wantSignalErr(t, "WithGroupNice を宣言しない mock", silent.SetNiceGroup(10, 5), nil)

	answer := func(n, _ int) error {
		switch n {
		case 11:
			return os.ErrProcessDone
		case 12:
			return fs.ErrPermission
		}
		return nil
	}
	p := outsidemock.NewProc(nil).WithNice(answer).WithGroupNice(func(pgid, _ int) error {
		if pgid == 10 {
			return os.ErrProcessDone
		}
		return nil
	})
	if err := errors.Join(p.SetNice(10, 5), p.SetNice(10, -20), p.SetNiceGroup(20, 19)); err != nil {
		t.Fatal(err)
	}
	wantSignalErr(t, "居ない process", p.SetNice(11, 5), os.ErrProcessDone)
	wantSignalErr(t, "権限の無い process", p.SetNice(12, 5), fs.ErrPermission)
	wantSignalErr(t, "居ない group", p.SetNiceGroup(10, 5), os.ErrProcessDone)
	want := []outsidemock.NiceSet{{Pid: 10, Nice: 5}, {Pid: 10, Nice: -20}, {Pid: 20, Group: true, Nice: 19}}
	if got := p.Nices(); !reflect.DeepEqual(got, want) {
		t.Errorf("Nices = %v (want 効いた分だけ %v)", got, want)
	}
	if got := outsidemock.CallsOf(p.Calls(), "SetNice"); len(got) != 4 || !reflect.DeepEqual(got[3].Args, []string{"12", "5"}) {
		t.Errorf("記録 = %v (want 4 件・末尾 12 5)", got)
	}
}
