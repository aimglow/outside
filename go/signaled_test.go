package outside_test

import (
	"context"
	"errors"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-SIGNALED (mock): 関数の誤りは そのまま返り ctx で止めた時は 関数が code を返していても ExitCode に入れない。
func TestProc_TC_OUT_PROC_SIGNALED_Mock(t *testing.T) {
	died := errors.New("signal: killed")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := outsidemock.NewProc(nil).
		WithFunc("died", func(context.Context, outside.Cmd) (outside.Result, error) { return outside.Result{}, died }).
		WithFunc("trap", func(ctx context.Context, _ outside.Cmd) (outside.Result, error) {
			cancel()
			<-ctx.Done()
			return outside.Result{ExitCode: 5}, nil
		})
	if res, err := p.Run(ctx, outside.Cmd{Name: "died"}); !errors.Is(err, died) || res.ExitCode != 0 || res.Killed {
		t.Errorf("誤りを返す関数の Run = %+v, %v (want 誤り・ExitCode 0・Killed = false)", res, err)
	}
	if res, err := p.Run(ctx, outside.Cmd{Name: "trap"}); !errors.Is(err, context.Canceled) || res.ExitCode != 0 || !res.Killed {
		t.Errorf("ctx で止めた Run = %+v, %v (want context.Canceled・ExitCode 0・Killed)", res, err)
	}
}
