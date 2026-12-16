package outside_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-STOPSIGNAL: real と mock が 同じ契約を通す。send は 止める頼みの signal を届ける (real = この process 自身へ、mock = Send)。

// stopWait は ctx の終わりを待つ上限 (real は signal の配達が非同期)。
const stopWait = 5 * time.Second

func waitDone(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(stopWait):
		t.Fatalf("%s: %v の内に ctx が終わらない", what, stopWait)
	}
}

func stopSignalContract(t *testing.T, ss outside.StopSignal, send func(os.Signal)) {
	t.Helper()
	for _, c := range []struct {
		sig  os.Signal
		name string
	}{{syscall.SIGTERM, "terminated"}, {os.Interrupt, "interrupt"}} {
		ctx, stop := ss.Watch(context.Background())
		send(c.sig)
		waitDone(t, ctx, c.name)
		if cause := context.Cause(ctx); !errors.Is(cause, outside.ErrStopRequested) || !strings.Contains(cause.Error(), c.name) {
			t.Errorf("%s を受けた ctx の Cause = %v (want ErrStopRequested と %s)", c.name, cause, c.name)
		}
		checkStopSignalOf(t, context.Cause(ctx), c.sig)
		stop()
	}

	ctx, stop := ss.Watch(context.Background())
	stop()
	stop()
	waitDone(t, ctx, "stop")
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) || errors.Is(cause, outside.ErrStopRequested) {
		t.Errorf("stop で終わった ctx の Cause = %v (want context.Canceled)", cause)
	}
	if sig, ok := outside.StopSignalOf(context.Cause(ctx)); ok || sig != nil {
		t.Errorf("stop で終わった ctx の StopSignalOf = %v, %v (want nil, false)", sig, ok)
	}

	boom := errors.New("parent の終わり")
	parent, cancel := context.WithCancelCause(context.Background())
	ctx, stop = ss.Watch(parent)
	cancel(boom)
	waitDone(t, ctx, "parent")
	if cause := context.Cause(ctx); !errors.Is(cause, boom) {
		t.Errorf("parent で終わった ctx の Cause = %v (want parent の Cause)", cause)
	}
	if _, ok := outside.StopSignalOf(context.Cause(ctx)); ok {
		t.Error("parent で終わった ctx の StopSignalOf が true")
	}
	stop()

	a, stopA := ss.Watch(context.Background())
	b, stopB := ss.Watch(context.Background())
	send(syscall.SIGTERM)
	waitDone(t, a, "2 つの Watch の 1 つ目")
	waitDone(t, b, "2 つの Watch の 2 つ目")
	stopA()
	stopB()
}

// hangupContract は WatchWithHangup の契約: SIGHUP と SIGTERM で終わり Cause が受けた signal の名を名乗る。並べた Watch は SIGHUP で終わらない。
func hangupContract(t *testing.T, ss outside.StopSignal, send func(os.Signal)) {
	t.Helper()
	plain, stopPlain := ss.Watch(context.Background())
	defer stopPlain()
	for _, c := range []struct {
		sig  os.Signal
		name string
	}{{syscall.SIGHUP, "hangup"}, {syscall.SIGTERM, "terminated"}} {
		ctx, stop := ss.WatchWithHangup(context.Background())
		send(c.sig)
		waitDone(t, ctx, c.name)
		if cause := context.Cause(ctx); !errors.Is(cause, outside.ErrStopRequested) || !strings.Contains(cause.Error(), c.name) {
			t.Errorf("%s を受けた WatchWithHangup の Cause = %v (want ErrStopRequested と %s)", c.name, cause, c.name)
		}
		checkStopSignalOf(t, context.Cause(ctx), c.sig)
		stop()
		stop()
		if c.sig == syscall.SIGHUP && plain.Err() != nil {
			t.Errorf("並べた Watch の ctx が SIGHUP で終わった")
		}
	}
}

// checkStopSignalOf は Cause と それを %w で包んだ誤りから 受けた signal が 型で引ける事を確かめる。
func checkStopSignalOf(t *testing.T, cause error, want os.Signal) {
	t.Helper()
	for _, err := range []error{cause, fmt.Errorf("段の終わり: %w", cause)} {
		if sig, ok := outside.StopSignalOf(err); !ok || sig != want {
			t.Errorf("StopSignalOf(%v) = %v, %v (want %v, true)", err, sig, ok, want)
		}
	}
}

func TestStopSignalOf_nil(t *testing.T) {
	for _, err := range []error{nil, errors.New("outside: 止める頼みの signal を受けた (hangup)"), outside.ErrStopRequested} {
		if sig, ok := outside.StopSignalOf(err); ok || sig != nil {
			t.Errorf("StopSignalOf(%v) = %v, %v (want nil, false)", err, sig, ok)
		}
	}
}

func TestStopSignal_TC_OUT_STOPSIGNAL_mock(t *testing.T) {
	ss := outsidemock.NewStopSignal()
	stopSignalContract(t, ss, ss.Send)

	hs := outsidemock.NewStopSignal()
	hangupContract(t, hs, hs.Send)
	wantHangup := []outsidemock.Call{
		{Method: "Watch"},
		{Method: "WatchWithHangup"}, {Method: "Send", Args: []string{"hangup"}}, {Method: "Stop"},
		{Method: "WatchWithHangup"}, {Method: "Send", Args: []string{"terminated"}}, {Method: "Stop"},
		{Method: "Stop"},
	}
	if got := hs.Calls(); !reflect.DeepEqual(got, wantHangup) {
		t.Errorf("WatchWithHangup の Calls = %v\nwant %v", got, wantHangup)
	}

	ss = outsidemock.NewStopSignal()
	ctx, stop := ss.Watch(context.Background())
	ss.Send(syscall.SIGTERM)
	if ctx.Err() == nil {
		t.Errorf("Send が戻った時点で ctx が終わっていない")
	}
	stop()

	ctx, stop = ss.Watch(context.Background())
	ss.Send(syscall.SIGHUP)
	if ctx.Err() != nil {
		t.Errorf("SIGHUP で ctx が終わった (SIGTERM と SIGINT だけ)")
	}
	stop()
	ss.Send(syscall.SIGTERM)
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) || errors.Is(cause, outside.ErrStopRequested) {
		t.Errorf("stop の後の Send で Cause = %v (want context.Canceled のまま)", cause)
	}
	want := []outsidemock.Call{
		{Method: "Watch"}, {Method: "Send", Args: []string{"terminated"}}, {Method: "Stop"},
		{Method: "Watch"}, {Method: "Send", Args: []string{"hangup"}}, {Method: "Stop"}, {Method: "Send", Args: []string{"terminated"}},
	}
	if got := ss.Calls(); !reflect.DeepEqual(got, want) {
		t.Errorf("Calls = %v\nwant %v", got, want)
	}
}
