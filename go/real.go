package outside

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aimglow/outside/go/internal/rule"
)

// この file が 本物の実装 (real)。外を直に呼ぶのは ここだけ。

type realClock struct{}

// NewClock は 実の時計を返す。
func NewClock() Clock { return realClock{} }

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) Sleep(d time.Duration)                  { time.Sleep(d) }
func (realClock) NewTimer(d time.Duration) Timer         { return realTimer{time.NewTimer(d)} }
func (realClock) NewTicker(d time.Duration) Ticker       { return realTicker{time.NewTicker(d)} }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

type realTimer struct{ t *time.Timer }

func (t realTimer) C() <-chan time.Time        { return t.t.C }
func (t realTimer) Stop() bool                 { return t.t.Stop() }
func (t realTimer) Reset(d time.Duration) bool { return t.t.Reset(d) }

type realTicker struct{ t *time.Ticker }

func (t realTicker) C() <-chan time.Time { return t.t.C }
func (t realTicker) Stop()               { t.t.Stop() }

type realEnv struct{}

// NewEnv は process の環境変数を読み 置き 外す口を返す。
func NewEnv() Env { return realEnv{} }

func (realEnv) Lookup(name string) (string, bool) { return os.LookupEnv(name) }

// LookupUntracked は os を通らずに引く (os.LookupEnv は 名前を test の入力の記録 (-test.testlogfile) に書く)。
func (realEnv) LookupUntracked(name string) (string, bool) { return syscall.Getenv(name) }

func (realEnv) Names() []string { return rule.EnvNames(os.Environ()) }

func (realEnv) Set(name, value string) error {
	if err := rule.EnvName(name); err != nil {
		return err
	}
	if err := rule.EnvValue(value); err != nil {
		return err
	}
	if err := os.Setenv(name, value); err != nil {
		return fmt.Errorf("outside: 環境変数 %s を置けない: %w", name, err)
	}
	return nil
}

func (realEnv) Unset(name string) error {
	if err := rule.EnvName(name); err != nil {
		return err
	}
	if err := os.Unsetenv(name); err != nil {
		return fmt.Errorf("outside: 環境変数 %s を外せない: %w", name, err)
	}
	return nil
}

// realFS は root を根とする FS。filePerm・dirPerm は この FS が新しく作る file と dir の権限
// (umask に依らず この値になるよう 作った物にだけ Chmod を当てる。既に在る物の権限は変えない)。
type realFS struct {
	root     string
	filePerm fs.FileMode
	dirPerm  fs.FileMode
}

// NewFS は root を根とする口を返す。作る file は 0644・dir は 0755。root が dir として在らなければ 誤り
// (無い = fs.ErrNotExist / 辿る権限が無い = fs.ErrPermission / root か その途中が dir でない = syscall.ENOTDIR に errors.Is で当たる。symlink は 先を見る)。
// root を開かずに確かめる ∴ root も その親も 読む権限は要らず 辿れれば足りる (絶対 path の dir が在るかだけを見る時にも使える)。中を触る時に 初めて root を開く。
// NewPrivateFS・NewReadOnlyFS・NewExecFS も 同じ確かめと誤り。
func NewFS(root string) (FS, error) {
	return newRealFS(root, 0o644, 0o755)
}

// NewPrivateFS は root を根とする 秘密を置く口を返す。作る file は 0600・dir は 0700 (同じ機体の他の user に読ませない)。
// root が dir として在らなければ 誤り。root 自身の権限は変えない。
func NewPrivateFS(root string) (FS, error) {
	return newRealFS(root, 0o600, 0o700)
}

// NewReadOnlyFS は root を根とする 読み取り専用の file を置く口を返す。作る file は 0444・dir は 0755
// (完了の印など 一度書いたら上書きさせない物)。その file への 2 度目の書き込みは fs.ErrPermission。root 自身の権限は変えない。
func NewReadOnlyFS(root string) (FS, error) {
	return newRealFS(root, 0o444, 0o755)
}

// NewExecFS は root を根とする 実行 file を置く口を返す。作る file は 0755・dir は 0755
// (test が PATH や差込点に置く 偽の program の script 等)。root 自身の権限は変えない。
func NewExecFS(root string) (FS, error) {
	return newRealFS(root, 0o755, 0o755)
}

func newRealFS(root string, filePerm, dirPerm fs.FileMode) (FS, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("outside: FS の根が無い: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("outside: FS の根が dir ではない: %s: %w", root, syscall.ENOTDIR)
	}
	return realFS{root: root, filePerm: filePerm, dirPerm: dirPerm}, nil
}

// mkdirAll は 整えた c と その親の dir を 無ければ作る。新しく作った dir にだけ dirPerm を当てる。
// 途中の名前が dir 以外 (file・dir を指さない symlink) なら 誤り。symlink は 根の中で辿る (os.Root が止める)。
func (f realFS) mkdirAll(r *os.Root, c string) error {
	if c == "." {
		return nil
	}
	parts := strings.Split(c, "/")
	for i := range parts {
		d := strings.Join(parts[:i+1], "/")
		err := r.Mkdir(d, f.dirPerm)
		if err == nil {
			if err := r.Chmod(d, f.dirPerm); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		info, serr := r.Stat(d)
		if serr != nil {
			return serr
		}
		if !info.IsDir() {
			return &fs.PathError{Op: "mkdir", Path: d, Err: errors.New("dir ではない物が在る")}
		}
	}
	return nil
}

// openForWrite は c を書くために開く。無ければ filePerm で作り 権限を当てる (新しく作った時だけ)。
// flag は O_WRONLY に足す物 (O_TRUNC か O_APPEND)。c が 先の無い symlink なら 先を新しく作る。
func (f realFS) openForWrite(r *os.Root, c string, flag int) (*os.File, error) {
	return f.openOrCreate(r, c, os.O_WRONLY|flag)
}

// openOrCreate は c を flag (読み書きの向きを含む) で開く。作り方の決めは openForWrite と同じ。
func (f realFS) openOrCreate(r *os.Root, c string, flag int) (*os.File, error) {
	file, err := r.OpenFile(c, os.O_CREATE|os.O_EXCL|flag, f.filePerm)
	if err == nil {
		return f.fixNew(file)
	}
	if !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	// 何かが在る (file・dir・symlink)。在る file は 権限を変えずに開く。
	file, err = r.OpenFile(c, flag, 0)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return file, err
	}
	// 先の無い symlink: 辿った先を作る (先は 新しい file)。
	file, err = r.OpenFile(c, os.O_CREATE|flag, f.filePerm)
	if err != nil {
		return nil, err
	}
	return f.fixNew(file)
}

