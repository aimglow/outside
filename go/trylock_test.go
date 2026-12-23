package outside_test

import (
	"errors"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// mustLock は p の印を取る。
func mustLock(t *testing.T, f outside.FS, p string) (unlock func()) {
	t.Helper()
	unlock, ok, err := f.TryLock(p)
	if err != nil || !ok || unlock == nil {
		t.Fatalf("TryLock(%s) = unlock 有り %v, %v, %v (want 取れた)", p, unlock != nil, ok, err)
	}
	return unlock
}

// wantHeld は p が 他に握られている (誤りでも 取れたでもない) 事を確かめる。
func wantHeld(t *testing.T, f outside.FS, p, when string) {
	t.Helper()
	unlock, ok, err := f.TryLock(p)
	if err != nil || ok || unlock != nil {
		t.Errorf("%s の TryLock(%s) = unlock 有り %v, %v, %v (want 握られている = false・nil)", when, p, unlock != nil, ok, err)
	}
	if ok {
		unlock()
	}
}

// TC-OUT-FS-TRYLOCK (real と mock に共通の契約)。f は 空の根から始まる。other は 同じ根の別の FS、ro は 同じ根の NewReadOnlyFS。
func tryLockContract(t *testing.T, f, other, ro outside.FS) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// 無い path は 親の dir ごと 空の file を作る。
	unlock := mustLock(t, f, "d/l")
	if info, err := f.Stat("d/l"); err != nil || info.Size != 0 || info.Mode != 0o644 {
		t.Errorf("作った lock の file = %+v, %v (want 空・0644)", info, err)
	}
	must(f.Symlink("l", "d/link"))
	wantHeld(t, f, "d/l", "握ったまま")
	wantHeld(t, other, "d/l", "別の FS から")
	wantHeld(t, f, "d/link", "symlink 越し")
	mustLock(t, f, "d/l2")() // 別の path は 独立。
	// 握った者が 中身を書いても 印は残る。Rename した先でも 同じ実体。
	must(f.WriteFile("d/l", []byte("pid=1")))
	wantHeld(t, other, "d/l", "WriteFile の後")
	must(f.Rename("d/l", "d/moved"))
	wantHeld(t, other, "d/moved", "Rename の後")
	must(f.Rename("d/moved", "d/l"))
	// unlock は file を消さず 1 回だけ効く。
	unlock()
	if got, err := f.ReadFile("d/l"); err != nil || string(got) != "pid=1" {
		t.Errorf("unlock の後の中身 = %q, %v", got, err)
	}
	second := mustLock(t, other, "d/l")
	unlock()
	wantHeld(t, f, "d/l", "前の持ち主の 2 度目の unlock の後")
	// 消すと 次は 新しい実体に付く。古い印の unlock は 新しい印を外さない。
	must(f.Remove("d/l"))
	third := mustLock(t, f, "d/l")
	second()
	wantHeld(t, other, "d/l", "消した file の印の unlock の後")
	third()

	// 在る file は 中身・権限・時刻を変えない。書けない file (0444) にも掛かる。
	must(ro.WriteFile("ro", []byte("keep")))
	before, err := f.Stat("ro")
	must(err)
	u := mustLock(t, f, "ro")
	wantHeld(t, ro, "ro", "0444 の file")
	u()
	if after, err := f.Stat("ro"); err != nil || after != before {
		t.Errorf("印を付けて外した後の Stat = %+v, %v (want 前の %+v)", after, err, before)
	}
	// 先の無い symlink は 先を作る。
	must(f.Symlink("made", "d/dangling"))
	u = mustLock(t, f, "d/dangling")
	wantHeld(t, f, "d/made", "先の無い symlink の先")
	u()

	for _, dir := range []string{"d", "."} {
		if _, ok, err := f.TryLock(dir); err == nil || ok {
			t.Errorf("dir %q の TryLock = %v, %v (want 誤り)", dir, ok, err)
		}
	}
	if _, ok, err := f.TryLock("ro/x"); err == nil || ok {
		t.Errorf("途中が file の TryLock = %v, %v (want 誤り)", ok, err)
	}
	for _, out := range []string{"..", "../x", "/x", ""} {
		if _, ok, err := f.TryLock(out); !errors.Is(err, outside.ErrOutsideRoot) || ok {
			t.Errorf("TryLock(%q) = %v, %v (want ErrOutsideRoot)", out, ok, err)
		}
	}

	// 並行に試すと ちょうど 1 本だけが取る。
	var wg sync.WaitGroup
	var got atomic.Int32
	mustLock(t, f, "many")()
	for i := range 50 {
		wg.Go(func() {
			who := f
			if i%2 == 1 {
				who = other
			}
			if _, ok, err := who.TryLock("many"); err != nil {
				t.Errorf("並行の TryLock = %v", err)
			} else if ok {
				got.Add(1)
			}
		})
	}
	wg.Wait()
	if n := got.Load(); n != 1 {
		t.Errorf("並行の TryLock で取れた数 = %d (want 1)", n)
	}
}

func TestFSTryLock_TC_OUT_FS_TRYLOCK_mock(t *testing.T) {
	newMock := func() *outsidemock.FS {
		f, err := outsidemock.NewFS(nil)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	t.Run("契約", func(t *testing.T) {
		f := newMock()
		tryLockContract(t, f, f.DefaultView(), f.ReadOnlyView())
	})
	t.Run("SetLockErr", func(t *testing.T) {
		f := newMock()
		boom := errors.New("I/O の誤り")
		if err := f.SetLockErr("d/l", boom); err != nil {
			t.Fatal(err)
		}
		for name, who := range map[string]outside.FS{"同じ FS": f, "View": f.DefaultView()} {
			if unlock, ok, err := who.TryLock("d/l"); !errors.Is(err, boom) || ok || unlock != nil {
				t.Errorf("%s の TryLock = %v, %v (want 決めた誤り)", name, ok, err)
			}
		}
		if _, err := f.Lstat("d"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("測れない TryLock が dir を作った (%v)", err)
		}
		mustLock(t, f, "other")()
		if err := f.SetLockErr("d/l", nil); err != nil {
			t.Fatal(err)
		}
		mustLock(t, f, "d/l")()
		if err := f.SetLockErr("../x", boom); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("根の外の SetLockErr = %v", err)
		}
	})
	t.Run("記録と ModTime", func(t *testing.T) {
		clk := outsidemock.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		f := newMock().WithClock(clk)
		wrote := clk.Now()
		unlock := mustLock(t, f, "l")
		clk.Advance(time.Hour)
		unlock()
		unlock()
		mustLock(t, f, "l")
		if info, err := f.Stat("l"); err != nil || !info.ModTime.Equal(wrote) {
			t.Errorf("在る file の TryLock の後の ModTime = %v, %v (want 作った時の %v)", info.ModTime, err, wrote)
		}
		if got := len(outsidemock.CallsOf(f.Calls(), "TryLock")); got != 2 {
			t.Errorf("TryLock の記録 = %d (want 2)", got)
		}
		if got := outsidemock.CallsOf(f.Calls(), "Unlock"); len(got) != 1 || got[0].Args[0] != "l" {
			t.Errorf("Unlock の記録 = %+v (want 効いた 1 件)", got)
		}
	})
}
