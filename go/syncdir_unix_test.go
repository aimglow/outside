//go:build unix

package outside_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aimglow/outside/go"
)

// recordSync は fsync した物を 根からの path で並べる。fail に在る path の fsync は boom。
func recordSync(t *testing.T, root string, fail string, boom error) *[]string {
	t.Helper()
	var got []string
	t.Cleanup(outside.SwapSyncFile(func(f *os.File) error {
		rel, err := filepath.Rel(root, f.Name())
		if err != nil {
			return err
		}
		got = append(got, rel)
		if rel == fail {
			return boom
		}
		return f.Sync()
	}))
	return &got
}

// TC-OUT-FS-WRITESYNC・TC-OUT-FS-LINK (real だけ): nil の前に fsync した物の組。中身が先で dir が後。
func TestSyncDirs_TC_OUT_FS_WRITESYNC_what(t *testing.T) {
	root := testDir(t)
	f, err := outside.NewPrivateFS(root)
	mustOK(t, err)
	mustOK(t, f.MkdirAll("real/deep"), f.Symlink("../real/deep", "real/s"), f.Symlink("real/s", "s"), f.WriteFile("src", []byte("x")),
		f.Symlink("real/deep/target", "last"))
	got := recordSync(t, root, "", nil)
	for _, c := range []struct {
		name string
		op   func() error
		file string // 先に fsync する file か dir ("" = 無い)
		dirs []string
	}{
		{"WriteFileSync 新しい dir", func() error { return f.WriteFileSync("a/b/c", []byte("x")) }, "a/b/c", []string{".", "a", "a/b"}},
		{"WriteFileSync 根の直下", func() error { return f.WriteFileSync("top", []byte("x")) }, "top", []string{"."}},
		{"WriteFileSync 途中の symlink", func() error { return f.WriteFileSync("s/new/f", []byte("x")) }, "s/new/f", []string{".", "real", "real/deep", "real/deep/new"}},
		{"WriteFileSync 先の無い symlink", func() error { return f.WriteFileSync("last", []byte("x")) }, "last", []string{".", "real", "real/deep"}},
		{"AppendFileSync 新しい dir", func() error { return f.AppendFileSync("n/log", []byte("x")) }, "n/log", []string{".", "n"}},
		{"AppendFileSync 在る file", func() error { return f.AppendFileSync("n/log", []byte("x")) }, "n/log", []string{".", "n"}},
		{"AppendFileSync 途中の symlink", func() error { return f.AppendFileSync("s/log", []byte("x")) }, "s/log", []string{".", "real", "real/deep"}},
		{"AppendFile", func() error { return f.AppendFile("n/log", []byte("x")) }, "", nil},
		{"OverwriteAt", func() error { return f.OverwriteAt("n/log", 0, []byte("y")) }, "n/log", []string{}},
		{"Link", func() error { return f.Link("src", "a/b/l") }, "", []string{".", "a", "a/b"}},
		{"Link 途中の symlink", func() error { return f.Link("src", "s/l") }, "", []string{".", "real", "real/deep"}},
		{"RenameSync 同じ dir", func() error { return f.RenameSync("a/b/l", "a/b/l2") }, "a/b", []string{".", "a"}},
		{"RenameSync 根から下へ", func() error { return errors.Join(f.WriteFile("t1", nil), f.RenameSync("t1", "a/b/l2")) }, "a/b", []string{".", "a"}},
		{"RenameSync 別の dir から", func() error { return f.RenameSync("a/b/l2", "n/l3") }, "n", []string{".", "a/b"}},
		{"RenameSync 途中の symlink", func() error { return f.RenameSync("n/l3", "s/l4") }, "real/deep", []string{".", "n", "real"}},
		{"RenameSync 同じ path", func() error { return f.RenameSync("n/log", "n/log") }, "n", []string{"."}},
		{"RenameSync from の途中の symlink を置き換える", func() error { return errors.Join(f.Symlink("n", "via"), f.RenameSync("via/log", "via")) }, ".", []string{"n"}},
		{"Rename", func() error { return errors.Join(f.WriteFile("t2", nil), f.Rename("t2", "a/b/l5")) }, "", nil},
		{"断られた RenameSync", func() error { _ = f.RenameSync("a/b/l5", "real"); return nil }, "", nil},
		{"WriteFile", func() error { return f.WriteFile("a/b/plain", []byte("x")) }, "", nil},
		{"在る to への Link", func() error { _ = f.Link("src", "top"); return nil }, "", nil},
	} {
		*got = nil
		if err := c.op(); err != nil {
			t.Errorf("%s = %v", c.name, err)
			continue
		}
		dirs := slices.Clone(*got)
		if c.file != "" {
			if len(dirs) == 0 || dirs[0] != c.file {
				t.Errorf("%s: 最初の fsync = %v (want %s)", c.name, dirs, c.file)
				continue
			}
			dirs = dirs[1:]
		}
		slices.Sort(dirs)
		if !slices.Equal(dirs, c.dirs) {
			t.Errorf("%s: fsync した dir = %v (want %v)", c.name, dirs, c.dirs)
		}
	}
}

// TC-OUT-FS-WRITESYNC・TC-OUT-FS-LINK (real だけ): fsync の失敗を どの段でも 呼び手へ返す。Link の to は 残る。
func TestSyncDirs_TC_OUT_FS_WRITESYNC_fails(t *testing.T) {
	boom := errors.New("fsync の失敗")
	for _, fail := range []string{"d/new", "d", "."} {
		t.Run(strings.ReplaceAll(fail, "/", "_"), func(t *testing.T) {
			root := testDir(t)
			f, err := outside.NewPrivateFS(root)
			mustOK(t, err)
			mustOK(t, f.WriteFile("d/src", []byte("x")))
			recordSync(t, root, fail, boom)
			if err := f.WriteFileSync("d/new", []byte("x")); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("%s の fsync が失敗した WriteFileSync = %v", fail, err)
			}
			if err := f.AppendFileSync("d/new", []byte("+")); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("%s の fsync が失敗した AppendFileSync = %v", fail, err)
			}
			wantBody(t, f, "d/new", "x+")
			if fail == "d/new" {
				if err := f.OverwriteAt("d/new", 0, []byte("y")); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
					t.Errorf("fsync が失敗した OverwriteAt = %v", err)
				}
				wantBody(t, f, "d/new", "y+")
				return
			}
			if err := f.Link("d/src", "d/l"); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("%s の fsync が失敗した Link = %v", fail, err)
			}
			wantBody(t, f, "d/l", "x")
			if err := f.RenameSync("d/src", "d/new"); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("%s の fsync が失敗した RenameSync = %v", fail, err)
			}
			wantBody(t, f, "d/new", "x")
		})
	}
}