// fixNew は 新しく作った file に filePerm を当てる (umask で削られた bit を戻し 決めた権限にする)。
func (f realFS) fixNew(file *os.File) (*os.File, error) {
	if err := file.Chmod(f.filePerm); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// open は path を確かめて 根を開く。symlink で根の外へ出る path は os.Root が止める。
func (f realFS) open(p string) (*os.Root, string, error) {
	c, err := rule.CleanRel(p)
	if err != nil {
		return nil, "", err
	}
	r, err := os.OpenRoot(f.root)
	if err != nil {
		return nil, "", err
	}
	return r, c, nil
}

func (f realFS) ReadFile(p string) ([]byte, error) {
	r, c, err := f.open(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.ReadFile(c)
}

func (f realFS) WriteFile(p string, data []byte) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	return f.writeFile(r, c, data, os.O_TRUNC, false)
}

// WriteFileSync は 書いて fsync した後 path を引くのに通る dir を fsync する。
func (f realFS) WriteFileSync(p string, data []byte) error {
	return f.writeSync("writesync", p, data, os.O_TRUNC)
}

// writeSync は WriteFileSync と AppendFileSync の共通の形。mode は O_TRUNC か O_APPEND。
func (f realFS) writeSync(op, p string, data []byte, mode int) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	if !canSyncDir {
		return &fs.PathError{Op: op, Path: c, Err: errors.ErrUnsupported}
	}
	if err := f.writeFile(r, c, data, mode, true); err != nil {
		return err
	}
	return syncDirs(r, c, true)
}

// writeFile は c に data を書く。mode は O_TRUNC か O_APPEND。sync なら 閉じる前に fsync し 書いた後の誤りを ErrNotSynced にする。
func (f realFS) writeFile(r *os.Root, c string, data []byte, mode int, sync bool) error {
	if err := f.mkdirAll(r, path.Dir(c)); err != nil {
		return err
	}
	file, err := f.openForWrite(r, c, mode)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if !sync {
		return file.Close()
	}
	if err := syncFile(file); err != nil {
		file.Close()
		return notSynced(err)
	}
	return notSynced(file.Close())
}

