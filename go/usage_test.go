//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package outside_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-USAGE (real): helper (この test の実行 file) が 64 MiB を確保して触り CPU を回してから終える。
// Usage は 待ち終えた子の rusage = 子の分。測る口を持つ OS だけで走る (他の OS は Known = false の宣言)。

// usageAlloc は helper が確保して触る byte 数。
const usageAlloc = 64 << 20

func init() {
	helperExtra["usage-burn"] = func([]string) {
		b := make([]byte, usageAlloc)
		for i := 0; i < len(b); i += 4096 {
			b[i] = 1
		}
		sum := 0
		for i := 0; i < 200_000_000; i++ {
			sum += i ^ int(b[i%len(b)])
		}
		if sum == 42 {
			os.Exit(9)
		}
	}
}

func TestProc_TC_OUT_PROC_USAGE_Real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := outside.NewProc(map[string]string{"helper": self})
	ctx := context.Background()

	big, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "usage-burn"}})
	if err != nil || big.ExitCode != 0 {
		t.Fatalf("64 MiB の子の Run = %+v, %v", big.Usage, err)
	}
	u := big.Usage
	if !u.Known || u.PeakRSSKB < usageAlloc/1024 || u.PeakRSSKB >= 1<<20 || u.CPU <= 0 {
		t.Errorf("64 MiB の子の Usage = %+v (want Known・PeakRSSKB が %d 以上 1 GiB 未満・CPU が 0 より大)", u, usageAlloc/1024)
	}

	small, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "exit", "0"}})
	if err != nil || !small.Usage.Known || small.Usage.PeakRSSKB <= 0 || small.Usage.PeakRSSKB >= u.PeakRSSKB {
		t.Errorf("すぐ終える子の Usage = %+v, %v (want Known で 0 より大・64 MiB の子 %d より小)", small.Usage, err, u.PeakRSSKB)
	}

	ready := filepath.Join(testDir(t), "ready")
	cctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	killed, err := p.Run(cctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "sleep", ready, "term"}, KillGroup: true, KillGrace: time.Second})
	if !killed.Killed || !errors.Is(err, context.DeadlineExceeded) || !killed.Usage.Known {
		t.Errorf("止めた子の Run = Killed %v・Usage %+v, %v (want Killed で Known)", killed.Killed, killed.Usage, err)
	}

	for name, c := range map[string]struct {
		ctx context.Context
		cmd outside.Cmd
	}{
		"取り消し済みの ctx": {cctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "exit", "0"}}},
		"宣言に無い名前":     {ctx, outside.Cmd{Name: "nope"}},
	} {
		res, _ := p.Run(c.ctx, c.cmd)
		if res.Usage != (outside.Usage{}) {
			t.Errorf("%s の Usage = %+v (want Known = false で 0)", name, res.Usage)
		}
	}
}

func TestProc_TC_OUT_PROC_USAGE_Mock(t *testing.T) {
	want := outside.Usage{CPU: 1500 * time.Millisecond, PeakRSSKB: 2048, Known: true}
	p := outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{
		"go":   outsidemock.Fixed(outside.Result{Usage: want}),
		"none": nil,
	})
	if res, err := p.Run(context.Background(), outside.Cmd{Name: "go"}); err != nil || res.Usage != want {
		t.Errorf("mock の決めた Usage = %+v, %v (want %+v)", res.Usage, err, want)
	}
	if res, _ := p.Run(context.Background(), outside.Cmd{Name: "none"}); res.Usage.Known {
		t.Errorf("決めない関数の Usage = %+v (want Known = false)", res.Usage)
	}
}
