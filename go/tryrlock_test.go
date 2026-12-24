package outside_test

import (
	"errors"
	"io/fs"
	"sync"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// mustRLock は p の共有の印を取る。
func mustRLock(t *testing.T, f outside.FS, p string) (unlock func()) {
	t.Helper()
	unlock, ok, err := f.TryRLock(p)
	if err != nil || !ok || unlock == nil {
		t.Fatalf("TryRLock(%s) = unlock 有り %v, %v, %v (want 取れた)", p, unlock != nil, ok, err)
	}
	return unlock
}

// wantRHeld は p が 他に排他で握られている (誤りでも 取れたでもない) 事を確かめる。
func wantRHeld(t *testing.T, f outside.FS, p, when string) {
	t.Helper()
	unlock, ok, err := f.TryRLock(p)
	if err != nil || ok || unlock != nil {
		t.Errorf("%s の TryRLock(%s) = unlock 有り %v, %v, %v (want 握られている = false・nil)", when, p, unlock != nil, ok, err)
	}
	if ok {
		unlock()
	}
}

// wantRErr は TryRLock が 誤りだけを返す事を確かめる (want が nil なら 誤りの種類は問わない)。
func wantRErr(t *testing.T, f outside.FS, p string, want error) {
	t.Helper()
	unlock, ok, err := f.TryRLock(p)
	if err == nil || ok || unlock != nil || (want != nil && !errors.Is(err, want)) {
		t.Errorf("TryRLock(%q) = unlock 有り %v, %v, %v (want 誤り %v)", p, unlock != nil, ok, err, want)
	}
}

// TC-OUT-FS-TRYRLOCK (real と mock に共通の契約)。f は 空の根から始まる。other は 同じ根の別の FS、ro は 同じ根の NewReadOnlyFS。
func tryRLockContract(t *testing.T, f, other, ro outside.FS) {
	t.Helper()
	mustOK(t, f.WriteFile("d/l", []byte("keep")), f.Symlink("l", "d/link"), ro.WriteFile("ro", nil))
	before, err := f.Stat("d/l")
	mustOK(t, err)

	first, second := mustRLock(t, f, "d/l"), mustRLock(t, other, "d/link")
	wantHeld(t, f, "d/l", "共有 2 つの間")
	wantHeld(t, other, "d/link", "共有 2 つの間")
	first()
	first() // 2 度目は効かない (second の印を外さない)。
	wantHeld(t, f, "d/l", "共有 1 つの間")
	third := mustRLock(t, f, "d/l") // 書き手が断られた後も 読み手は取れる。
	second()
	wantHeld(t, f, "d/l", "残り 1 つの間")
	mustOK(t, f.Rename("d/l", "d/m"))
	wantHeld(t, other, "d/m", "Rename の後")
	mustOK(t, f.Rename("d/m", "d/l"))
	third()

	ex := mustLock(t, f, "d/l")
	wantRHeld(t, f, "d/l", "排他の間")
	wantRHeld(t, other, "d/link", "排他の間")
	first() // 前の共有の unlock は 今の排他を外さない。
	wantRHeld(t, f, "d/l", "前の unlock の後")
	ex()
	mustRLock(t, f, "d/l")()
	mustLock(t, f, "d/l")()
	if after, err := f.Stat("d/l"); err != nil || after != before {
		t.Errorf("印を付けて外した後の Stat = %+v, %v (want 前の %+v)", after, err, before)
	}
	u := mustRLock(t, f, "ro")
	wantHeld(t, f, "ro", "0444 の file")
	u()

	mustOK(t, f.Symlink("none", "d/dangling"))
	for _, p := range []string{"none", "d/none", "no/sub/l", "d/dangling"} {
		wantRErr(t, f, p, fs.ErrNotExist)
	}
	for _, p := range []string{"none", "no", "d/none"} {
		if _, err := f.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("TryRLock が %s を作った (%v)", p, err)
		}
	}
	for _, p := range []string{"d", ".", "d/l/x"} {
		wantRErr(t, f, p, nil)
	}
	for _, p := range []string{"..", "../x", "/x", ""} {
		wantRErr(t, f, p, outside.ErrOutsideRoot)
	}

	// 並行に試すと 全部が取れ、全部を外すまで 排他は取れない。
	var wg sync.WaitGroup
	unlocks := make([]func(), 50)
	for i := range unlocks {
		wg.Go(func() {
			who := f
			if i%2 == 1 {
				who = other
			}
			u, ok, err := who.TryRLock("d/l")
			if err != nil || !ok {
				t.Errorf("並行の TryRLock = %v, %v (want 取れた)", ok, err)
				return
			}
			unlocks[i] = u
		})
	}
	wg.Wait()
	for i, u := range unlocks {
		if u == nil {
			t.Fatal("取れなかった共有の印が在る")
		}
		if i == len(unlocks)-1 {
			wantHeld(t, f, "d/l", "最後の 1 つの間")
		}
		u()
	}
	mustLock(t, f, "d/l")()
}

func TestFSTryRLock_TC_OUT_FS_TRYRLOCK_mock(t *testing.T) {
	f, err := outsidemock.NewFS(nil)
	mustOK(t, err)
	tryRLockContract(t, f, f.DefaultView(), f.ReadOnlyView())

	f, err = outsidemock.NewFS(outsidemock.Tree{"l": ""})
	mustOK(t, err)
	boom := errors.New("I/O の誤り")
	mustOK(t, f.SetLockErr("l", boom))
	wantRErr(t, f, "l", boom)
	mustOK(t, f.SetLockErr("l", nil))
	u := mustRLock(t, f, "l")
	u()
	u()
	if n := len(outsidemock.CallsOf(f.Calls(), "TryRLock")); n != 2 {
		t.Errorf("TryRLock の記録 = %d (want 2)", n)
	}
	if got := outsidemock.CallsOf(f.Calls(), "Unlock"); len(got) != 1 || got[0].Args[0] != "l" {
		t.Errorf("Unlock の記録 = %+v (want 効いた 1 件)", got)
	}
}
