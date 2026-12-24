//go:build unix

package outside_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-ROOT (real だけ。mock の FS は 根の path を持たない): 根の確かめは 辿る権限だけで答え 訳を分けて返す。
func TestNewFS_TC_OUT_FS_ROOT(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root は 権限の bit で止まらない")
	}
	base := testDir(t)
	abs := func(p string) string { return filepath.Join(base, filepath.FromSlash(p)) }
	for _, d := range []string{"unlisted/child", "unlisted/sealed", "closed/child"} {
		mustOK(t, os.MkdirAll(abs(d), 0o755))
	}
	mustOK(t, os.WriteFile(abs("unlisted/file"), nil, 0o644), os.Symlink("child", abs("unlisted/link")),
		os.Symlink("file", abs("unlisted/filelink")), os.Symlink("none", abs("unlisted/dangling")))
	for d, m := range map[string]os.FileMode{"unlisted/sealed": 0, "unlisted": 0o311, "closed": 0o600} {
		mustOK(t, os.Chmod(abs(d), m))
	}
	t.Cleanup(func() {
		for _, d := range []string{"unlisted", "unlisted/sealed", "closed"} {
			_ = os.Chmod(abs(d), 0o755)
		}
	})
	if _, err := os.ReadDir(abs("unlisted")); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("読めない dir を作れていない: %v", err)
	}
	kinds := []error{fs.ErrNotExist, fs.ErrPermission, syscall.ENOTDIR}
	for name, newFS := range map[string]func(string) (outside.FS, error){
		"NewFS": outside.NewFS, "NewPrivateFS": outside.NewPrivateFS, "NewReadOnlyFS": outside.NewReadOnlyFS, "NewExecFS": outside.NewExecFS,
	} {
		for p, want := range map[string]error{
			"unlisted":          nil,
			"unlisted/child":    nil,
			"unlisted/sealed":   nil,
			"unlisted/link":     nil,
			"unlisted/none":     fs.ErrNotExist,
			"unlisted/dangling": fs.ErrNotExist,
			"unlisted/file":     syscall.ENOTDIR,
			"unlisted/filelink": syscall.ENOTDIR,
			"unlisted/file/x":   syscall.ENOTDIR,
			"closed/child":      fs.ErrPermission,
		} {
			f, err := newFS(abs(p))
			if (err == nil) != (want == nil) || (f == nil) != (want != nil) {
				t.Errorf("%s(%s) = %v (want %v)", name, p, err, want)
			}
			for _, k := range kinds {
				if errors.Is(err, k) != (k == want) {
					t.Errorf("%s(%s) = %v: errors.Is(%v) = %v (want %v だけに当たる)", name, p, err, k, errors.Is(err, k), want)
				}
			}
		}
	}
}
