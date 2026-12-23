package outside_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-CREATEEXCL (real と mock に共通の契約)。f は 空の根から始まる。
func createExclusiveContract(t *testing.T, f outside.FS) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	want := func(p string, created bool) {
		t.Helper()
		if got, err := f.CreateExclusive(p, []byte("new")); err != nil || got != created {
			t.Errorf("CreateExclusive(%s) = %v, %v (want %v)", p, got, err, created)
		}
	}
	body := func(p, w string) {
		t.Helper()
		if b, err := f.ReadFile(p); err != nil || string(b) != w {
			t.Errorf("%s の中身 = %q, %v (want %q)", p, b, err, w)
		}
	}
	want("d/sub/a", true)
	body("d/sub/a", "new")
	if info, err := f.Stat("d/sub/a"); err != nil || info.Mode != 0o600 {
		t.Errorf("作った file = %+v, %v (want 0600)", info, err)
	}
	must(f.WriteFile("d/sub/a", []byte("mine")))
	want("d/sub/a", false)
	body("d/sub/a", "mine")

	must(f.Symlink("sub/a", "d/link"))
	must(f.Symlink("none", "d/dangling"))
	must(f.Symlink("../../outside", "d/out"))
	for _, p := range []string{".", "d", "d/link", "d/dangling", "d/out"} {
		want(p, false)
	}
	body("d/sub/a", "mine")
	if _, err := f.Lstat("d/none"); err == nil {
		t.Error("先の無い symlink の先を作った")
	}
	must(f.Symlink("sub", "d/s"))
	want("d/s/b", true)
	body("d/sub/b", "new")

	if got, err := f.CreateExclusive("d/sub/a/x", nil); err == nil || got {
		t.Errorf("親が file の CreateExclusive = %v, %v (want false と誤り)", got, err)
	}
	if got, err := f.CreateExclusive("../x", nil); got || !errors.Is(err, outside.ErrOutsideRoot) {
		t.Errorf("根の外の CreateExclusive = %v, %v (want ErrOutsideRoot)", got, err)
	}
	must(f.Remove("d/sub/a"))
	want("d/sub/a", true)

	var made atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if ok, err := f.CreateExclusive("race", nil); err != nil {
				t.Errorf("同時の CreateExclusive = %v", err)
			} else if ok {
				made.Add(1)
			}
		})
	}
	wg.Wait()
	if made.Load() != 1 {
		t.Errorf("同時の 16 のうち 作った = %d (want 1)", made.Load())
	}
}

func TestCreateExclusive_TC_OUT_FS_CREATEEXCL_real(t *testing.T) {
	f, err := outside.NewPrivateFS(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	createExclusiveContract(t, f)
}

func TestCreateExclusive_TC_OUT_FS_CREATEEXCL_mock(t *testing.T) {
	f, err := outsidemock.NewPrivateFS(nil)
	if err != nil {
		t.Fatal(err)
	}
	createExclusiveContract(t, f)
	if n := len(outsidemock.CallsOf(f.Calls(), "CreateExclusive")); n != 27 {
		t.Errorf("記録 = %d 件 (want 27)", n)
	}
}
