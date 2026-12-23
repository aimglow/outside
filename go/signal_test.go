package outside_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"reflect"
	"syscall"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

type notOSSignal struct{}

func (notOSSignal) String() string { return "not-os-signal" }
func (notOSSignal) Signal()        {}

// wantSignalErr は err が want に当たり 他の 2 つに当たらない事を確かめる (want が nil なら どれにも当たらない誤り)。
func wantSignalErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s が 誤りにならない", what)
		return
	}
	for _, kind := range []error{os.ErrProcessDone, fs.ErrPermission, fs.ErrInvalid} {
		if got := errors.Is(err, kind); got != (kind == want) {
			t.Errorf("%s = %v (%v に当たる = %v、want %v)", what, err, kind, got, kind == want)
		}
	}
}

// TC-OUT-PROC-SIGNAL (real と mock に共通の契約)。real に渡す sig は 既定で無視される物だけ
// (番号の確かめが壊れて 他の process や group へ届いても 誰も止めない)。
func signalContract(t *testing.T, p outside.Proc, self int, sig os.Signal) {
	t.Helper()
	for name, send := range map[string]func(int, os.Signal) error{"Signal": p.Signal, "SignalGroup": p.SignalGroup} {
		for _, n := range []int{1, 0, -1, -self, math.MaxInt32 + 1, 1<<32 + self, math.MinInt} {
			wantSignalErr(t, fmt.Sprintf("%s(%d)", name, n), send(n, sig), fs.ErrInvalid)
		}
		for _, bad := range []os.Signal{nil, syscall.Signal(0), syscall.Signal(-1), syscall.Signal(65), notOSSignal{}} {
			wantSignalErr(t, fmt.Sprintf("%s の送れない signal %v", name, bad), send(self, bad), fs.ErrInvalid)
		}
	}
	if err := p.Signal(self, sig); err != nil {
		t.Errorf("自分への Signal = %v", err)
	}
}

func TestSignal_TC_OUT_PROC_SIGNAL_mock(t *testing.T) {
	sys := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Pid: 7, AlivePids: []int{10}})
	other := errors.New("別の誤り")
	p := outsidemock.NewProc(nil).WithSignal(func(pid int, _ os.Signal) error {
		switch pid {
		case 11:
			return os.ErrProcessDone
		case 12:
			return fs.ErrPermission
		case 13:
			return other
		}
		sys.SetPidAlive(pid, false)
		return nil
	})
	signalContract(t, p, 7, syscall.SIGHUP)
	if err := p.Signal(10, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	wantAlive(t, sys, 10, false, "止めた process")
	wantSignalErr(t, "居ない process", p.Signal(11, syscall.SIGTERM), os.ErrProcessDone)
	wantSignalErr(t, "権限の無い process", p.Signal(12, syscall.SIGTERM), fs.ErrPermission)
	if err := p.Signal(13, syscall.SIGKILL); !errors.Is(err, other) {
		t.Errorf("関数の返した誤り = %v (want %v)", err, other)
	}
	wantSignalErr(t, "WithGroupSignal を宣言しない mock", p.SignalGroup(20, syscall.SIGTERM), nil)
	p.WithGroupSignal(func(pgid int, _ os.Signal) error {
		if pgid == 21 {
			return os.ErrProcessDone
		}
		return nil
	})
	if err := p.SignalGroup(20, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	wantSignalErr(t, "居ない group", p.SignalGroup(21, syscall.SIGTERM), os.ErrProcessDone)
	want := []outsidemock.SentSignal{{Pid: 7, Signal: syscall.SIGHUP}, {Pid: 10, Signal: syscall.SIGTERM}, {Pid: 20, Group: true, Signal: syscall.SIGTERM}}
	if got := p.Signals(); !reflect.DeepEqual(got, want) {
		t.Errorf("Signals = %v (want 届いた分だけ %v)", got, want)
	}
	calls := outsidemock.CallsOf(p.Calls(), "Signal")
	if last := calls[len(calls)-1].Args; len(calls) != 17 || last[0] != "13" || last[1] != syscall.SIGKILL.String() {
		t.Errorf("記録 = %d 件・末尾 %v (want 17 件・13 と killed)", len(calls), last)
	}

	silent := outsidemock.NewProc(nil)
	wantSignalErr(t, "WithSignal を宣言しない mock", silent.Signal(10, syscall.SIGTERM), nil)
	if got := silent.Signals(); len(got) != 0 {
		t.Errorf("宣言しない mock の Signals = %v (want 無し)", got)
	}
}
