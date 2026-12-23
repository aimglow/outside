//go:build unix

package outside_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-OWNER (real): 作った物は 自分の持ち物。自分の symlink が root の file を指せば Stat と Lstat で 分かれる。
func TestFSOwner_TC_OUT_FS_OWNER_real(t *testing.T) {
	dir, err := filepath.EvalSymlinks(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	f, err := outside.NewFS("/")
	if err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := strings.TrimPrefix(dir, "/") + "/"
	ok(f.WriteFile(at+"d/a", []byte("x")))
	ok(f.Symlink("a", at+"d/l"))
	mine := func(p string) outside.FileOwner {
		t.Helper()
		var st syscall.Stat_t
		ok(syscall.Lstat(filepath.Join(dir, p), &st))
		return outside.FileOwner{UID: os.Getuid(), GID: int(st.Gid), Known: true}
	}
	for _, p := range []string{"d", "d/a", "d/l"} {
		wantOwner(t, f.Lstat, at+p, "作った後", mine(p))
		wantOwner(t, f.Stat, at+p, "作った後", mine(p))
	}
	owner := mine("d/a")
	ok(f.WriteFile(at+"d/a", []byte("y")))
	ok(f.Rename(at+"d", at+"e"))
	wantOwner(t, f.Stat, at+"e/a", "書き込みと Rename の後", owner)

	hosts, err := filepath.EvalSymlinks("/etc/hosts")
	ok(err)
	rel, err := filepath.Rel(filepath.Join(dir, "e"), hosts)
	ok(err)
	ok(f.Symlink(rel, at+"e/hosts"))
	info, err := f.Stat(at + "e/hosts")
	ok(err)
	if !info.Owner.Known || info.Owner.UID != 0 {
		t.Errorf("/etc/hosts を指す symlink の Stat の Owner = %+v (want root = 0・Known)", info.Owner)
	}
	wantOwner(t, f.Lstat, at+"e/hosts", "root の file を指す symlink", mine("e/hosts"))
}
