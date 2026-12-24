package outside_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-APPENDSYNC: AppendFileSync は AppendFile と同じ動きをする。
func TestAppendFileSync_TC_OUT_FS_APPENDSYNC(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.AppendFileSync("d/sub/log", []byte("1\n")), f.AppendFileSync("d/sub/log", nil), f.AppendFileSync("d/sub/log", []byte("2\n")))
		wantBody(t, f, "d/sub/log", "1\n2\n")
		if info, err := f.Stat("d/sub/log"); err != nil || info.Mode != 0o600 {
			t.Errorf("作った file = %+v, %v (want 0600)", info, err)
		}
		mustOK(t, f.Symlink("sub/log", "d/link"), f.Symlink("sub/new", "d/dangling"),
			f.AppendFileSync("d/link", []byte("3\n")), f.AppendFileSync("d/dangling", []byte("n")))
		wantBody(t, f, "d/sub/log", "1\n2\n3\n")
		wantBody(t, f, "d/sub/new", "n")
		for _, p := range []string{".", "d", "d/sub/log/x", "../x"} {
			if err := f.AppendFileSync(p, []byte("x")); err == nil || errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("AppendFileSync(%s) = %v (want ErrNotSynced でない誤り)", p, err)
			}
		}
		if err := f.AppendFileSync("../x", nil); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("根の外の AppendFileSync = %v (want ErrOutsideRoot)", err)
		}
	})
}

// TC-OUT-FS-APPENDSYNC: 同時に足した行は 混ざらず 失われない。
func TestAppendFileSync_TC_OUT_FS_APPENDSYNC_race(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		const writers, lines = 8, 5
		var wg sync.WaitGroup
		for w := range writers {
			wg.Go(func() {
				for i := range lines {
					if err := f.AppendFileSync("log", fmt.Appendf(nil, "%d-%d-%s\n", w, i, strings.Repeat("x", 100))); err != nil {
						t.Errorf("同時の AppendFileSync = %v", err)
					}
				}
			})
		}
		wg.Wait()
		b, err := f.ReadFile("log")
		mustOK(t, err)
		seen := map[string]bool{}
		for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
			seen[l] = true
		}
		for w := range writers {
			for i := range lines {
				if !seen[fmt.Sprintf("%d-%d-%s", w, i, strings.Repeat("x", 100))] {
					t.Errorf("行 %d-%d が 無いか 混ざった", w, i)
				}
			}
		}
		if len(seen) != writers*lines {
			t.Errorf("行 = %d (want %d)", len(seen), writers*lines)
		}
	})
}

// TC-OUT-FS-APPENDSYNC (mock だけ): SetSyncErr は 変更を済ませた後の誤りを起こす。
func TestAppendFileSync_TC_OUT_FS_APPENDSYNC_mock(t *testing.T) {
	f, err := outsidemock.NewFS(outsidemock.Tree{"src": "s", "d/": ""})
	mustOK(t, err)
	boom := errors.New("fsync の失敗")
	mustOK(t, f.Symlink("d/log", "link"), f.SetSyncErr("link", boom), f.SetSyncErr("d/l", boom))
	v := f.PrivateView()
	for _, c := range []struct {
		name string
		op   func() error
		want string
	}{
		{"AppendFileSync", func() error { return v.AppendFileSync("d/log", []byte("ab")) }, "ab"},
		{"AppendFileSync 2 度目", func() error { return f.AppendFileSync("link", []byte("c")) }, "abc"},
		{"OverwriteAt", func() error { return f.OverwriteAt("d/log", 1, []byte("B")) }, "aBc"},
		{"WriteFileSync", func() error { return f.WriteFileSync("d/log", []byte("w")) }, "w"},
	} {
		if err := c.op(); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
			t.Errorf("%s = %v (want ErrNotSynced と 置いた誤り)", c.name, err)
		}
		wantBody(t, f, "d/log", c.want)
	}
	if err := f.Link("src", "d/l"); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
		t.Errorf("Link = %v (want ErrNotSynced と 置いた誤り)", err)
	}
	wantBody(t, f, "d/l", "s")
	// fsync しない口と 置いていない path には効かず、外せば 元に戻る。
	mustOK(t, f.WriteFile("d/log", nil), f.AppendFile("d/log", []byte("1")), f.AppendFileSync("other", nil),
		f.SetSyncErr("d/log", nil), f.AppendFileSync("d/log", []byte("2")))
	wantBody(t, f, "d/log", "12")
	calls := outsidemock.CallsOf(f.Calls(), "AppendFileSync")
	if len(calls) != 3 || calls[0].Args[0] != "link" {
		t.Errorf("記録 = %+v (want 3 件)", calls)
	}

	ro, err := outsidemock.NewReadOnlyFS(outsidemock.Tree{"mark": "m"})
	mustOK(t, err)
	mustOK(t, ro.SetSyncErr("mark", boom))
	if err := ro.AppendFileSync("mark", []byte("x")); err == nil || errors.Is(err, outside.ErrNotSynced) {
		t.Errorf("書けない file への AppendFileSync = %v (want ErrNotSynced でない誤り)", err)
	}
	wantBody(t, ro, "mark", "m")
}
