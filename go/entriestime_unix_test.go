//go:build unix

package outside_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

func realFSAt(t *testing.T) (string, outside.FS) {
	t.Helper()
	dir := testDir(t)
	f, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, f
}

// TC-OUT-FS-ENTRIESTIME (real): 時刻は OS の今。file system の刻みの分だけ 前に出てよい。
func TestFSEntriesTime_TC_OUT_FS_ENTRIESTIME_real(t *testing.T) {
	entriesTimeShared(t, func(t *testing.T) entriesFS {
		dir, f := realFSAt(t)
		const grain = 2 * time.Second
		before := time.Now().Add(-grain)
		return entriesFS{FS: f,
			age: func(t *testing.T, d string) {
				if err := os.Chtimes(filepath.Join(dir, d), longAgo, longAgo); err != nil {
					t.Fatal(err)
				}
			},
			span: func() (time.Time, time.Time) { return before, time.Now().Add(grain) },
		}
	})

	t.Run("1970 年以前は 測れない", func(t *testing.T) {
		dir, f := realFSAt(t)
		for _, c := range []struct{ set, want time.Time }{
			{time.Unix(0, 0), time.Time{}},
			{time.Unix(0, 5), time.Time{}},
			{time.Unix(-10, 0), time.Time{}},
			{time.Unix(1, 0), time.Unix(1, 0)},
		} {
			if err := os.Chtimes(dir, c.set, c.set); err != nil {
				t.Fatal(err)
			}
			if info, err := f.Stat("."); err != nil || !info.EntriesTime.Equal(c.want) {
				t.Errorf("更新時刻 %v の dir の EntriesTime = %v, %v (want %v)", c.set, info.EntriesTime, err, c.want)
			}
		}
	})
}

func TestFSMkdirFail_TC_OUT_FS_MKDIR_FAIL_real(t *testing.T) {
	_, f := realFSAt(t)
	mkdirFailShared(t, f)
}
