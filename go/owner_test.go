package outside_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// wantOwner は stat (Stat か Lstat) が見た p の持ち主を確かめる。
func wantOwner(t *testing.T, stat func(string) (outside.FileInfo, error), p, when string, want outside.FileOwner) {
	t.Helper()
	if info, err := stat(p); err != nil || info.Owner != want {
		t.Errorf("%s の %s の Owner = %+v, %v (want %+v)", when, p, info.Owner, err, want)
	}
}

// TC-OUT-FS-OWNER (mock)。
func TestFSOwner_TC_OUT_FS_OWNER_mock(t *testing.T) {
	f, err := outsidemock.NewFS(outsidemock.Tree{"d/a": "x", "d/none": "x", "old": "x", "new": "x"})
	if err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	unknown, root := outside.FileOwner{}, outside.FileOwner{Known: true}
	me, link := outside.FileOwner{UID: 501, GID: 20, Known: true}, outside.FileOwner{UID: 502, GID: 21, Known: true}
	for _, p := range []string{".", "d", "d/a"} {
		wantOwner(t, f.Stat, p, "置く前", unknown)
	}
	ok(f.Symlink("a", "d/l"))
	ok(f.SetOwner("d", root))
	ok(f.SetOwner("d/l", me)) // symlink は辿る = d/a に置く。
	wantOwner(t, f.Lstat, "d/l", "先に置いた後", unknown)
	ok(f.SetLinkOwner("d/l", link))
	ok(f.WriteFile("d/a", []byte("y")))
	ok(f.AppendFile("d/a", []byte("z")))
	ok(f.WriteFile("d/b", nil))
	check := func(when, d string) {
		t.Helper()
		wantOwner(t, f.Stat, d, when, root)
		wantOwner(t, f.Lstat, d, when, root)
		wantOwner(t, f.Stat, d+"/a", when, me)
		wantOwner(t, f.Lstat, d+"/a", when, me)
		wantOwner(t, f.Stat, d+"/l", when, me)
		wantOwner(t, f.Lstat, d+"/l", when, link)
		wantOwner(t, f.Stat, d+"/none", when, unknown)
		wantOwner(t, f.PrivateView().Stat, d, when+" (View)", root)
	}
	check("書き込みの後", "d")
	ok(f.Rename("d", "e"))
	check("dir の Rename の後", "e")
	ok(f.Rename("e/a", "e/a2"))
	ok(f.Rename("e/l", "e/l2"))
	wantOwner(t, f.Stat, "e/a2", "file の Rename の後", me)
	wantOwner(t, f.Lstat, "e/l2", "symlink の Rename の後", link)

	ok(f.SetOwner("old", root))
	ok(f.Rename("new", "old"))
	wantOwner(t, f.Stat, "old", "在る file の上への Rename の後", unknown)
	ok(f.RemoveAll("e"))
	ok(f.WriteFile("e/a2", nil))
	wantOwner(t, f.Stat, "e", "作り直した後", unknown)
	wantOwner(t, f.Stat, "e/a2", "作り直した後", unknown)

	if err := f.SetOwner("none", root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("無い path の SetOwner = %v (want ErrNotExist)", err)
	}
	if err := f.SetLinkOwner("none", root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("無い path の SetLinkOwner = %v (want ErrNotExist)", err)
	}
	if err := f.SetLinkOwner("old", root); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("file への SetLinkOwner = %v (want symlink ではない の誤り)", err)
	}
	if err := f.SetOwner("../x", root); !errors.Is(err, outside.ErrOutsideRoot) {
		t.Errorf("根の外の SetOwner = %v (want ErrOutsideRoot)", err)
	}
}
