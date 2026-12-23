package outside_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-BIRTHTIME (real、darwin): stat の birthtime を返す。
func TestFSBirthTime_TC_OUT_FS_BIRTHTIME_real(t *testing.T) {
	dir := testDir(t)
	f, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now()
	ok(f.WriteFile("d/a", []byte("x")))
	ok(f.Symlink("a", "d/l"))
	after := time.Now()
	const grain = 2 * time.Second
	born := map[string]time.Time{}
	for _, p := range []string{"d", "d/a", "d/l"} {
		got := birthOfPath(t, f.Lstat, p)
		if got.Before(before.Add(-grain)) || got.After(after.Add(grain)) {
			t.Errorf("%s の BirthTime = %v (want %v〜%v)", p, got, before, after)
		}
		born[p] = got
	}
	if got := birthOfPath(t, f.Stat, "d/l"); !got.Equal(born["d/a"]) {
		t.Errorf("symlink の Stat の BirthTime = %v (want 先の file の %v)", got, born["d/a"])
	}

	// 更新時刻だけを 先へ動かす・中を出入りさせる・dir ごと移す。どれでも動かない。
	future := after.Add(time.Hour)
	for _, p := range []string{"d", "d/a"} {
		ok(os.Chtimes(filepath.Join(dir, p), future, future))
	}
	ok(f.WriteFile("d/a", []byte("y")))
	ok(f.AppendFile("d/a", []byte("z")))
	ok(f.WriteFile("d/b", nil))
	ok(f.Remove("d/b"))
	ok(os.Chtimes(filepath.Join(dir, "d", "a"), future, future))
	ok(f.Rename("d", "e"))
	for from, to := range map[string]string{"d": "e", "d/a": "e/a", "d/l": "e/l"} {
		if got := birthOfPath(t, f.Lstat, to); !got.Equal(born[from]) {
			t.Errorf("%s の BirthTime = %v (want 動かず %v)", to, got, born[from])
		}
	}

	// 作り直すと 前より後。
	ok(f.RemoveAll("e"))
	ok(f.MkdirAll("e"))
	if got := birthOfPath(t, f.Stat, "e"); !got.After(born["d"]) {
		t.Errorf("作り直した dir の BirthTime = %v (want %v より後)", got, born["d"])
	}

	// 更新時刻を 作成より前へ直すと OS が 作成時刻も下げる (FileInfo.BirthTime に書いた OS の振る舞い)。
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	ok(os.Chtimes(filepath.Join(dir, "e"), old, old))
	if got := birthOfPath(t, f.Stat, "e"); !got.Equal(old) {
		t.Errorf("更新時刻を 2001 年へ直した dir の BirthTime = %v (want %v)", got, old)
	}
}

// 作成時刻を持たない file system (devfs) は 零の時刻。更新時刻で埋めない。
func TestFSBirthTime_TC_OUT_FS_BIRTHTIME_devfs(t *testing.T) {
	f, err := outside.NewFS("/dev")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{".", "null"} {
		if got := birthOfPath(t, f.Stat, p); !got.IsZero() {
			t.Errorf("/dev/%s の BirthTime = %v (want 零の時刻)", p, got)
		}
	}
}