func (f realFS) ReadDir(p string) ([]DirEntry, error) {
	r, c, err := f.open(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	entries, err := fs.ReadDir(r.FS(), c)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, DirEntry{Name: e.Name(), IsDir: e.IsDir()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f realFS) Stat(p string) (FileInfo, error) {
	r, c, err := f.open(p)
	if err != nil {
		return FileInfo{}, err
	}
	defer r.Close()
	info, err := r.Stat(c)
	if err != nil {
		return FileInfo{}, err
	}
	if info.IsDir() {
		return FileInfo{Name: path.Base(c), IsDir: true, Mode: info.Mode().Perm(), EntriesTime: entriesTime(info), BirthTime: birthTime(info), Owner: fileOwner(info), ID: fileID(info)}, nil
	}
	return FileInfo{Name: path.Base(c), Size: info.Size(), Mode: info.Mode().Perm(), ModTime: info.ModTime(), BirthTime: birthTime(info), Owner: fileOwner(info), ID: fileID(info)}, nil
}

// entriesTime は dir の更新時刻。1970 年以前は dir の時刻を持たない file system の値と読み 零の時刻 (測れない) にする。
func entriesTime(info fs.FileInfo) time.Time {
	if t := info.ModTime(); t.Unix() > 0 {
		return t
	}
	return time.Time{}
}

func (f realFS) Remove(p string) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	if c == "." {
		return fmt.Errorf("outside: 根は消せない")
	}
	return r.Remove(c)
}

func (f realFS) Open(p string) (io.ReadCloser, error) {
	r, c, err := f.open(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	// Root から開いた file は Root を閉じても読める (file は 自分の記述子を持つ)。
	file, err := r.Open(c)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if info.IsDir() {
		file.Close()
		return nil, &fs.PathError{Op: "open", Path: c, Err: errors.New("dir は読めない")}
	}
	return file, nil
}

// openAppend は p を 末尾に足す形で開いた OS の file を返す (無ければ filePerm で作り 親の dir も作る)。
func (f realFS) openAppend(p string) (*os.File, error) {
	r, c, err := f.open(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if err := f.mkdirAll(r, path.Dir(c)); err != nil {
		return nil, err
	}
	return f.openForWrite(r, c, os.O_APPEND)
}

// appendOpener は 子や この process の fd へ渡す OS の file を 末尾に足す形で開ける FS (real の FS と RunTool の FS)。
type appendOpener interface {
	openAppend(p string) (*os.File, error)
}

// openAppendFile は out の p を 末尾に足す形で開く。out が real の FS でなければ 誤り。
func openAppendFile(out FS, p string) (*os.File, error) {
	a, ok := out.(appendOpener)
	if !ok {
		return nil, errors.New("outside: out は real の FS でない (子や fd へ渡す OS の file を開けない)")
	}
	return a.openAppend(p)
}

func (f realFS) AppendFile(p string, data []byte) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	return f.writeFile(r, c, data, os.O_APPEND, false)
}

// AppendFileSync は 足して fsync した後 path を引くのに通る dir を fsync する (file を作った者が dir を fsync し終えたかは 分からない ∴ 毎回)。
func (f realFS) AppendFileSync(p string, data []byte) error {
	return f.writeSync("appendsync", p, data, os.O_APPEND)
}

func (f realFS) CreateExclusive(p string, data []byte) (bool, error) {
	r, c, err := f.open(p)
	if err != nil {
		return false, err
	}
	defer r.Close()
	if c == "." {
		return false, nil // 根は いつも在る。
	}
	if err := f.mkdirAll(r, path.Dir(c)); err != nil {
		return false, err
	}
	file, err := r.OpenFile(c, os.O_CREATE|os.O_EXCL|os.O_WRONLY, f.filePerm)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if file, err = f.fixNew(file); err != nil {
		return true, err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return true, err
	}
	return true, file.Close()
}

// OverwriteAt は 開く前に 普通の file かを見る (named pipe を書く形で開くと 読み手が来るまで止まる)。長さは 開いた file で見る。
func (f realFS) OverwriteAt(p string, off int64, data []byte) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	info, err := r.Stat(c)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return &fs.PathError{Op: "overwrite", Path: c, Err: errors.New("普通の file でない")}
	}
	file, err := r.OpenFile(c, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if err := overwriteOpen(file, c, off, data); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// overwriteOpen は 開いた file の範囲を確かめ data を書いて fsync する。
func overwriteOpen(file *os.File, c string, off int64, data []byte) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := rule.CheckOverwrite(info.Size(), off, len(data)); err != nil {
		return &fs.PathError{Op: "overwrite", Path: c, Err: err}
	}
	if len(data) == 0 {
		return nil
	}
	if _, err := file.WriteAt(data, off); err != nil {
		return err
	}
	return notSynced(syncFile(file))
}

// heldLocks は この process が握っている lock の file。unlock を捨てた呼び手の file が GC で閉じて 印が外れるのを防ぐ。
var heldLocks sync.Map // *os.File → struct{}

func (f realFS) TryLock(p string) (func(), bool, error) { return f.tryLock(p, false) }

func (f realFS) TryRLock(p string) (func(), bool, error) { return f.tryLock(p, true) }

// tryLock は 開く前に 普通の file かを見る (named pipe を開くと 相手が来るまで止まる)。在る file は 読むだけで開く (flock は 読む fd にも掛かる)。
// shared (共有の印) なら 無い file を作らない。
func (f realFS) tryLock(p string, shared bool) (func(), bool, error) {
	r, c, err := f.open(p)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	info, err := r.Stat(c)
	switch {
	case err == nil && !info.Mode().IsRegular():
		return nil, false, &fs.PathError{Op: "lock", Path: c, Err: errors.New("普通の file でない")}
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, false, err
	}
	var file *os.File
	if shared {
		file, err = r.Open(c)
	} else if err = f.mkdirAll(r, path.Dir(c)); err == nil {
		file, err = f.openOrCreate(r, c, os.O_RDONLY)
	}
	if err != nil {
		return nil, false, err
	}
	ok, err := flockTry(file, shared)
	if err != nil || !ok {
		file.Close()
		if err != nil {
			err = &fs.PathError{Op: "lock", Path: c, Err: err}
		}
		return nil, false, err
	}
	heldLocks.Store(file, struct{}{})
	var once sync.Once
	return func() {
		once.Do(func() {
			// 閉じる前に外す: 起こしかけの子が 同じ file を一時 握っていても その場で外れる。
			flockRelease(file)
			file.Close()
			heldLocks.Delete(file)
		})
	}, true, nil
}

func (f realFS) MkdirAll(p string) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	return f.mkdirAll(r, c)
}

func (f realFS) Lstat(p string) (FileInfo, error) {
	r, c, err := f.open(p)
	if err != nil {
		return FileInfo{}, err
	}
	defer r.Close()
	info, err := r.Lstat(c)
	if err != nil {
		return FileInfo{}, err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		// symlink の権限の bit は OS ごとに違い 使われない ∴ 0。
		return FileInfo{Name: path.Base(c), IsSymlink: true, BirthTime: birthTime(info), Owner: fileOwner(info), ID: fileID(info)}, nil
	case info.IsDir():
		return FileInfo{Name: path.Base(c), IsDir: true, Mode: info.Mode().Perm(), EntriesTime: entriesTime(info), BirthTime: birthTime(info), Owner: fileOwner(info), ID: fileID(info)}, nil
	}
	return FileInfo{Name: path.Base(c), Size: info.Size(), Mode: info.Mode().Perm(), ModTime: info.ModTime(), BirthTime: birthTime(info), Owner: fileOwner(info), ID: fileID(info)}, nil
}

func (f realFS) Rename(from, to string) error { return f.rename(from, to, false) }

func (f realFS) RenameSync(from, to string) error { return f.rename(from, to, true) }

func (f realFS) rename(from, to string, sync bool) error {
	r, cf, err := f.open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	ct, err := rule.CleanRel(to)
	if err != nil {
		return err
	}
	if sync && !canSyncDir {
		return renameErr(cf, ct, errors.ErrUnsupported)
	}
	if cf == "." || ct == "." {
		return renameErr(cf, ct, errors.New("根は移せない"))
	}
	src, err := r.Lstat(cf)
	if err != nil {
		return err
	}
	if cf == ct && !sync {
		return nil
	}
	if cf != ct && src.IsDir() && rule.Within(ct, cf) {
		return renameErr(cf, ct, errors.New("dir を 自分の下へは移せない"))
	}
	// 移し先の dir は 置き換えない (os.Rename と同じ。OS ごとの違いを出さない)。
	if dst, err := r.Lstat(ct); cf != ct && err == nil && dst.IsDir() {
		return renameErr(cf, ct, errors.New("移し先に dir が在る"))
	}
	if !sync {
		return r.Rename(cf, ct)
	}
	// 移した後は from の途中の symlink が置き換わっている事がある ∴ dir は 移す前に解く。
	dirs, err := renameDirs(r, cf, ct)
	if err != nil {
		return err
	}
	if cf != ct {
		if err := r.Rename(cf, ct); err != nil {
			return err
		}
	}
	return syncAll(r, dirs)
}

