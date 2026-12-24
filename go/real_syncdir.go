package outside

import (
	"fmt"
	"os"
	"path"
	"slices"

	"github.com/aimglow/outside/go/internal/rule"
)

// syncFile は 開いた file か dir を disk に書き終える (darwin は F_FULLFSYNC)。
var syncFile = (*os.File).Sync

// notSynced は 書いた後の誤り err を ErrNotSynced にする (元の誤りも errors.Is で当たる)。nil は nil。
func notSynced(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrNotSynced, err)
}

// syncDirs は c を引くのに通る dir を 全部 fsync する。c が symlink を通れば その先の dir と その symlink を持つ dir も。
// followLast は 最後の名前が symlink の時に その先も含めるか (書いた file は 先に在る)。誤りは ErrNotSynced。
func syncDirs(r *os.Root, c string, followLast bool) error {
	_, dirs, err := resolveIn(r, c, followLast)
	if err != nil {
		return notSynced(err)
	}
	return syncAll(r, dirs)
}

// renameDirs は Rename を残すのに fsync する dir。to の親が先 = 途中で落ちても 前の名前だけが消えて どこからも引けない時を作らない。
func renameDirs(r *os.Root, from, to string) ([]string, error) {
	rf, _, err := resolveIn(r, from, false)
	if err != nil {
		return nil, err
	}
	rt, via, err := resolveIn(r, to, false)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, d := range slices.Concat([]string{path.Dir(rt)}, via, []string{path.Dir(rf)}) {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs, nil
}

func resolveIn(r *os.Root, c string, followLast bool) (resolved string, dirs []string, err error) {
	return rule.Resolve(c, followLast, func(p string) (string, bool, error) {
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
}

// syncAll は dirs を 順に fsync する。誤りは ErrNotSynced。
func syncAll(r *os.Root, dirs []string) error {
	for _, d := range dirs {
		if err := syncDir(r, d); err != nil {
			return notSynced(err)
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
