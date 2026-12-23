package outside_test

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// bothPrivateFS は real と mock の 空の NewPrivateFS を 同じ test に渡す。
func bothPrivateFS(t *testing.T, fn func(t *testing.T, f outside.FS)) {
	t.Run("real", func(t *testing.T) {
		f, err := outside.NewPrivateFS(testDir(t))
		if err != nil {
			t.Fatal(err)
		}
		fn(t, f)
	})
	t.Run("mock", func(t *testing.T) {
		f, err := outsidemock.NewPrivateFS(nil)
		if err != nil {
			t.Fatal(err)
		}
		fn(t, f)
	})
}

func mustOK(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func wantBody(t *testing.T, f outside.FS, p, want string) {
	t.Helper()
	if b, err := f.ReadFile(p); err != nil || string(b) != want {
		t.Errorf("%s の中身 = %q, %v (want %q)", p, b, err, want)
	}
}

// TC-OUT-FS-LINK: 作れた時は 1 つの実体を 2 つの名前が指す。
func TestLink_TC_OUT_FS_LINK_shares(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.WriteFile("a", []byte("one")), f.MkdirAll("d/sub"), f.Symlink("d/sub", "s"))
		mustOK(t, f.Link("a", "d/b"), f.Link("d/b", "s/c"))
		wantBody(t, f, "d/b", "one")
		a, err := f.Stat("a")
		mustOK(t, err)
		for _, p := range []string{"d/b", "d/sub/c"} {
			got, err := f.Lstat(p)
			if err != nil || got.ID != a.ID || got.Mode != 0o600 || got.IsSymlink || got.Size != 3 || !got.ModTime.Equal(a.ModTime) {
				t.Errorf("%s = %+v, %v (want a と同じ実体 %+v)", p, got, err, a)
			}
		}
		// どの名前から書いても 全部に見える。
		mustOK(t, f.WriteFile("d/b", []byte("two")))
		wantBody(t, f, "a", "two")
		mustOK(t, f.AppendFile("a", []byte("+")), f.OverwriteAt("d/sub/c", 0, []byte("T")))
		wantBody(t, f, "d/b", "Two+")
		// 同じ実体への Rename は 何もしない。
		mustOK(t, f.Rename("a", "d/b"))
		wantBody(t, f, "a", "Two+")
		wantBody(t, f, "d/b", "Two+")
		// 移しても 実体は切れない。片方を消しても残り、作り直した名前は 別の実体。
		mustOK(t, f.Rename("d", "e"), f.Remove("a"), f.WriteFile("a", []byte("new")))
		wantBody(t, f, "e/b", "Two+")
		mustOK(t, f.WriteFile("e/b", []byte("3")), f.RemoveAll("e/b"))
		wantBody(t, f, "e/sub/c", "3")
		wantBody(t, f, "a", "new")
	})
}

// TC-OUT-FS-LINK: 作れない時は 何も変えず 訳を分けて返す。
func TestLink_TC_OUT_FS_LINK_refuses(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.WriteFile("a", []byte("mine")), f.WriteFile("file", []byte("theirs")), f.WriteFile("dir/in", []byte("in")),
			f.Symlink("file", "link"), f.Symlink("none", "dangling"), f.Symlink("dir", "dirlink"))
		other := errors.New("その他の誤り")
		for _, c := range []struct {
			from, to string
			want     error
		}{
			{"a", "file", fs.ErrExist},
			{"a", "dir", fs.ErrExist},
			{"a", "link", fs.ErrExist},
			{"a", "dangling", fs.ErrExist},
			{"a", "dirlink", fs.ErrExist},
			{"a", "dirlink/in", fs.ErrExist},
			{"a", "a", fs.ErrExist},
			{"a", ".", fs.ErrExist},
			{"none", "new", fs.ErrNotExist},
			{"none", "file", fs.ErrNotExist},
			{"none", ".", fs.ErrNotExist},
			{"a", "no/new", fs.ErrNotExist},
			{"a", "no/sub/new", fs.ErrNotExist},
			{"dir", "new", other},
			{"dir", "file", other},
			{".", "new", other},
			{"link", "new", other},
			{"dangling", "new", other},
			{"dirlink", "new", other},
			{"a", "file/new", other},
			{"../a", "new", outside.ErrOutsideRoot},
			{"a", "../new", outside.ErrOutsideRoot},
		} {
			err := f.Link(c.from, c.to)
			got := "誤り無し"
			switch {
			case errors.Is(err, fs.ErrExist):
				got = fs.ErrExist.Error()
			case errors.Is(err, fs.ErrNotExist):
				got = fs.ErrNotExist.Error()
			case errors.Is(err, outside.ErrOutsideRoot):
				got = outside.ErrOutsideRoot.Error()
			case err != nil:
				got = other.Error()
			}
			if got != c.want.Error() {
				t.Errorf("Link(%s, %s) = %v (%s。want %v)", c.from, c.to, err, got, c.want)
			}
		}
		for p, body := range map[string]string{"a": "mine", "file": "theirs", "dir/in": "in", "link": "theirs"} {
			wantBody(t, f, p, body)
		}
		if tg, err := f.Readlink("dangling"); err != nil || tg != "none" {
			t.Errorf("dangling = %q, %v", tg, err)
		}
		list, err := f.ReadDir(".")
		if err != nil || len(list) != 6 {
			t.Errorf("断られた後の根 = %v, %v (want 6 件)", list, err)
		}
	})
}