// Link は os.Root.Link (在る to には EEXIST) の後 to を引くのに通る dir を fsync する。
func (f realFS) Link(from, to string) error {
	r, cf, err := f.open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	ct, err := rule.CleanRel(to)
	if err != nil {
		return err
	}
	if !canSyncDir {
		return linkErr(cf, ct, errors.ErrUnsupported)
	}
	src, err := r.Lstat(cf)
	if err != nil {
		return err
	}
	if !src.Mode().IsRegular() {
		return linkErr(cf, ct, errors.New("from が 普通の file でない"))
	}
	if ct == "." {
		return linkErr(cf, ct, fs.ErrExist) // 根は いつも在る。
	}
	if err := r.Link(cf, ct); err != nil {
		return err
	}
	return syncDirs(r, ct, false)
}

// linkErr は Link が 自分で止めた誤り (mock と同じ形)。
func linkErr(from, to string, err error) error {
	return &fs.PathError{Op: "link", Path: from + " -> " + to, Err: err}
}

// renameErr は Rename が 自分で止めた誤り (mock と同じ形)。
func renameErr(from, to string, err error) error {
	return &fs.PathError{Op: "rename", Path: from + " -> " + to, Err: err}
}

func (f realFS) RemoveAll(p string) error {
	r, c, err := f.open(p)
	if err != nil {
		return err
	}
	defer r.Close()
	if c == "." {
		return &fs.PathError{Op: "removeall", Path: c, Err: errors.New("根は消せない")}
	}
	return r.RemoveAll(c)
}

// Symlink は 同じ dir に 一時の名前で symlink を作り Rename で link へ付け替える (途中で link が無い時を作らない)。
// 付け替えに失敗したら 一時の物を消す。target は 文字列のまま渡す (os.Root.Symlink は target を確かめない)。
func (f realFS) Symlink(target, link string) error {
	r, c, err := f.open(link)
	if err != nil {
		return err
	}
	defer r.Close()
	if c == "." {
		return symlinkErr(c, errors.New("根は link にできない"))
	}
	if target == "" {
		return symlinkErr(c, errors.New("target が空"))
	}
	if info, err := r.Lstat(c); err == nil {
		if info.Mode()&fs.ModeSymlink == 0 {
			if info.IsDir() {
				return symlinkErr(c, errors.New("link に dir が在る"))
			}
			return symlinkErr(c, errors.New("link に file が在る"))
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := path.Join(path.Dir(c), "."+path.Base(c)+".outside-link-"+hex.EncodeToString(b[:]))
	if err := r.Symlink(target, tmp); err != nil {
		return err
	}
	if err := r.Rename(tmp, c); err != nil {
		_ = r.Remove(tmp)
		return err
	}
	return nil
}

// symlinkErr は Symlink が 自分で止めた誤り (mock と同じ形)。
func symlinkErr(link string, err error) error {
	return &fs.PathError{Op: "symlink", Path: link, Err: err}
}

func (f realFS) Readlink(p string) (string, error) {
	r, c, err := f.open(p)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return r.Readlink(c)
}

type realSysInfo struct{}

// NewSysInfo は 動いている機体と process の値を返す口を返す。
func NewSysInfo() SysInfo { return realSysInfo{} }

func (realSysInfo) Hostname() (string, error) {
	name, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("outside: host の名前が引けない: %w", err)
	}
	if name == "" {
		return "", fmt.Errorf("outside: host の名前が空")
	}
	return name, nil
}

func (realSysInfo) HomeDir() (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("outside: home の dir が引けない: %w", err)
	}
	if dir == "" {
		return "", fmt.Errorf("outside: home の dir が空")
	}
	return dir, nil
}

// nonEmpty は 引けた値が空でなければ返す。誤りか空なら what を名乗る誤り。
func nonEmpty(what string, v string, err error) (string, error) {
	if err != nil {
		return "", fmt.Errorf("outside: %s が引けない: %w", what, err)
	}
	if v == "" {
		return "", fmt.Errorf("outside: %s が空", what)
	}
	return v, nil
}

func (realSysInfo) ConfigDir() (string, error) {
	v, err := os.UserConfigDir()
	return nonEmpty("user の設定の置き場", v, err)
}

func (realSysInfo) CacheDir() (string, error) {
	v, err := os.UserCacheDir()
	return nonEmpty("user の cache の置き場", v, err)
}

func (realSysInfo) Getwd() (string, error) {
	v, err := os.Getwd()
	return nonEmpty("作業 dir", v, err)
}

func (realSysInfo) Executable() (string, error) {
	v, err := os.Executable()
	return nonEmpty("この process の実行 file", v, err)
}

func (realSysInfo) EvalSymlinks(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("outside: %q は 絶対 path でない: %w", p, fs.ErrInvalid)
	}
	out, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("outside: %s の symlink を解けない: %w", p, err)
	}
	return out, nil
}

func (realSysInfo) Pid() int { return os.Getpid() }

func (realSysInfo) Ppid() int { return os.Getppid() }

func (realSysInfo) Uid() int { return os.Getuid() }

func (realSysInfo) UserNameOf(uid int) (string, bool, error) {
	if err := rule.CheckAccountID(uid); err != nil {
		return "", false, err
	}
	u, err := user.LookupId(strconv.Itoa(uid))
	if none := user.UnknownUserIdError(0); errors.As(err, &none) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("outside: user %d の名前を引けない: %w", uid, err)
	}
	return u.Username, true, nil
}

func (realSysInfo) GroupNameOf(gid int) (string, bool, error) {
	if err := rule.CheckAccountID(gid); err != nil {
		return "", false, err
	}
	g, err := user.LookupGroupId(strconv.Itoa(gid))
	if none := user.UnknownGroupIdError(""); errors.As(err, &none) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("outside: group %d の名前を引けない: %w", gid, err)
	}
	return g.Name, true, nil
}

func (realSysInfo) PidAlive(pid int) (bool, error) {
	if err := rule.CheckPid(pid); err != nil {
		return false, err
	}
	alive, err := probePid(pid)
	if err != nil {
		return false, fmt.Errorf("outside: process %d が居るかを測れない: %w", pid, err)
	}
	return alive, nil
}

