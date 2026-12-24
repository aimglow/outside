package outside_test

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-RENAMESYNC: 移す・置き換えるの動きは Rename と同じ。
func TestRenameSync_TC_OUT_FS_RENAMESYNC(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.WriteFile("d/rec", []byte("old version")), f.WriteFileSync("d/tmp", []byte("new")), f.RenameSync("d/tmp", "d/rec"))
		wantBody(t, f, "d/rec", "new")
		if _, err := f.Lstat("d/tmp"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("移した後の from = %v (want fs.ErrNotExist)", err)
		}
		// to の symlink は 辿らず link 自身を置き換える。dir は 中身ごと移る。
		mustOK(t, f.WriteFile("t", []byte("t")), f.Symlink("d/rec", "l"), f.RenameSync("t", "l"), f.RenameSync("d", "e"), f.Symlink("e", "s"), f.RenameSync("l", "s/in"))
		wantBody(t, f, "e/rec", "new")
		wantBody(t, f, "e/in", "t")
		// 同じ path と 同じ実体の hard link は 何も変えない。
		mustOK(t, f.Link("e/rec", "h"), f.RenameSync("h", "e/rec"), f.RenameSync("h", "h"), f.RenameSync("e", "e"))
		wantBody(t, f, "h", "new")
		wantBody(t, f, "e/rec", "new")
		// from の途中の symlink を 置き換えても 移せる。
		mustOK(t, f.RenameSync("s/in", "s"))
		wantBody(t, f, "s", "t")
	})
}

// TC-OUT-FS-RENAMESYNC: 移せない時は Rename と同じ区分の誤りで 何も変えない。ErrNotSynced とは言わない。
func TestRenameSync_TC_OUT_FS_RENAMESYNC_refuses(t *testing.T) {
	bothPrivateFS(t, func(t *testing.T, f outside.FS) {
		mustOK(t, f.WriteFile("a", []byte("mine")), f.WriteFile("file", []byte("theirs")), f.WriteFile("dir/in", []byte("in")), f.Symlink("../out", "esc"), f.Symlink("none", "dangling"))
		for _, c := range [][2]string{
			{"none", "new"}, {"none", "none"}, {"none", "file"}, {"no/x", "new"}, {"a", "no/new"}, {"a", "dangling/new"}, {"a", "file/new"}, {"file/x", "new"},
			{"a", "dir"}, {"dir", "dir/sub"}, {"dir", "file"}, {"a", "."}, {".", "new"}, {"../a", "new"}, {"a", "../new"},
		} {
			kind := func(err error) string {
				switch {
				case errors.Is(err, outside.ErrNotSynced):
					return "ErrNotSynced"
				case errors.Is(err, fs.ErrNotExist):
					return "無い"
				case errors.Is(err, outside.ErrOutsideRoot):
					return "根の外"
				case err != nil:
					return "その他"
				}
				return "誤り無し"
			}
			got, want := f.RenameSync(c[0], c[1]), f.Rename(c[0], c[1])
			if kind(got) != kind(want) || got == nil || kind(got) == "ErrNotSynced" {
				t.Errorf("RenameSync(%s, %s) = %v (want Rename と同じ %v)", c[0], c[1], got, want)
			}
		}
		// 根の外を指す symlink 越しは 移さずに誤り (区分は約束しない)。
		for _, c := range [][2]string{{"a", "esc/new"}, {"esc/x", "new"}} {
			if err := f.RenameSync(c[0], c[1]); err == nil || errors.Is(err, outside.ErrNotSynced) {
				t.Errorf("RenameSync(%s, %s) = %v (want 移す前の誤り)", c[0], c[1], err)
			}
		}
		for p, body := range map[string]string{"a": "mine", "file": "theirs", "dir/in": "in"} {
			wantBody(t, f, p, body)
		}
		if list, err := f.ReadDir("."); err != nil || len(list) != 5 {
			t.Errorf("断られた後の根 = %v, %v (want 5 件)", list, err)
		}
	})
}

// TC-OUT-FS-RENAMESYNC (mock だけ): 記録の名前と SetSyncErr。
func TestRenameSync_TC_OUT_FS_RENAMESYNC_mock(t *testing.T) {
	f, err := outsidemock.NewPrivateFS(outsidemock.Tree{"tmp": "1", "rec": "0", "tmp2": "2"})
	mustOK(t, err)
	boom := errors.New("fsync の失敗")
	mustOK(t, f.SetSyncErr("rec", boom))
	if err := f.RenameSync("tmp", "rec"); !errors.Is(err, boom) || !errors.Is(err, outside.ErrNotSynced) {
		t.Errorf("SetSyncErr の後の RenameSync = %v", err)
	}
	wantBody(t, f, "rec", "1")
	if err := f.RenameSync("rec", "rec"); !errors.Is(err, outside.ErrNotSynced) {
		t.Errorf("同じ path の RenameSync = %v (want ErrNotSynced)", err)
	}
	mustOK(t, f.Rename("tmp2", "rec"), f.SetSyncErr("rec", nil), f.RenameSync("rec", "x"))
	var got []string
	for _, c := range f.Calls() {
		if c.Method == "Rename" || c.Method == "RenameSync" {
			got = append(got, c.Method+fmt.Sprint(c.Args))
		}
	}
	if fmt.Sprint(got) != "[RenameSync[tmp rec] RenameSync[rec rec] Rename[tmp2 rec] RenameSync[rec x]]" {
		t.Errorf("記録 = %v", got)
	}
}
