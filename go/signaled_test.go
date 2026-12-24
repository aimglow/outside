package outside_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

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
		WithFunc("seven", func(context.Context, outside.Cmd) (outside.Result, error) { return outside.Result{ExitCode: 7}, died }).
		WithFunc("trap", func(ctx context.Context, _ outside.Cmd) (outside.Result, error) {
			cancel()
			<-ctx.Done()
			return outside.Result{ExitCode: 5}, nil
		})
	if res, err := p.Run(ctx, outside.Cmd{Name: "died"}); !errors.Is(err, died) || res.ExitCode != -1 || res.Killed {
		t.Errorf("誤りを返す関数の Run = %+v, %v (want 誤り・ExitCode -1・Killed = false)", res, err)
	}
	if res, err := p.Run(ctx, outside.Cmd{Name: "seven"}); !errors.Is(err, died) || res.ExitCode != 7 {
		t.Errorf("誤りと 7 を返す関数の Run = %+v, %v (want 誤り・ExitCode 7)", res, err)
	}
	if res, err := p.Run(ctx, outside.Cmd{Name: "trap"}); !errors.Is(err, context.Canceled) || res.ExitCode != -1 || !res.Killed {
		t.Errorf("ctx で止めた Run = %+v, %v (want context.Canceled・ExitCode -1・Killed)", res, err)
	}
}

// noCodeContract は 子を起こさずに落ちる Run が どれも 誤りと ExitCode -1 である事を確かめる (real と mock で同じ)。
func noCodeContract(t *testing.T, p outside.Proc) {
	t.Helper()
	live := context.Background()
	done, cancel := context.WithCancel(live)
	cancel()
	args := []string{"outside-helper", "echo", "x"}
	for _, c := range []struct {
		what   string
		ctx    context.Context
		cmd    outside.Cmd
		killed bool
	}{
		{"宣言に無い名前", live, outside.Cmd{Name: "undeclared"}, false},
		{"StdoutLimit が負", live, outside.Cmd{Name: "helper", Args: args, StdoutLimit: -1}, false},
		{"Stdout と StdoutLimit", live, outside.Cmd{Name: "helper", Args: args, StdoutLimit: 1, Stdout: &bytes.Buffer{}}, false},
		{"Stdin と StdinReader", live, outside.Cmd{Name: "helper", Args: args, Stdin: []byte("x"), StdinReader: bytes.NewReader(nil)}, false},
		{"先に終わった ctx", done, outside.Cmd{Name: "helper", Args: args}, true},
	} {
		if res, err := p.Run(c.ctx, c.cmd); err == nil || res.ExitCode != -1 || res.Killed != c.killed {
			t.Errorf("%s の Run = %+v, %v (want 誤り・ExitCode -1・Killed = %v)", c.what, res, err, c.killed)
		}
	}
}

func TestContract_TC_OUT_PROC_SIGNALED(t *testing.T) {
	t.Run("mock", func(t *testing.T) {
		noCodeContract(t, outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{"helper": outsidemock.Fixed(outside.Result{})}))
	})
	t.Run("real", func(t *testing.T) {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		p := outside.NewProc(map[string]string{"helper": self, "missing": filepath.Join(testDir(t), "missing")})
		noCodeContract(t, p)
		ctx := context.Background()
		if res, err := p.Run(ctx, outside.Cmd{Name: "missing"}); err == nil || res.ExitCode != -1 {
			t.Errorf("実行 file が無い Run = %+v, %v (want 誤り・ExitCode -1)", res, err)
		}
		// 子が自分で終えていれば 誤りが在っても その code。
		boom := errors.New("reader の誤り")
		echo := outside.Cmd{Name: "helper", Args: []string{"outside-helper", "echo", "x"}}
		reader, writer := echo, echo
		reader.StdinReader, writer.Stdout = iotest.ErrReader(boom), errWriter{}
		if res, err := p.Run(ctx, reader); !errors.Is(err, boom) || res.ExitCode != 0 {
			t.Errorf("誤りの reader の Run = %+v, %v (want その誤り・ExitCode 0)", res, err)
		}
		if res, err := p.Run(ctx, writer); !errors.Is(err, errWrite) || res.ExitCode != 0 {
			t.Errorf("誤りの writer の Run = %+v, %v (want その誤り・ExitCode 0)", res, err)
		}
	})
}
