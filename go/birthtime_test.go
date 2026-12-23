package outside_test

import (
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-BIRTHTIME: 作成時刻は 書き込み・中の出入り・Rename で動かず 作り直すと変わる。測れない時は 零の時刻。

// birthOfPath は stat (Stat か Lstat) が見た p の作成時刻を返す。
func birthOfPath(t *testing.T, stat func(string) (outside.FileInfo, error), p string) time.Time {
	t.Helper()
	info, err := stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return info.BirthTime
}

func TestFSBirthTime_TC_OUT_FS_BIRTHTIME_mock(t *testing.T) {
	born := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	newMock := func(t *testing.T, tree outsidemock.Tree) (*outsidemock.FS, *outsidemock.Clock) {
		t.Helper()
		f, err := outsidemock.NewFS(tree)
		if err != nil {
			t.Fatal(err)
		}
		clk := outsidemock.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		return f.WithClock(clk), clk
	}
	ok := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	want := func(t *testing.T, stat func(string) (outside.FileInfo, error), p string, w time.Time) {
		t.Helper()
		if got := birthOfPath(t, stat, p); !got.Equal(w) {
			t.Errorf("%s の BirthTime = %v (want %v)", p, got, w)
		}
	}

	t.Run("置くまで零・置いた値は動かない", func(t *testing.T) {
		f, clk := newMock(t, outsidemock.Tree{"d/a": "x"})
		ok(t, f.WriteFile("d/b", nil))
		for _, p := range []string{".", "d", "d/a", "d/b"} {
			want(t, f.Stat, p, time.Time{})
		}
		ok(t, f.SetBirthTime("d", born))
		ok(t, f.SetBirthTime("d/a", born.Add(time.Hour)))
		clk.Advance(time.Hour)
		ok(t, f.WriteFile("d/a", []byte("y")))
		ok(t, f.AppendFile("d/a", []byte("z")))
		ok(t, f.OverwriteAt("d/a", 0, []byte("w")))
		ok(t, f.SetModTime("d/a", born.Add(-time.Hour)))
		ok(t, f.MkdirAll("d"))
		ok(t, f.WriteFile("d/c", nil))
		ok(t, f.Remove("d/b"))
		want(t, f.Stat, "d", born)
		want(t, f.Lstat, "d", born)
		want(t, f.Stat, "d/a", born.Add(time.Hour))
		want(t, f.Lstat, "d/a", born.Add(time.Hour))
		want(t, f.PrivateView().Stat, "d", born)
		ok(t, f.SetBirthTime("d", time.Time{}))
		want(t, f.Stat, "d", time.Time{})
	})

	t.Run("symlink", func(t *testing.T) {
		f, _ := newMock(t, outsidemock.Tree{"a": "x"})
		ok(t, f.Symlink("a", "l"))
		ok(t, f.SetBirthTime("l", born))
		want(t, f.Stat, "a", born)
		want(t, f.Stat, "l", born)
		want(t, f.Lstat, "l", time.Time{})
		ok(t, f.SetLinkBirthTime("l", born.Add(time.Hour)))
		want(t, f.Lstat, "l", born.Add(time.Hour))
		want(t, f.Stat, "l", born)
		ok(t, f.Rename("l", "m"))
		want(t, f.Lstat, "m", born.Add(time.Hour))
		// 貼り替えは 新しい symlink。
		ok(t, f.Symlink("a", "m"))
		want(t, f.Lstat, "m", time.Time{})
	})

	t.Run("Rename に付いて動く", func(t *testing.T) {
		f, _ := newMock(t, outsidemock.Tree{"d/s/a": "x", "d/s/none": "x", "old": "x", "new": "x"})
		ok(t, f.SetBirthTime("d", born))
		ok(t, f.SetBirthTime("d/s/a", born.Add(time.Hour)))
		ok(t, f.Rename("d", "e"))
		want(t, f.Stat, "e", born)
		want(t, f.Stat, "e/s/a", born.Add(time.Hour))
		want(t, f.Stat, "e/s/none", time.Time{})
		ok(t, f.MkdirAll("d"))
		want(t, f.Stat, "d", time.Time{})
		// 在る file の上へ: 移した物の値になり 前に在った物の値は残らない。
		ok(t, f.SetBirthTime("old", born))
		ok(t, f.Rename("new", "old"))
		want(t, f.Stat, "old", time.Time{})
	})

	t.Run("作り直すと零", func(t *testing.T) {
		f, _ := newMock(t, outsidemock.Tree{"d/a": "x", "f": "x", "src/a": "x"})
		for _, p := range []string{"d", "d/a", "f"} {
			ok(t, f.SetBirthTime(p, born))
		}
		ok(t, f.RemoveAll("d"))
		ok(t, f.Remove("f"))
		// 消した path へ 値の無い dir を移しても 前の値は戻らない。
		ok(t, f.Rename("src", "d"))
		want(t, f.Stat, "d", time.Time{})
		want(t, f.Stat, "d/a", time.Time{})
		ok(t, f.SetBirthTime("d", born))
		ok(t, f.RemoveAll("d"))
		ok(t, f.WriteFile("d/a", nil))
		ok(t, f.WriteFile("f", nil))
		for _, p := range []string{"d", "d/a", "f"} {
			want(t, f.Stat, p, time.Time{})
		}
	})

	t.Run("誤り", func(t *testing.T) {
		f, _ := newMock(t, outsidemock.Tree{"a": "x"})
		if err := f.SetBirthTime("none", born); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("無い path の SetBirthTime = %v (want ErrNotExist)", err)
		}
		if err := f.SetLinkBirthTime("none", born); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("無い path の SetLinkBirthTime = %v (want ErrNotExist)", err)
		}
		if err := f.SetLinkBirthTime("a", born); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("file への SetLinkBirthTime = %v (want symlink ではない の誤り)", err)
		}
		if err := f.SetBirthTime("../x", born); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("根の外の SetBirthTime = %v (want ErrOutsideRoot)", err)
		}
	})
}
