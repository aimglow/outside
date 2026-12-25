package outside_test

import (
	"io/fs"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-MODTIME (両方に共通の形): dir と symlink の Lstat は 零の時刻、symlink の Stat と IOFS は file の時刻。

func modTimeShared(t *testing.T, f outside.FS) {
	t.Helper()
	if err := f.MkdirAll("d"); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile("d/f.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := f.Symlink("f.txt", "d/link"); err != nil {
		t.Fatal(err)
	}
	file, err := f.Stat("d/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if di, err := f.Stat("d"); err != nil || !di.ModTime.IsZero() {
		t.Errorf("dir の ModTime = %v, %v (want 零の時刻)", di.ModTime, err)
	}
	if li, err := f.Lstat("d/link"); err != nil || !li.ModTime.IsZero() {
		t.Errorf("symlink の Lstat の ModTime = %v, %v (want 零の時刻)", li.ModTime, err)
	}
	if si, err := f.Stat("d/link"); err != nil || !si.ModTime.Equal(file.ModTime) {
		t.Errorf("symlink の Stat の ModTime = %v, %v (want 先の file の %v)", si.ModTime, err, file.ModTime)
	}
	if ii, err := fs.Stat(outside.IOFS(f), "d/f.txt"); err != nil || !ii.ModTime().Equal(file.ModTime) {
		t.Errorf("IOFS の ModTime = %v, %v (want %v)", ii.ModTime(), err, file.ModTime)
	}
}

func TestFSModTime_TC_OUT_FS_MODTIME_mock(t *testing.T) {
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := outsidemock.NewClock(t1)
	f, err := outsidemock.NewFS(outsidemock.Tree{})
	if err != nil {
		t.Fatal(err)
	}
	f.WithClock(clk)
	modTimeShared(t, f)
	stat := func(p string) time.Time {
		t.Helper()
		info, err := f.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime
	}
	if got := stat("d/f.txt"); !got.Equal(t1) {
		t.Errorf("書いた file の ModTime = %v (want clock の今 %v)", got, t1)
	}
	clk.Advance(time.Hour)
	if err := f.AppendFile("d/f.txt", []byte("y")); err != nil {
		t.Fatal(err)
	}
	if got := stat("d/f.txt"); !got.Equal(t1.Add(time.Hour)) {
		t.Errorf("AppendFile の後の ModTime = %v (want %v)", got, t1.Add(time.Hour))
	}
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := f.SetModTime("d/f.txt", old); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename("d/f.txt", "d/g.txt"); err != nil {
		t.Fatal(err)
	}
	if got := stat("d/g.txt"); !got.Equal(old) {
		t.Errorf("SetModTime の後 Rename した file の ModTime = %v (want %v)", got, old)
	}
	if err := f.SetModTime("d", old); err == nil {
		t.Errorf("dir への SetModTime が 誤りにならない")
	}
	plain, err := outsidemock.NewFS(outsidemock.Tree{"a.txt": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if info, err := plain.Stat("a.txt"); err != nil || !info.ModTime.IsZero() {
		t.Errorf("clock の無い FS の ModTime = %v, %v (want 零の時刻)", info.ModTime, err)
	}
}

// plainInfo は 3 つの時刻と 持ち主と ID を外した FileInfo (それらを見ない形の比べに使う。それらは TC-OUT-FS-MODTIME・TC-OUT-FS-ENTRIESTIME・TC-OUT-FS-BIRTHTIME・TC-OUT-FS-OWNER・TC-OUT-FS-ID が見る)。
func plainInfo(i outside.FileInfo) outside.FileInfo {
	i.ModTime = time.Time{}
	i.EntriesTime = time.Time{}
	i.BirthTime = time.Time{}
	i.Owner = outside.FileOwner{}
	i.ID = outside.FileID{}
	return i
}
