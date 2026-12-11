//go:build unix

package outside_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-MODTIME (real): 書いた file の時刻は OS の今。Chtimes の値を返し AppendFile で動き Rename で保つ。
func TestFSModTime_TC_OUT_FS_MODTIME_real(t *testing.T) {
	dir := testDir(t)
	f, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now()
	modTimeShared(t, f)
	after := time.Now()
	stat := func(p string) time.Time {
		t.Helper()
		info, err := f.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime
	}
	const grain = 2 * time.Second
	if got := stat("d/f.txt"); got.Before(before.Add(-grain)) || got.After(after.Add(grain)) {
		t.Errorf("書いた file の ModTime = %v (want %v〜%v)", got, before, after)
	}
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "d", "f.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	if got := stat("d/f.txt"); !got.Equal(old) {
		t.Errorf("Chtimes の後の ModTime = %v (want %v)", got, old)
	}
	if err := f.AppendFile("d/f.txt", []byte("y")); err != nil {
		t.Fatal(err)
	}
	if got := stat("d/f.txt"); got.Before(before.Add(-grain)) {
		t.Errorf("AppendFile の後の ModTime = %v (want 今へ動く)", got)
	}
	if err := os.Chtimes(filepath.Join(dir, "d", "f.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := f.Rename("d/f.txt", "d/g.txt"); err != nil {
		t.Fatal(err)
	}
	if got := stat("d/g.txt"); !got.Equal(old) {
		t.Errorf("Rename した file の ModTime = %v (want %v)", got, old)
	}
}
