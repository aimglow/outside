package outside_test

import (
	"errors"
	"io/fs"
	"path"
	"reflect"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-ENTRIESTIME: dir の EntriesTime は 直下の出入りだけで動く。real と mock を 同じ表で確かめる。

// longAgo は 出入りの前に dir へ置く時刻 (秒より細かい所まで そのまま返る事も見る)。
var longAgo = time.Date(2001, 1, 1, 0, 0, 0, 123456789, time.UTC)

// entriesFS は 表を回す FS。age は dir の時刻を longAgo に置き、span は 出入りの時刻の在るべき幅を返す。
type entriesFS struct {
	outside.FS
	age  func(t *testing.T, dir string)
	span func() (from, to time.Time)
}

// dirsUnder は root と その下の dir の path を全部返す。
func dirsUnder(t *testing.T, f outside.FS, root string) []string {
	t.Helper()
	entries, err := f.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{root}
	for _, e := range entries {
		if e.IsDir {
			out = append(out, dirsUnder(t, f, path.Join(root, e.Name))...)
		}
	}
	return out
}

func entriesTimeShared(t *testing.T, newFS func(t *testing.T) entriesFS) {
	t.Helper()
	write := func(p string) func(outside.FS) error {
		return func(f outside.FS) error { return f.WriteFile(p, []byte("new")) }
	}
	fails := func(fn func(outside.FS) error) func(outside.FS) error {
		return func(f outside.FS) error {
			if fn(f) == nil {
				return errors.New("誤りにならない")
			}
			return nil
		}
	}
	// 木: a/{f,g,s/{deep/,h},l -> f} b/{f,hard = a/f の hard link} l -> a。moved は 時刻が動く dir (動いた後の path)。
	cases := []struct {
		name  string
		op    func(outside.FS) error
		moved []string
	}{
		{"何もしない", func(outside.FS) error { return nil }, nil},
		{"読む", func(f outside.FS) error {
			_, e1 := f.ReadFile("a/f")
			_, e2 := f.ReadDir("a")
			_, e3 := f.Lstat("a/l")
			return errors.Join(e1, e2, e3)
		}, nil},
		{"在る file を書く", write("a/f"), nil},
		{"在る file を WriteFileSync", func(f outside.FS) error { return f.WriteFileSync("a/f", []byte("n")) }, nil},
		{"在る file に足す", func(f outside.FS) error { return f.AppendFile("a/f", []byte("n")) }, nil},
		{"在る file を上書き", func(f outside.FS) error { return f.OverwriteAt("a/f", 0, []byte("n")) }, nil},
		{"file を作る", write("a/n"), []string{"a"}},
		{"根に作る", write("n"), []string{"."}},
		{"symlink の dir を通して作る", write("l/n"), []string{"a"}},
		{"孫を作る", write("a/s/n"), []string{"a/s"}},
		{"dir ごと作る", write("a/x/y/n"), []string{"a", "a/x", "a/x/y"}},
		{"AppendFile で作る", func(f outside.FS) error { return f.AppendFile("a/n", nil) }, []string{"a"}},
		{"CreateExclusive で作る", func(f outside.FS) error { _, err := f.CreateExclusive("a/n", nil); return err }, []string{"a"}},
		{"CreateExclusive で 在る", func(f outside.FS) error { _, err := f.CreateExclusive("a/f", nil); return err }, nil},
		{"TryLock で作る", func(f outside.FS) error {
			unlock, _, err := f.TryLock("a/n")
			if err == nil {
				unlock()
			}
			return err
		}, []string{"a"}},
		{"TryLock で 在る", func(f outside.FS) error {
			unlock, _, err := f.TryLock("a/f")
			if err == nil {
				unlock()
			}
			return err
		}, nil},
		{"MkdirAll で作る", func(f outside.FS) error { return f.MkdirAll("a/x/y") }, []string{"a", "a/x", "a/x/y"}},
		{"MkdirAll で 在る", func(f outside.FS) error { return f.MkdirAll("a/s") }, nil},
		{"MkdirAll の途中が file", fails(func(f outside.FS) error { return f.MkdirAll("a/f/x") }), nil},
		{"消す", func(f outside.FS) error { return f.Remove("a/f") }, []string{"a"}},
		{"空の dir を消す", func(f outside.FS) error { return f.Remove("a/s/deep") }, []string{"a/s"}},
		{"空でない dir は消せない", fails(func(f outside.FS) error { return f.Remove("a/s") }), nil},
		{"無い物は消せない", fails(func(f outside.FS) error { return f.Remove("a/none") }), nil},
		{"作って消す", func(f outside.FS) error { return errors.Join(f.WriteFile("a/n", nil), f.Remove("a/n")) }, []string{"a"}},
		{"RemoveAll", func(f outside.FS) error { return f.RemoveAll("a/s") }, []string{"a"}},
		{"RemoveAll で 無い", func(f outside.FS) error { return f.RemoveAll("a/none") }, nil},
		{"名を替える", func(f outside.FS) error { return f.Rename("a/f", "a/n") }, []string{"a"}},
		{"名を替えて戻す", func(f outside.FS) error { return errors.Join(f.Rename("a/f", "a/n"), f.Rename("a/n", "a/f")) }, []string{"a"}},
		{"同じ名へ Rename", func(f outside.FS) error { return f.Rename("a/f", "a/f") }, nil},
		{"同じ実体へ Rename", func(f outside.FS) error { return f.Rename("a/f", "b/hard") }, nil},
		{"別の dir へ移す", func(f outside.FS) error { return f.Rename("a/f", "b/n") }, []string{"a", "b"}},
		{"在る file の上へ移す", func(f outside.FS) error { return f.RenameSync("a/f", "b/f") }, []string{"a", "b"}},
		{"dir を移す", func(f outside.FS) error { return f.Rename("a/s", "b/s") }, []string{"a", "b"}},
		{"dir の名を替える", func(f outside.FS) error { return f.Rename("a", "c") }, []string{"."}},
		{"Rename の誤り", fails(func(f outside.FS) error { return f.Rename("a/f", "b/none/n") }), nil},
		{"hard link を置く", func(f outside.FS) error { return f.Link("a/f", "b/n") }, []string{"b"}},
		{"在る所へ hard link", fails(func(f outside.FS) error { return f.Link("a/f", "b/f") }), nil},
		{"symlink を置く", func(f outside.FS) error { return f.Symlink("f", "a/n") }, []string{"a"}},
		{"symlink を貼り替える", func(f outside.FS) error { return f.Symlink("g", "a/l") }, []string{"a"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFS(t)
			err := errors.Join(f.MkdirAll("a/s/deep"), f.MkdirAll("b"), f.WriteFile("a/f", []byte("x")), f.WriteFile("a/g", []byte("x")),
				f.WriteFile("a/s/h", nil), f.WriteFile("b/f", nil), f.Link("a/f", "b/hard"), f.Symlink("a", "l"), f.Symlink("f", "a/l"))
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range dirsUnder(t, f, ".") {
				f.age(t, d)
			}
			if err := c.op(f); err != nil {
				t.Fatal(err)
			}
			from, to := f.span()
			var moved []string
			for _, d := range dirsUnder(t, f, ".") {
				info, err := f.Stat(d)
				if err != nil {
					t.Fatal(err)
				}
				if li, err := f.Lstat(d); err != nil || !li.EntriesTime.Equal(info.EntriesTime) {
					t.Errorf("%s の Lstat の EntriesTime = %v, %v (want Stat と同じ %v)", d, li.EntriesTime, err, info.EntriesTime)
				}
				if info.EntriesTime.Equal(longAgo) {
					continue
				}
				moved = append(moved, d)
				if info.EntriesTime.Before(from) || info.EntriesTime.After(to) {
					t.Errorf("%s の EntriesTime = %v (want %v〜%v)", d, info.EntriesTime, from, to)
				}
			}
			if !reflect.DeepEqual(moved, c.moved) {
				t.Errorf("時刻が動いた dir = %v (want %v)", moved, c.moved)
			}
		})
	}

	t.Run("dir だけが持つ", func(t *testing.T) {
		f := newFS(t)
		if err := errors.Join(f.WriteFile("d/a", nil), f.Symlink("d", "ld"), f.Symlink("d/a", "la")); err != nil {
			t.Fatal(err)
		}
		f.age(t, "d")
		see := func(stat func(string) (outside.FileInfo, error), p string, want time.Time) {
			t.Helper()
			if info, err := stat(p); err != nil || !info.EntriesTime.Equal(want) {
				t.Errorf("%s の EntriesTime = %v, %v (want %v)", p, info.EntriesTime, err, want)
			}
		}
		see(f.Stat, "d", longAgo)
		see(f.Stat, "ld", longAgo)
		see(f.Lstat, "ld", time.Time{})
		see(f.Stat, "la", time.Time{})
		see(f.Stat, "d/a", time.Time{})
		see(f.Lstat, "d/a", time.Time{})
		if info, err := f.Stat("d"); err != nil || !info.ModTime.IsZero() {
			t.Errorf("dir の ModTime = %v, %v (want 零の時刻)", info.ModTime, err)
		}
		if info, err := fs.Stat(outside.IOFS(f), "d"); err != nil || !info.ModTime().IsZero() {
			t.Errorf("IOFS の dir の ModTime = %v, %v (want 零の時刻)", info.ModTime(), err)
		}
	})
}

func TestFSEntriesTime_TC_OUT_FS_ENTRIESTIME_mock(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	entriesTimeShared(t, func(t *testing.T) entriesFS {
		f, err := outsidemock.NewFS(outsidemock.Tree{})
		if err != nil {
			t.Fatal(err)
		}
		f.WithClock(outsidemock.NewClock(now))
		return entriesFS{FS: f,
			age: func(t *testing.T, dir string) {
				if err := f.SetEntriesTime(dir, longAgo); err != nil {
					t.Fatal(err)
				}
			},
			span: func() (time.Time, time.Time) { return now, now },
		}
	})

	entries := func(t *testing.T, f outside.FS, p string) time.Time {
		t.Helper()
		info, err := f.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return info.EntriesTime
	}
	t.Run("測れない", func(t *testing.T) {
		f, err := outsidemock.NewFS(outsidemock.Tree{"d/a": "x"})
		if err != nil {
			t.Fatal(err)
		}
		f.WithClock(outsidemock.NewClock(now))
		if got := entries(t, f, "d"); !got.IsZero() {
			t.Errorf("置く前の NewFS の木の dir = %v (want 零の時刻)", got)
		}
		f.WithClock(nil)
		if err := f.SetEntriesTime("d", longAgo); err != nil {
			t.Fatal(err)
		}
		if err := f.WriteFile("d/b", nil); err != nil {
			t.Fatal(err)
		}
		if got := entries(t, f, "d"); !got.IsZero() {
			t.Errorf("clock の無い FS の 出入りの後 = %v (want 零の時刻)", got)
		}
	})
	t.Run("同じ木の View と fsync の誤り", func(t *testing.T) {
		f, err := outsidemock.NewFS(outsidemock.Tree{"d/a": "x"})
		if err != nil {
			t.Fatal(err)
		}
		f.WithClock(outsidemock.NewClock(now))
		if err := f.PrivateView().WriteFile("d/b", nil); err != nil {
			t.Fatal(err)
		}
		if got := entries(t, f, "d"); !got.Equal(now) {
			t.Errorf("View が作った後 = %v (want %v)", got, now)
		}
		if err := errors.Join(f.SetEntriesTime("d", longAgo), f.SetSyncErr("d/c", fs.ErrPermission)); err != nil {
			t.Fatal(err)
		}
		if err := f.RenameSync("d/b", "d/c"); !errors.Is(err, outside.ErrNotSynced) {
			t.Fatalf("RenameSync = %v (want ErrNotSynced)", err)
		}
		if got := entries(t, f, "d"); !got.Equal(now) {
			t.Errorf("fsync だけ失敗した RenameSync の後 = %v (want %v)", got, now)
		}
	})
	t.Run("置けない path", func(t *testing.T) {
		f, err := outsidemock.NewFS(outsidemock.Tree{"d/a": "x"})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetEntriesTime("none", longAgo); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("無い path = %v (want ErrNotExist)", err)
		}
		if err := f.SetEntriesTime("d/a", longAgo); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("file = %v (want dir ではない の誤り)", err)
		}
		if err := f.SetEntriesTime("../x", longAgo); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("根の外 = %v (want ErrOutsideRoot)", err)
		}
		if info, err := f.Stat("d/a"); err != nil || !info.ModTime.IsZero() {
			t.Errorf("断った後の file の ModTime = %v, %v (want 零の時刻のまま)", info.ModTime, err)
		}
	})
}

// TC-OUT-FS-MKDIR-FAIL: 途中が file の MkdirAll・WriteFile は 誤りで 何も残さない (real と mock)。
func mkdirFailShared(t *testing.T, f outside.FS) {
	t.Helper()
	if err := f.WriteFile("f", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := f.MkdirAll("f/x/y"); err == nil {
		t.Errorf("途中が file の MkdirAll が 誤りにならない")
	}
	if err := f.WriteFile("f/q/z", nil); err == nil {
		t.Errorf("途中が file の WriteFile が 誤りにならない")
	}
	for _, p := range []string{"f/x", "f/x/y", "f/q", "f/q/z"} {
		if info, err := f.Stat(p); err == nil {
			t.Errorf("失敗した後に %s が在る: %+v", p, info)
		}
	}
}

func TestFSMkdirFail_TC_OUT_FS_MKDIR_FAIL_mock(t *testing.T) {
	f, err := outsidemock.NewFS(outsidemock.Tree{})
	if err != nil {
		t.Fatal(err)
	}
	mkdirFailShared(t, f)
}
