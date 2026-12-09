package outside_test

import (
	"context"
	"errors"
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
		stop()
	}

	ctx, stop := ss.Watch(context.Background())
	stop()
	stop()
	waitDone(t, ctx, "stop")
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) || errors.Is(cause, outside.ErrStopRequested) {
		t.Errorf("stop で終わった ctx の Cause = %v (want context.Canceled)", cause)
	}

	boom := errors.New("parent の終わり")
	parent, cancel := context.WithCancelCause(context.Background())
	ctx, stop = ss.Watch(parent)
	cancel(boom)
	waitDone(t, ctx, "parent")
	if cause := context.Cause(ctx); !errors.Is(cause, boom) {
		t.Errorf("parent で終わった ctx の Cause = %v (want parent の Cause)", cause)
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

func TestStopSignal_TC_OUT_STOPSIGNAL_mock(t *testing.T) {
	ss := outsidemock.NewStopSignal()
	stopSignalContract(t, ss, ss.Send)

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