func (realSysInfo) IsTTY() bool { return isTerminal(os.Stdin) }

func (realSysInfo) IsStdoutTTY() bool { return isTerminal(os.Stdout) }

func (realSysInfo) IsStderrTTY() bool { return isTerminal(os.Stderr) }

type realRandom struct{}

// NewRandom は crypto/rand の乱数を返す口を返す。
func NewRandom() Random { return realRandom{} }

// Read は p を全部埋める (crypto/rand.Read は 誤りを返さない決まり)。
func (realRandom) Read(p []byte) (int, error) { return rand.Read(p) }

type realStopSignal struct{}

// NewStopSignal は process へ届く SIGTERM と SIGINT (WatchWithHangup では SIGHUP も) を受ける口を返す。
func NewStopSignal() StopSignal { return realStopSignal{} }

func (realStopSignal) Watch(parent context.Context) (context.Context, func()) {
	return watchSignals(parent, rule.StopSignals)
}

// hangupHold は 並べた WatchWithHangup の数と 最初の分の前に SIGHUP を無視していたかを持つ (signal の扱いは process に 1 つ)。
var hangupHold struct {
	mu      sync.Mutex
	n       int
	ignored bool
}

// WatchWithHangup は SIGHUP も受け、最後の stop で SIGHUP を 呼ぶ前の扱い (無視していれば 無視) へ戻す。
func (realStopSignal) WatchWithHangup(parent context.Context) (context.Context, func()) {
	hangupHold.mu.Lock()
	if hangupHold.n == 0 {
		hangupHold.ignored = signal.Ignored(rule.Hangup)
	}
	hangupHold.n++
	ctx, stop := watchSignals(parent, rule.HangupSignals)
	hangupHold.mu.Unlock()
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			hangupHold.mu.Lock()
			defer hangupHold.mu.Unlock()
			stop()
			hangupHold.n--
			if hangupHold.n == 0 && hangupHold.ignored {
				signal.Ignore(rule.Hangup)
			}
		})
	}
}

// watchSignals は sigs を受けた時・parent が終わった時・stop を呼んだ時に終わる ctx を返す。
func watchSignals(parent context.Context, sigs []os.Signal) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, sigs...)
	go func() {
		select {
		case sig := <-ch:
			cancel(rule.StopCause(sig))
		case <-ctx.Done():
		}
	}()
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			signal.Stop(ch)
			cancel(context.Canceled)
		})
	}
}

type realIdGen struct{}

// NewIdGen は 呼ぶたびに 違う ID (UUID v4 の形、乱数は crypto/rand) を返す口を返す。
func NewIdGen() IdGen { return realIdGen{} }

func (realIdGen) NewID() string {
	var b [16]byte
	// crypto/rand.Read は 誤りを返さない (読めない時は process を止める) 決まり。
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40 // 版 4
	b[8] = b[8]&0x3f | 0x80 // variant 10
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// worktreeRoot は dir から上へ .git (dir でも file でも) を探し 最初に在った dir を返す。git の program は起こさない。
// ceiling が空でなければ その dir より上へは探さない (ceiling 自身は探す)。見つからなければ 誤り。
func worktreeRoot(dir, ceiling string) (string, error) {
	d, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if ceiling != "" {
		if ceiling, err = filepath.Abs(ceiling); err != nil {
			return "", err
		}
	}
	for {
		_, err := os.Stat(filepath.Join(d, ".git"))
		if err == nil {
			return d, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("%s の .git が確かめられない: %w", d, err)
		}
		parent := filepath.Dir(d)
		if d == ceiling || parent == d {
			return "", fmt.Errorf("%s から上に .git が無い", dir)
		}
		d = parent
	}
}

type realProc struct{ programs map[string]string }

// NewProc は programs (名前 → 実行 file の path) に在る program だけを起こす口を返す。
// path が空の名前は PATH から探す。
func NewProc(programs map[string]string) Proc {
	m := make(map[string]string, len(programs))
	for k, v := range programs {
		m[k] = v
	}
	return realProc{programs: m}
}

// LookPath は 宣言の path を返す。path が空の名前は PATH から探す。実行 file が無ければ exec.ErrNotFound の仲間の誤り。
func (p realProc) LookPath(name string) (string, error) {
	file, ok := p.programs[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUndeclaredProgram, name)
	}
	if file == "" {
		found, err := exec.LookPath(name)
		if err != nil {
			// exec.LookPath の誤りは errors.Is(err, exec.ErrNotFound) で判る。
			return "", fmt.Errorf("outside: program %s が見つからない: %w", name, err)
		}
		return found, nil
	}
	// 宣言の path は 実行できる file かを確かめる (path を持つ名前は exec.LookPath が PATH を探さず その file を見る)。
	if _, err := exec.LookPath(file); err != nil {
		return "", fmt.Errorf("outside: program %s (%s) が見つからない: %w: %v", name, file, exec.ErrNotFound, err)
	}
	return file, nil
}

// Signal は 番号と signal を確かめてから 送る (0 と負の番号は process の group や 全ての process を指すので 必ず先に落とす)。
func (realProc) Signal(pid int, sig os.Signal) error {
	return sendChecked("process", pid, sig, sendSignal)
}

// SignalGroup は Signal と同じ確かめの後 group の全員へ送る。
func (realProc) SignalGroup(pgid int, sig os.Signal) error {
	return sendChecked("process group", pgid, sig, sendGroupSignal)
}

func sendChecked(what string, n int, sig os.Signal, send func(int, syscall.Signal) error) error {
	if err := rule.CheckTarget(n); err != nil {
		return err
	}
	s, err := rule.CheckSignal(sig)
	if err != nil {
		return err
	}
	if err := send(n, s); err != nil {
		return fmt.Errorf("outside: %s %d へ %s を送れない: %w", what, n, s, err)
	}
	return nil
}

// SetNice は Signal と同じ番号の確かめの後 優先度を決める (0 は OS が 自分と読むので 先に落とす)。
func (realProc) SetNice(pid, nice int) error { return niceChecked("process", pid, nice, setNice) }

