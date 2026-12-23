package outside

import (
	"os"

	"github.com/aimglow/outside/go/internal/rule"
)

// syncFile は 開いた file か dir を disk に書き終える (darwin は F_FULLFSYNC)。
var syncFile = (*os.File).Sync

// syncDirs は c を引くのに通る dir を 全部 fsync する。c が symlink を通れば その先の dir と その symlink を持つ dir も。
// followLast は 最後の名前が symlink の時に その先も含めるか (書いた file は 先に在る)。
func syncDirs(r *os.Root, c string, followLast bool) error {
	_, dirs, err := rule.Resolve(c, followLast, func(p string) (string, bool, error) {
		info, err := r.Lstat(p)
		if err != nil {
			return "", false, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return "", false, nil
		}
		target, err := r.Readlink(p)
		return target, true, err
	})
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if err := syncDir(r, d); err != nil {
			return err
		}
	}
	return nil
}

func syncDir(r *os.Root, d string) error {
	f, err := r.Open(d)
	if err != nil {
		return err
	}
	defer f.Close()
	return syncFile(f)
}