// TC-OUT-FS-LINK: 同時に呼んだうち 作れるのは 1 つで 残りは fs.ErrExist。残る中身は 作れた物の全文。
func TestLink_TC_OUT_FS_LINK_race(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		const n = 8
		for i := range n {
			mustOK(t, f.WriteFile(fmt.Sprintf("tmp%d", i), fmt.Appendf(nil, "body%d", i)))
		}
		var made, lost atomic.Int32
		winner := atomic.Int32{}
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				switch err := f.Link(fmt.Sprintf("tmp%d", i), "key"); {
				case err == nil:
					made.Add(1)
					winner.Store(int32(i))
				case errors.Is(err, fs.ErrExist):
					lost.Add(1)
				default:
					t.Errorf("同時の Link = %v", err)
				}
			})
		}
		wg.Wait()
		if made.Load() != 1 || lost.Load() != n-1 {
			t.Fatalf("作れた = %d・在った = %d (want 1・%d)", made.Load(), lost.Load(), n-1)
		}
		wantBody(t, f, "key", fmt.Sprintf("body%d", winner.Load()))
	})
}

// TC-OUT-FS-WRITESYNC: WriteFileSync は WriteFile と同じ動きをする。
func TestWriteFileSync_TC_OUT_FS_WRITESYNC(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.WriteFileSync("d/sub/a", []byte("long body")), f.WriteFileSync("d/sub/a", []byte("two")))
		wantBody(t, f, "d/sub/a", "two")
		if info, err := f.Stat("d/sub/a"); err != nil || info.Mode != 0o600 {
			t.Errorf("作った file = %+v, %v (want 0600)", info, err)
		}
		if info, err := f.Stat("d/sub"); err != nil || info.Mode != 0o700 {
			t.Errorf("作った dir = %+v, %v (want 0700)", info, err)
		}
		mustOK(t, f.Symlink("sub/a", "d/link"), f.Symlink("sub/new", "d/dangling"),
			f.WriteFileSync("d/link", []byte("via")), f.WriteFileSync("d/dangling", nil))
		wantBody(t, f, "d/sub/a", "via")
		wantBody(t, f, "d/sub/new", "")
		// target の .. は 今の dir の親へ、symlink を通った後なら その先の親へ戻る。
		mustOK(t, f.MkdirAll("p/x"), f.MkdirAll("p/y/in"), f.Symlink("../y", "p/x/up"), f.Symlink("up/in/../k", "p/x/k"), f.Symlink("p/y/in", "far"), f.Symlink("far/../z", "z"),
			f.WriteFileSync("p/x/up/f", []byte("up")), f.WriteFileSync("p/x/k", []byte("k")), f.WriteFileSync("z", []byte("z")))
		wantBody(t, f, "p/y/f", "up")
		wantBody(t, f, "p/y/k", "k")
		wantBody(t, f, "p/y/z", "z")
		for _, p := range []string{".", "d", "d/sub/a/x"} {
			if err := f.WriteFileSync(p, []byte("x")); err == nil {
				t.Errorf("WriteFileSync(%s) が 誤りを返さない", p)
			}
		}
		if err := f.WriteFileSync("../x", nil); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("根の外の WriteFileSync = %v (want ErrOutsideRoot)", err)
		}
	})
}

// TC-OUT-FS-LINK・TC-OUT-FS-WRITESYNC (mock だけ): 記録の名前で WriteFile と見分けられ、test が置いた値も 実体に付く。
func TestLink_TC_OUT_FS_LINK_mock(t *testing.T) {
	f, err := outsidemock.NewPrivateFS(outsidemock.Tree{"old": "x"})
	mustOK(t, err)
	mustOK(t, f.WriteFileSync("tmp", []byte("k")), f.Link("tmp", "key"), f.SetOwner("key", outside.FileOwner{UID: 501, Known: true}))
	calls := f.Calls()
	if len(calls) != 2 || calls[0].Method != "WriteFileSync" || calls[1].Method != "Link" || fmt.Sprint(calls[1].Args) != "[tmp key]" {
		t.Errorf("記録 = %+v", calls)
	}
	if info, err := f.Stat("tmp"); err != nil || info.Owner.UID != 501 {
		t.Errorf("もう片方の名前の持ち主 = %+v, %v (want 501)", info.Owner, err)
	}
}