// SetNiceGroup は SetNice と同じ確かめの後 group の全員の優先度を決める。
func (realProc) SetNiceGroup(pgid, nice int) error {
	return niceChecked("process group", pgid, nice, setGroupNice)
}

func niceChecked(what string, n, nice int, set func(int, int) error) error {
	if err := rule.CheckTarget(n); err != nil {
		return err
	}
	if err := rule.CheckNice(nice); err != nil {
		return err
	}
	if err := set(n, nice); err != nil {
		return fmt.Errorf("outside: %s %d の nice を %d にできない: %w", what, n, nice, err)
	}
	return nil
}

// Exec は この process を 宣言した program で置き換える。成功すれば 戻らない。
func (p realProc) Exec(c Cmd) error {
	file, ok := p.programs[c.Name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUndeclaredProgram, c.Name)
	}
	if err := checkExec(c); err != nil {
		return err
	}
	if file == "" {
		found, err := exec.LookPath(c.Name)
		if err != nil {
			return fmt.Errorf("outside: program %s が見つからない: %w", c.Name, err)
		}
		file = found
	}
	env := append(withoutNames(os.Environ(), c.Unset), c.Env...)
	if err := execProcess(file, append([]string{file}, c.Args...), env); err != nil {
		return fmt.Errorf("outside: program %s で置き換えられない: %w", c.Name, err)
	}
	return nil
}

