package outside_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-RUN-HOOKS (mock): 子の pid は 2001 から。OnStart は 関数の前。BeforeKill は 関数の見る ctx が終わる前に 1 度。
// 実の process・実時間を使わない。(real は runhooks_unix_test.go)

// hookLog は OnStart と BeforeKill の呼ばれ方を記録する。
type hookLog struct {
	mu      sync.Mutex
	started []int
	killed  []int
}

func (h *hookLog) cmd(name string) outside.Cmd {
	return outside.Cmd{
		Name: name,
		OnStart: func(pid int) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.started = append(h.started, pid)
		},
		BeforeKill: func(pid int) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.killed = append(h.killed, pid)
		},
	}
}

func (h *hookLog) counts() (started, killed []int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]int(nil), h.started...), append([]int(nil), h.killed...)
}

func TestProc_TC_OUT_PROC_RUN_HOOKS_Mock(t *testing.T) {
	boom := errors.New("段の期限")
	var log hookLog
	// waits は 自分の見る ctx を残してから Run の ctx を切り、その終わりを待つ。BeforeKill は その時 ctx が まだ生きているかを見る。
	var childCtx atomic.Value
	var cancelOuter context.CancelCauseFunc
	var liveAtKill atomic.Bool
	waits := func(ctx context.Context, _ outside.Cmd) (outside.Result, error) {
		childCtx.Store(ctx)
		cancelOuter(boom)
		<-ctx.Done()
		if !errors.Is(context.Cause(ctx), boom) {
			t.Errorf("関数の見る ctx の Cause = %v (want Run の ctx の Cause)", context.Cause(ctx))
		}
		return outside.Result{}, nil
	}
	var cancelInside context.CancelCauseFunc
	blind := func(context.Context, outside.Cmd) (outside.Result, error) {
		cancelInside(boom)
		return outside.Result{ExitCode: 3}, nil
	}
	p := outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{"nil": nil, "quick": outsidemock.Fixed(outside.Result{ExitCode: 2})}).
		WithFunc("svc", waits).
		WithFunc("blind", blind)

	// ctx を待つ子: 子の見る ctx が終わる前に BeforeKill。
	ctx, cancel := context.WithCancelCause(context.Background())
	cancelOuter = cancel
	svc := log.cmd("svc")
	onKill := svc.BeforeKill
	svc.BeforeKill = func(pid int) {
		c, _ := childCtx.Load().(context.Context)
		liveAtKill.Store(c != nil && c.Err() == nil)
		onKill(pid)
	}
	res, err := p.Run(ctx, svc)
	if !res.Killed || !errors.Is(err, context.Canceled) {
		t.Errorf("ctx を待つ子の Run = %+v, %v (want Killed)", res, err)
	}
	if !liveAtKill.Load() {
		t.Error("関数の見る ctx が BeforeKill の前に終わった")
	}
	// ctx を見ずに戻る子: Run の ctx が終わっていれば BeforeKill を呼んで Killed。
	ctx, cancel = context.WithCancelCause(context.Background())
	cancelInside = cancel
	res, err = p.Run(ctx, log.cmd("blind"))
	if !res.Killed || err == nil {
		t.Errorf("ctx を見ずに戻る子の Run = %+v, %v (want Killed)", res, err)
	}
	// 自分で終える子: BeforeKill を呼ばない。Run の後に ctx を切っても 呼ばない。
	ctx, cancel = context.WithCancelCause(context.Background())
	res, err = p.Run(ctx, log.cmd("quick"))
	cancel(boom)
	if res.Killed || err != nil || res.ExitCode != 2 {
		t.Errorf("自分で終える子の Run = %+v, %v", res, err)
	}
	// 関数の無い名前も 起こした子として OnStart を呼ぶ。
	if _, err := p.Run(context.Background(), log.cmd("nil")); err != nil {
		t.Errorf("関数の無い名前の Run = %v", err)
	}
	// 起こせない子 (終わった ctx・宣言に無い名前) は OnStart を呼ばず pid を使わない。
	if _, err := p.Run(ctx, log.cmd("quick")); err == nil {
		t.Error("終わった ctx の Run が 誤りでない")
	}
	if _, err := p.Run(context.Background(), log.cmd("nope")); !errors.Is(err, outside.ErrUndeclaredProgram) {
		t.Errorf("宣言に無い名前の Run = %v", err)
	}

	started, killed := log.counts()
	if want := []int{2001, 2002, 2003, 2004}; !equalInts(started, want) {
		t.Errorf("OnStart の pid = %v (want %v)", started, want)
	}
	if want := []int{2001, 2002}; !equalInts(killed, want) {
		t.Errorf("BeforeKill の pid = %v (want %v)", killed, want)
	}

	// ctx を見ずに戻る子を 重ねて起こす: 見張りの goroutine が先に動かなくても Killed なら BeforeKill は 1 度。
	for i := 0; i < blindRepeat; i++ {
		var each hookLog
		ctx, cancel := context.WithCancelCause(context.Background())
		cancelInside = cancel
		res, _ := p.Run(ctx, each.cmd("blind"))
		cancel(nil)
		if !res.Killed {
			t.Fatalf("%d 回目: Killed でない", i)
		}
		if _, killed := each.counts(); len(killed) != 1 {
			t.Fatalf("%d 回目: BeforeKill = %v (want 1 回)", i, killed)
		}
	}
	out, err := outsidemock.NewFS(nil)
	if err != nil {
		t.Fatal(err)
	}
	hooksRejected(t, p, out)
}

// hooksRejected は Exec・Start に OnStart か BeforeKill を渡すと 誤りになる事を確かめる (real と mock で同じ)。
func hooksRejected(t *testing.T, p outside.Proc, out outside.FS) {
	t.Helper()
	for _, c := range []outside.Cmd{
		{Name: "quick", OnStart: func(int) {}},
		{Name: "quick", BeforeKill: func(int) {}},
	} {
		if err := p.Exec(c); err == nil {
			t.Errorf("OnStart・BeforeKill を渡した Exec が 誤りでない")
		}
		if _, err := p.Start(c, out, "start.log"); err == nil {
			t.Errorf("OnStart・BeforeKill を渡した Start が 誤りでない")
		}
	}
}

// blindRepeat は ctx を見ずに戻る子を重ねて起こす回数 (見張りの goroutine と Run の終わりの どちらが先でも 1 度を確かめる)。
const blindRepeat = 500

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