// Start は 子を 新しい session で起こし 待たずに pid を返す。子の終わりは goroutine で待って片付ける。
func (p realProc) Start(c Cmd, out FS, outPath string) (int, error) {
	file, ok := p.programs[c.Name]
	if !ok {
		return 0, fmt.Errorf("%w: %s", ErrUndeclaredProgram, c.Name)
	}
	if err := checkStart(c); err != nil {
		return 0, err
	}
	if file == "" {
		found, err := exec.LookPath(c.Name)
		if err != nil {
			return 0, fmt.Errorf("outside: program %s が見つからない: %w", c.Name, err)
		}
		file = found
	}
	attr, err := newSessionAttr()
	if err != nil {
		return 0, err
	}
	f, err := openAppendFile(out, outPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	cmd := exec.Command(file, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append(withoutNames(os.Environ(), c.Unset), c.Env...)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = attr
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("outside: program %s を起こせない: %w", c.Name, err)
	}
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}

// checkStart は Start が使わない field (Name・Args・Env・Unset・Dir の外) を渡していれば 誤りを返す。
func checkStart(c Cmd) error {
	var set []string
	if c.Stdin != nil || c.StdinReader != nil {
		set = append(set, "Stdin・StdinReader")
	}
	if c.InheritStdin {
		set = append(set, "InheritStdin")
	}
	if c.StdoutLimit != 0 {
		set = append(set, "StdoutLimit")
	}
	if c.KillGroup || c.KillGrace != 0 {
		set = append(set, "KillGroup・KillGrace")
	}
	if c.NewSession {
		set = append(set, "NewSession")
	}
	if c.Stdout != nil || c.Stderr != nil {
		set = append(set, "Stdout・Stderr")
	}
	if c.OnStart != nil || c.BeforeKill != nil {
		set = append(set, "OnStart・BeforeKill")
	}
	if len(set) > 0 {
		return fmt.Errorf("outside: Start は Name・Args・Env・Unset・Dir だけを使う (渡した %s は 切り離した子に効かない)", strings.Join(set, "・"))
	}
	return nil
}

type realSession struct{}

// NewSession は この process を 端末から切り離す口を返す。
func NewSession() Session { return realSession{} }

// Detach は 向け直す file を先に開き 開けた時だけ SIGHUP・SIGPIPE を無視して fd を向け直す。
func (realSession) Detach(out FS, outPath string) error {
	f, err := openAppendFile(out, outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		return fmt.Errorf("outside: %s を開けない: %w", os.DevNull, err)
	}
	defer null.Close()
	return detachProcess(null, f)
}

// checkExec は Exec が使わない field (Name・Args・Env・Unset の外) を渡していれば 誤りを返す (黙って捨てない)。
func checkExec(c Cmd) error {
	var set []string
	if c.Dir != "" {
		set = append(set, "Dir")
	}
	if c.Stdin != nil || c.StdinReader != nil {
		set = append(set, "Stdin・StdinReader")
	}
	if c.InheritStdin {
		set = append(set, "InheritStdin")
	}
	if c.StdoutLimit != 0 {
		set = append(set, "StdoutLimit")
	}
	if c.KillGroup || c.KillGrace != 0 {
		set = append(set, "KillGroup・KillGrace")
	}
	if c.NewSession {
		set = append(set, "NewSession")
	}
	if c.Stdout != nil || c.Stderr != nil {
		set = append(set, "Stdout・Stderr")
	}
	if c.OnStart != nil || c.BeforeKill != nil {
		set = append(set, "OnStart・BeforeKill")
	}
	if len(set) > 0 {
		return fmt.Errorf("outside: Exec は Name・Args・Env・Unset だけを使う (渡した %s は 置き換えた process に効かない)", strings.Join(set, "・"))
	}
	return nil
}

// Run は 子 process を起こす。子は 親の環境変数に cmd.Env を足した物を受ける。
// ctx の終わりで止めた時は Result.Killed = true で 誤りは ctx の誤りを包む。
func (p realProc) Run(ctx context.Context, c Cmd) (Result, error) {
	none := Result{ExitCode: rule.NoExitCode}
	file, ok := p.programs[c.Name]
	if !ok {
		return none, fmt.Errorf("%w: %s", ErrUndeclaredProgram, c.Name)
	}
	if err := checkOutput(c); err != nil {
		return none, err
	}
	if c.InheritStdin && (c.KillGroup || c.NewSession) && isTerminal(os.Stdin) {
		return none, fmt.Errorf("outside: program %s: 標準入力が端末の時 InheritStdin と KillGroup・NewSession は 一緒に使えない (前景から外れた子は 端末を読んだ所で止まる)", c.Name)
	}
	if file == "" {
		found, err := exec.LookPath(c.Name)
		if err != nil {
			return none, fmt.Errorf("outside: program %s が見つからない: %w", c.Name, err)
		}
		file = found
	}
	cmd := exec.CommandContext(ctx, file, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append(withoutNames(os.Environ(), c.Unset), c.Env...)
	if c.NewSession {
		attr, err := newSessionAttr()
		if err != nil {
			return none, fmt.Errorf("outside: program %s: %w", c.Name, err)
		}
		cmd.SysProcAttr = attr
	}
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	if c.InheritStdin {
		cmd.Stdin = os.Stdin
	}
	var feed *stdinFeed
	if c.StdinReader != nil {
		f, err := newStdinFeed(c.StdinReader)
		if err != nil {
			return none, fmt.Errorf("outside: program %s: %w", c.Name, err)
		}
		feed = f
		cmd.Stdin = f.child
	}
	var stderr bytes.Buffer
	stdout := &limitBuffer{limit: c.StdoutLimit}
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	if c.Stdout != nil {
		cmd.Stdout = c.Stdout
	}
	if c.Stderr != nil {
		cmd.Stderr = c.Stderr
	}
	// stop は ctx の終わりで 止めに入ったかを持つ (exec の Cancel は 別の goroutine から呼ばれる)。
	stop := &procStop{}
	hooks := newRunHooks(c)
	var group *killGroup
	if c.KillGroup {
		grace := c.KillGrace
		if grace <= 0 {
			grace = defaultKillGrace
		}
		g, err := newKillGroup(cmd, grace, stop, hooks.beforeKill)
		if err != nil {
			feed.started(false)
			return none, fmt.Errorf("outside: program %s: %w", c.Name, err)
		}
		group = g
	} else {
		cmd.Cancel = func() error {
			hooks.beforeKill(cmd.Process.Pid)
			err := cmd.Process.Kill()
			if err == nil {
				stop.mark()
			}
			return err
		}
	}
	err := cmd.Start()
	feed.started(err == nil)
	if err == nil {
		hooks.start(cmd.Process.Pid)
		err = cmd.Wait()
	}
	if group != nil {
		group.finish()
	}
	readErr := feed.finish()
	res := Result{ExitCode: rule.NoExitCode, Stdout: stdout.buf.Bytes(), Stderr: stderr.Bytes(), StdoutTruncated: stdout.truncated, Usage: processUsage(cmd.ProcessState)}
	// 起こす前に ctx が終わっていた時 (cmd.Process が無い) も ctx の終わりで止めた事にする。
	if ctxErr := ctx.Err(); ctxErr != nil && (stop.marked() || cmd.Process == nil) {
		res.Killed = true // 止めた子の code は 結果にしない
		if err != nil && errors.Is(err, ctxErr) {
			return res, fmt.Errorf("outside: program %s: %w", c.Name, err)
		}
		return res, fmt.Errorf("outside: program %s を ctx の終わりで止めた: %w (%v)", c.Name, ctxErr, err)
	}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode() // signal で死んだ子は NoExitCode
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() >= 0 {
		err = nil
	}
	if err == nil && readErr != nil {
		return res, fmt.Errorf("outside: program %s の StdinReader: %w", c.Name, readErr)
	}
	if err == nil {
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("outside: program %s: %w", c.Name, err)
	}
	return res, nil
}

// checkOutput は 子を起こす前に Cmd の出力の指定を確かめる (real と mock で同じ誤り)。
func checkOutput(c Cmd) error {
	if c.StdoutLimit < 0 {
		return fmt.Errorf("outside: StdoutLimit が負 (%d)", c.StdoutLimit)
	}
	if c.Stdout != nil && c.StdoutLimit > 0 {
		return errors.New("outside: Stdout の writer と StdoutLimit は 一緒に渡せない")
	}
	if c.Stdin != nil && c.StdinReader != nil {
		return errors.New("outside: Stdin と StdinReader は 一緒に渡せない")
	}
	if c.InheritStdin && (c.Stdin != nil || c.StdinReader != nil) {
		return errors.New("outside: InheritStdin と Stdin・StdinReader は 一緒に渡せない")
	}
	return nil
}

// stdinFeed は Cmd.StdinReader を OS の pipe で 子の標準入力へ流す。
// 子が終わったら 書き口を閉じ reader を待たずに戻る (exec に reader を渡すと 子が終えても 止まった Read を Wait が待つため)。
type stdinFeed struct {
	reader io.Reader
	child  *os.File // 子へ渡す 読み口
	w      *os.File // 親が書く 書き口
	done   chan error
}

func newStdinFeed(r io.Reader) (*stdinFeed, error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("StdinReader の pipe を作れない: %w", err)
	}
	return &stdinFeed{reader: r, child: pr, w: pw, done: make(chan error, 1)}, nil
}

// started は 子を起こした後に呼ぶ。親の読み口を閉じ、起こせていれば 流し始める (起こせなければ reader を読まない)。
func (f *stdinFeed) started(ok bool) {
	if f == nil {
		return
	}
	f.child.Close()
	if !ok {
		f.w.Close()
		f.done <- nil
		return
	}
	go func() { f.done <- f.copy() }()
}

// copy は reader を EOF まで 書き口へ写し 閉じる。reader の誤りを返す。書けない (子が読まなくなった・閉じられた) 時は 誤りにせず止める。
func (f *stdinFeed) copy() error {
	defer f.w.Close()
	buf := make([]byte, 32*1024)
	for {
		n, rerr := f.reader.Read(buf)
		if n > 0 {
			if _, werr := f.w.Write(buf[:n]); werr != nil {
				return nil
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

// finish は 子を待ち終えた後に呼ぶ。書き口を閉じ、流し終えていれば reader の誤りを返す (流している途中なら 待たない)。
func (f *stdinFeed) finish() error {
	if f == nil {
		return nil
	}
	f.w.Close()
	select {
	case err := <-f.done:
		return err
	default:
		return nil
	}
}

// runHooks は Cmd.OnStart と Cmd.BeforeKill を 子の pid で呼ぶ。BeforeKill は OnStart が戻るまで待つ
// (exec の Cancel は Start の直後から 別の goroutine で呼ばれ得る)。
type runHooks struct {
	c       Cmd
	started chan struct{}
}

func newRunHooks(c Cmd) *runHooks { return &runHooks{c: c, started: make(chan struct{})} }

// start は 子を起こせた直後に呼ぶ。
func (h *runHooks) start(pid int) {
	if h.c.OnStart != nil {
		h.c.OnStart(pid)
	}
	close(h.started)
}

// beforeKill は 止める signal を送る前に呼ぶ。
func (h *runHooks) beforeKill(pid int) {
	if h.c.BeforeKill == nil {
		return
	}
	<-h.started
	h.c.BeforeKill(pid)
}

// procStop は ctx の終わりで 止めに入った (signal を送った) かを持つ。
type procStop struct {
	mu   sync.Mutex
	done bool
	at   time.Time
}

func (s *procStop) mark() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.done {
		s.done, s.at = true, time.Now()
	}
}

func (s *procStop) marked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// since は 止めに入った時刻を返す。入っていなければ false。
func (s *procStop) since() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.at, s.done
}

type realWorkdir struct {
	root string
	made []string
}

// NewWorkdir は root を置き場とする口を返す。root が空か dir として在らなければ ErrNoWorkdirRoot。
// system の一時置き場へは 逃がさない。
func NewWorkdir(root string) (Workdir, error) {
	if root == "" {
		return nil, fmt.Errorf("%w: 置き場が宣言されていない", ErrNoWorkdirRoot)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrNoWorkdirRoot, root)
	}
	return &realWorkdir{root: root}, nil
}

func (w *realWorkdir) New(name string) (string, error) {
	if err := rule.WorkdirName(name); err != nil {
		return "", err
	}
	p := filepath.Join(w.root, name)
	if err := os.Mkdir(p, 0o700); err != nil {
		return "", fmt.Errorf("outside: 作業場が作れない: %w", err)
	}
	w.made = append(w.made, p)
	return p, nil
}

func (w *realWorkdir) Path() string {
	if len(w.made) == 0 {
		return ""
	}
	return w.made[len(w.made)-1]
}

func (w *realWorkdir) FS(p string) (FS, error) {
	for _, m := range w.made {
		if m == p {
			return NewFS(p)
		}
	}
	return nil, fmt.Errorf("outside: この口が作っていない作業場: %s", p)
}

func (w *realWorkdir) Cleanup() error {
	var errs []error
	for _, p := range w.made {
		errs = append(errs, os.RemoveAll(p))
	}
	w.made = nil
	return errors.Join(errs...)
}

// RunTool は ツールの入口。declPath の宣言 (outside.toml) を読み 環境を確かめ、
// 合えば real の Set で fn を呼ぶ。合わなければ fn を呼ばず 足りない物を名乗る誤りを返す。
// 宣言の相対 path の基準は requires_git_worktree が true なら git の木の根 (宣言の dir から上へ .git を探す。git の program は起こさない)、
// false なら 宣言の file の dir。
func RunTool(declPath string, fn func(Set) error) error {
	data, err := os.ReadFile(declPath)
	if err != nil {
		return fmt.Errorf("%w: 宣言が読めない: %v", ErrUndetermined, err)
	}
	decl, err := ParseDecl(data)
	if err != nil {
		return err
	}
	root, err := filepath.Abs(filepath.Dir(declPath))
	if err != nil {
		return fmt.Errorf("%w: 宣言の置き場が決まらない: %v", ErrUndetermined, err)
	}
	var worktree func() (string, error)
	if decl.RequiresGitWorktree {
		top, err := worktreeRoot(root, "")
		if err != nil {
			return &MismatchError{Missing: []string{fmt.Sprintf("git の木 (%v)", err)}}
		}
		root = top
		worktree = func() (string, error) { return top, nil }
	}
	fsys, err := NewFS(root)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUndetermined, err)
	}
	programs := make(map[string]string, len(decl.Programs))
	for name := range decl.Programs {
		programs[name] = ""
	}
	base := Base{
		Clock:      NewClock(),
		Env:        NewEnv(),
		FS:         fsys,
		Proc:       NewProc(programs),
		SysInfo:    NewSysInfo(),
		IdGen:      NewIdGen(),
		Random:     NewRandom(),
		StopSignal: NewStopSignal(),
		Session:    NewSession(),
		ProcTable:  NewProcTable(),
		Worktree:   worktree,
		Workdir: func(r string) (Workdir, error) {
			if !filepath.IsAbs(r) {
				r = filepath.Join(root, r)
			}
			return NewWorkdir(r)
		},
		EnsureWorkdir: func(r string) (Workdir, error) {
			p := filepath.Join(root, r)
			if err := os.MkdirAll(p, 0o755); err != nil {
				return nil, fmt.Errorf("%w: %s を作れない: %v", ErrNoWorkdirRoot, p, err)
			}
			return NewWorkdir(p)
		},
	}
	return RunToolWith(decl, base, fn)
}

// withoutNames は NAME=値 の並びから names の名の物を外す。
func withoutNames(env, names []string) []string {
	if len(names) == 0 {
		return env
	}
	drop := make(map[string]bool, len(names))
	for _, n := range names {
		drop[n] = true
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); !drop[name] {
			out = append(out, kv)
		}
	}
	return out
}

// limitBuffer は limit (0 なら 上限なし) bytes までを貯め 超えた分は読み捨てる (子の書き込みは 全部受けた事にする = 子を止めない)。
type limitBuffer struct {
	limit     int
	buf       bytes.Buffer
	truncated bool
}

func (b *limitBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		return b.buf.Write(p)
	}
	room := b.limit - b.buf.Len()
	if room >= len(p) {
		return b.buf.Write(p)
	}
	if room > 0 {
		b.buf.Write(p[:room])
	}
	b.truncated = true
	return len(p), nil
}
