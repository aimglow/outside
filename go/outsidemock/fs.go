package outsidemock

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/internal/rule"
)

// Tree は mock の FS に渡す dir の木。根からの相対 path → 中身。
// 末尾 / の path は 空の dir。絶対 path と 根の外へ出る path は NewFS が誤りにする。
type Tree map[string]string

// FS は memory の上の木。disk を触らない。symlink の節 (Symlink で作る) を持つ。
// 辿る操作 (ReadFile・WriteFile・AppendFile・OverwriteAt・TryLock・ReadDir・Stat・Open・MkdirAll) は 根の中に解ける target だけを辿る
// (相対の target は link の dir からの相対。絶対 path と 根の外へ出る target は ErrOutsideRoot。循環は 上限で誤り)。
// Lstat・Remove・RemoveAll・Rename・Readlink は 最後の名前の symlink を辿らず link 自身を扱う (途中の dir の symlink は辿る)。
// 新しく作る file と dir の権限は 作り方で決まる (NewFS = file 0644・dir 0755、NewPrivateFS = file 0600・dir 0700)。
// file と dir ごとに権限を記録し Stat・Lstat の Mode で返す。既に在る file を書いても 権限は変えない。
type FS struct {
	recorder
	st       *fsState
	filePerm fs.FileMode
	dirPerm  fs.FileMode
}

// fsState は memory の木。PrivateView・DefaultView で 同じ木を 違う権限の FS から触れる。
type fsState struct {
	mu    sync.Mutex
	files map[string][]byte
	dirs  map[string]bool
	links map[string]string
	// perms は file と dir の権限 (symlink は持たない)。
	perms map[string]fs.FileMode
	// mtimes は file の最終更新時刻 (dir と symlink は持たない)。clock が在れば 書いた時に その今、無ければ 零の時刻。
	mtimes map[string]time.Time
	clock  outside.Clock
	// births は SetBirthTime・SetLinkBirthTime で置いた 作成時刻 (file・dir・symlink の path ごと。置いていなければ 零の時刻)。
	births map[string]time.Time
	// owners は SetOwner・SetLinkOwner で置いた 持ち主 (置いていなければ Known = false)。
	owners map[string]outside.FileOwner
	// ids は file・dir・symlink の識別 (作った時に 新しい値。書き直し・Rename は保つ)。
	ids map[string]outside.FileID
	// locks は 握られている実体 (TryLock)。lockErrs は SetLockErr で決めた 解いた path → 誤り。
	locks    map[outside.FileID]bool
	lockErrs map[string]error
}

// mockDev は mock の識別の device。inode は 全ての mock の FS で 通しで配る
// (別の木の file が 同じ識別にならない = real の 別の根と同じ)。値そのものは 作った順で変わる (等しいかだけを見る)。
const mockDev = 1

var mockIno atomic.Uint64

// fresh は r に 新しい識別を配り 前に同じ path に在った物の作成時刻と持ち主を忘れる (作った時だけ呼ぶ)。
func (f *FS) fresh(r string) {
	delete(f.st.births, r)
	delete(f.st.owners, r)
	f.st.ids[r] = outside.FileID{Dev: mockDev, Ino: mockIno.Add(1)}
}

// SetID は file p の識別を id にする (test が hard link を宣言する。中身は共有しない。symlink は辿る)。file でなければ 誤り。
func (f *FS) SetID(p string, id outside.FileID) error {
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	if _, ok := f.st.files[r]; !ok {
		return pathErr("setid", c, errors.New("file でない"))
	}
	f.st.ids[r] = id
	return nil
}

// WithClock は 書いた file の ModTime を clock の今にする (無ければ 零の時刻)。同じ木の View も 同じ clock を使う。f を返す。
func (f *FS) WithClock(c outside.Clock) *FS {
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	f.st.clock = c
	return f
}

// SetModTime は file p の ModTime を t にする (test が 古い file を宣言する。symlink は辿る)。file でなければ 誤り。
func (f *FS) SetModTime(p string, t time.Time) error {
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	if _, ok := f.st.files[r]; !ok {
		return pathErr("chtimes", c, errors.New("file でない"))
	}
	f.st.mtimes[r] = t
	return nil
}

// SetBirthTime は file か dir の p の BirthTime を t にする (test が 古い dir を宣言する。symlink は辿る。零の時刻で 測れない に戻す)。
// 置いた値は 書き込み・SetModTime・WithClock の clock で動かず、Rename に付いて動き、消して作り直すと 零に戻る。無い path は fs.ErrNotExist。
func (f *FS) SetBirthTime(p string, t time.Time) error {
	return f.declare("setbirthtime", p, false, func(r string) { f.st.births[r] = t })
}

// SetLinkBirthTime は symlink p 自身の BirthTime (Lstat が返す) を t にする。値の動き方は SetBirthTime と同じ。
// 無い path は fs.ErrNotExist、symlink でなければ 誤り。
func (f *FS) SetLinkBirthTime(p string, t time.Time) error {
	return f.declare("setbirthtime", p, true, func(r string) { f.st.births[r] = t })
}

// SetOwner は file か dir の p の Owner を o にする (symlink は辿る。Known も 渡した儘 = root の持ち物は FileOwner{Known: true})。
// 置いた値は 書き込みで動かず、Rename に付いて動き、消して作り直すと Known = false に戻る。無い path は fs.ErrNotExist。
func (f *FS) SetOwner(p string, o outside.FileOwner) error {
	return f.declare("setowner", p, false, func(r string) { f.st.owners[r] = o })
}

// SetLinkOwner は symlink p 自身の Owner (Lstat が返す) を o にする。値の動き方は SetOwner と同じ。
// 無い path は fs.ErrNotExist、symlink でなければ 誤り。
func (f *FS) SetLinkOwner(p string, o outside.FileOwner) error {
	return f.declare("setowner", p, true, func(r string) { f.st.owners[r] = o })
}

// declare は p を解き 在る事を確かめて put を呼ぶ。link が true なら symlink 自身、false なら 辿った先の file か dir。
func (f *FS) declare(op, p string, link bool, put func(r string)) error {
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, !link)
	if err != nil {
		return err
	}
	_, isFile := f.st.files[r]
	_, isLink := f.st.links[r]
	switch {
	case !isFile && !isLink && !f.st.dirs[r]:
		return pathErr(op, c, fs.ErrNotExist)
	case link && !isLink:
		return pathErr(op, c, errors.New("symlink ではない"))
	}
	put(r)
	return nil
}

// moveDeclared は rf とその下の作成時刻と持ち主を rt へ移す。rt に前に在った物の値は 残さない。
func (f *FS) moveDeclared(rf, rt string) {
	moveKeys(f.st.births, rf, rt)
	moveKeys(f.st.owners, rf, rt)
}

func moveKeys[V any](m map[string]V, rf, rt string) {
	moved := map[string]V{}
	for name, v := range m {
		switch {
		case rule.Within(name, rf):
			moved[rt+strings.TrimPrefix(name, rf)] = v
			delete(m, name)
		case rule.Within(name, rt):
			delete(m, name)
		}
	}
	for name, v := range moved {
		m[name] = v
	}
}

// touch は file r の ModTime を 今にする (clock が無ければ 零の時刻)。
func (f *FS) touch(r string) {
	if f.st.clock == nil {
		f.st.mtimes[r] = time.Time{}
		return
	}
	f.st.mtimes[r] = f.st.clock.Now()
}

// NewFS は tree から FS を作る。作る file は 0644・dir は 0755 (tree で宣言した物も同じ)。
func NewFS(tree Tree) (*FS, error) {
	return newFS(tree, 0o644, 0o755)
}

// NewPrivateFS は tree から 秘密を置く FS を作る。作る file は 0600・dir は 0700 (tree で宣言した物も同じ)。
func NewPrivateFS(tree Tree) (*FS, error) {
	return newFS(tree, 0o600, 0o700)
}

// NewReadOnlyFS は tree から 読み取り専用の file を置く FS を作る。作る file は 0444・dir は 0755 (tree で宣言した物も同じ)。
// 持ち主の書く bit が無い 既に在る file への WriteFile・AppendFile・OverwriteAt は fs.ErrPermission (real と同じ)。
func NewReadOnlyFS(tree Tree) (*FS, error) {
	return newFS(tree, 0o444, 0o755)
}

// NewExecFS は tree から 実行 file を置く FS を作る。作る file は 0755・dir は 0755 (tree で宣言した物も同じ)。
func NewExecFS(tree Tree) (*FS, error) {
	return newFS(tree, 0o755, 0o755)
}

// ExecView は 同じ木を file 0755・dir 0755 で作る FS を返す (real で 同じ根に NewExecFS を作るのと同じ)。記録は別。
func (f *FS) ExecView() *FS { return &FS{st: f.st, filePerm: 0o755, dirPerm: 0o755} }

// ReadOnlyView は 同じ木を file 0444・dir 0755 で作る FS を返す (real で 同じ根に NewReadOnlyFS を作るのと同じ)。記録は別。
func (f *FS) ReadOnlyView() *FS { return &FS{st: f.st, filePerm: 0o444, dirPerm: 0o755} }

// PrivateView は 同じ木を file 0600・dir 0700 で作る FS を返す (real で 同じ根に NewPrivateFS を作るのと同じ)。記録は別。
func (f *FS) PrivateView() *FS { return &FS{st: f.st, filePerm: 0o600, dirPerm: 0o700} }

// DefaultView は 同じ木を file 0644・dir 0755 で作る FS を返す (real で 同じ根に NewFS を作るのと同じ)。記録は別。
func (f *FS) DefaultView() *FS { return &FS{st: f.st, filePerm: 0o644, dirPerm: 0o755} }

func newFS(tree Tree, filePerm, dirPerm fs.FileMode) (*FS, error) {
	st := &fsState{
		files:  map[string][]byte{},
		dirs:   map[string]bool{".": true},
		links:  map[string]string{},
		perms:  map[string]fs.FileMode{".": dirPerm},
		mtimes: map[string]time.Time{},
		births: map[string]time.Time{},
		owners: map[string]outside.FileOwner{},
		ids:    map[string]outside.FileID{},

		locks:    map[outside.FileID]bool{},
		lockErrs: map[string]error{},
	}
	f := &FS{st: st, filePerm: filePerm, dirPerm: dirPerm}
	f.fresh(".")
	keys := make([]string, 0, len(tree))
	for k := range tree {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c, err := rule.CleanRel(k)
		if err != nil {
			return nil, fmt.Errorf("outsidemock: 木の宣言が誤り: %w", err)
		}
		if strings.HasSuffix(k, "/") {
			if tree[k] != "" {
				return nil, fmt.Errorf("outsidemock: 木の宣言が誤り: dir %s に中身", k)
			}
			if err := f.mkdirAll(c); err != nil {
				return nil, fmt.Errorf("outsidemock: 木の宣言が誤り: %w", err)
			}
			continue
		}
		if err := f.put(c, []byte(tree[k])); err != nil {
			return nil, fmt.Errorf("outsidemock: 木の宣言が誤り: %w", err)
		}
	}
	return f, nil
}

// mkdirAll は p と その親を dir にする。途中が file なら 誤り。
func (f *FS) mkdirAll(p string) error {
	for d := p; d != "."; d = path.Dir(d) {
		if _, isFile := f.st.files[d]; isFile {
			return pathErr("mkdir", d, errors.New("file が在る"))
		}
		if _, isLink := f.st.links[d]; isLink {
			return pathErr("mkdir", d, errors.New("symlink が在る"))
		}
		if !f.st.dirs[d] {
			f.st.dirs[d] = true
			f.st.perms[d] = f.dirPerm
			f.fresh(d)
		}
	}
	return nil
}

// put は p に file を置く。親の dir は 無ければ作る。
func (f *FS) put(p string, data []byte) error {
	if f.st.dirs[p] {
		return pathErr("write", p, errors.New("dir が在る"))
	}
	if err := f.mkdirAll(path.Dir(p)); err != nil {
		return err
	}
	f.st.files[p] = append([]byte(nil), data...)
	f.st.perms[p] = f.filePerm
	f.fresh(p)
	f.touch(p)
	return nil
}

func pathErr(op, p string, err error) error {
	return &fs.PathError{Op: op, Path: p, Err: err}
}

// maxLinkHops は 1 つの path を解く間に辿る symlink の上限 (超えたら 循環とみなし 誤り)。
const maxLinkHops = 40

// resolve は 整えた相対 path c の symlink を 根の中で解いた path (symlink を含まない) を返す。
// followLast が false なら 最後の名前は辿らない。無い名前は そのまま残す。
func (f *FS) resolve(c string, followLast bool) (string, error) {
	if c == "." {
		return ".", nil
	}
	parts := strings.Split(c, "/")
	cur := "."
	hops := 0
	for i := 0; i < len(parts); i++ {
		next := path.Join(cur, parts[i])
		target, isLink := f.st.links[next]
		if !isLink || (i == len(parts)-1 && !followLast) {
			cur = next
			continue
		}
		hops++
		if hops > maxLinkHops {
			return "", pathErr("resolve", c, errors.New("symlink の辿りが上限を超えた (循環)"))
		}
		if strings.HasPrefix(target, "/") {
			return "", fmt.Errorf("%w: symlink %s が 根の外 %s を指す", rule.ErrOutsideRoot, next, target)
		}
		resolved, err := rule.CleanRel(path.Join(cur, target))
		if err != nil {
			return "", fmt.Errorf("%w: symlink %s が 根の外 %s を指す", rule.ErrOutsideRoot, next, target)
		}
		// 解いた先から 残りの名前を 根から辿り直す (target の中の symlink も解く)。
		parts = append(strings.Split(resolved, "/"), parts[i+1:]...)
		cur = "."
		i = -1
	}
	return cur, nil
}

// lpath は 整えた c の 途中の symlink を解き 最後の名前は辿らない (link 自身を扱う操作の path)。
func (f *FS) lpath(c string) (string, error) {
	return f.resolve(c, false)
}

// write は c (辿る) に data を書く。appendMode なら 末尾に足す。親の dir は 無ければ作る (link の先の親は 在る事)。
func (f *FS) write(op, c string, data []byte, appendMode bool) error {
	parent, err := f.resolve(path.Dir(c), true)
	if err != nil {
		return err
	}
	if err := f.mkdirAll(parent); err != nil {
		return err
	}
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	if r == "." || f.st.dirs[r] {
		return pathErr(op, c, errors.New("dir が在る"))
	}
	if !f.st.dirs[path.Dir(r)] {
		return pathErr(op, c, fs.ErrNotExist)
	}
	old, existed := f.st.files[r]
	if existed && f.st.perms[r]&0o200 == 0 {
		// 持ち主の書く bit が無い file は 書けない (real は OS が EACCES で止める)。
		return pathErr(op, c, fs.ErrPermission)
	}
	var out []byte
	if appendMode {
		out = append(out, old...)
	}
	f.st.files[r] = append(out, data...)
	if !existed {
		f.st.perms[r] = f.filePerm
		f.fresh(r)
	}
	f.touch(r)
	return nil
}

func (f *FS) ReadFile(p string) ([]byte, error) {
	f.record("ReadFile", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return nil, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return nil, err
	}
	if data, ok := f.st.files[r]; ok {
		return append([]byte(nil), data...), nil
	}
	if f.st.dirs[r] {
		return nil, pathErr("read", c, errors.New("dir は読めない"))
	}
	return nil, pathErr("read", c, fs.ErrNotExist)
}

func (f *FS) WriteFile(p string, data []byte) error {
	f.record("WriteFile", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	return f.write("write", c, data, false)
}

func (f *FS) ReadDir(p string) ([]outside.DirEntry, error) {
	f.record("ReadDir", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return nil, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return nil, err
	}
	if _, ok := f.st.files[r]; ok {
		return nil, pathErr("readdir", c, errors.New("dir ではない"))
	}
	if !f.st.dirs[r] {
		return nil, pathErr("readdir", c, fs.ErrNotExist)
	}
	out := []outside.DirEntry{}
	for name := range f.st.files {
		if path.Dir(name) == r {
			out = append(out, outside.DirEntry{Name: path.Base(name)})
		}
	}
	// symlink は 辿らずに 1 件 (IsDir = false。real の ReadDir と同じ)。
	for name := range f.st.links {
		if path.Dir(name) == r {
			out = append(out, outside.DirEntry{Name: path.Base(name)})
		}
	}
	for name := range f.st.dirs {
		if name != "." && path.Dir(name) == r {
			out = append(out, outside.DirEntry{Name: path.Base(name), IsDir: true})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *FS) Stat(p string) (outside.FileInfo, error) {
	f.record("Stat", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return outside.FileInfo{}, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return outside.FileInfo{}, err
	}
	if data, ok := f.st.files[r]; ok {
		return outside.FileInfo{Name: path.Base(c), Size: int64(len(data)), Mode: f.st.perms[r], ModTime: f.st.mtimes[r], BirthTime: f.st.births[r], Owner: f.st.owners[r], ID: f.st.ids[r]}, nil
	}
	if f.st.dirs[r] {
		return outside.FileInfo{Name: path.Base(c), IsDir: true, Mode: f.st.perms[r], BirthTime: f.st.births[r], Owner: f.st.owners[r], ID: f.st.ids[r]}, nil
	}
	return outside.FileInfo{}, pathErr("stat", c, fs.ErrNotExist)
}

// hasChild は dir r の直下に 何か在るかを返す。
func (f *FS) hasChild(r string) bool {
	for name := range f.st.files {
		if path.Dir(name) == r {
			return true
		}
	}
	for name := range f.st.links {
		if path.Dir(name) == r {
			return true
		}
	}
	for name := range f.st.dirs {
		if name != "." && path.Dir(name) == r {
			return true
		}
	}
	return false
}

// Remove は file・symlink (辿らない)・空の dir を消す。
func (f *FS) Remove(p string) error {
	f.record("Remove", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	if c == "." {
		return pathErr("remove", c, errors.New("根は消せない"))
	}
	r, err := f.lpath(c)
	if err != nil {
		return err
	}
	if _, ok := f.st.links[r]; ok {
		delete(f.st.links, r)
		return nil
	}
	if _, ok := f.st.files[r]; ok {
		delete(f.st.files, r)
		delete(f.st.perms, r)
		return nil
	}
	if !f.st.dirs[r] {
		return pathErr("remove", c, fs.ErrNotExist)
	}
	if r == "." {
		return pathErr("remove", c, errors.New("根は消せない"))
	}
	if f.hasChild(r) {
		return pathErr("remove", c, errors.New("dir が空ではない"))
	}
	delete(f.st.dirs, r)
	delete(f.st.perms, r)
	return nil
}

// Open は 中身の写しを読む stream を返す。Open の後の書き換えは 読む中身に効かない。
func (f *FS) Open(p string) (io.ReadCloser, error) {
	f.record("Open", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return nil, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return nil, err
	}
	if data, ok := f.st.files[r]; ok {
		return io.NopCloser(bytes.NewReader(append([]byte(nil), data...))), nil
	}
	if f.st.dirs[r] {
		return nil, pathErr("open", c, errors.New("dir は読めない"))
	}
	return nil, pathErr("open", c, fs.ErrNotExist)
}

func (f *FS) AppendFile(p string, data []byte) error {
	f.record("AppendFile", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	return f.write("append", c, data, true)
}

// CreateExclusive は path に何も無い時だけ file を置く。在る物 (file・dir・symlink) には触らず false を返す (real と同じ)。
func (f *FS) CreateExclusive(p string, data []byte) (bool, error) {
	f.record("CreateExclusive", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return false, err
	}
	if c == "." {
		return false, nil
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	parent, err := f.resolve(path.Dir(c), true)
	if err != nil {
		return false, err
	}
	if err := f.mkdirAll(parent); err != nil {
		return false, err
	}
	r := path.Join(parent, path.Base(c))
	_, isFile := f.st.files[r]
	_, isLink := f.st.links[r]
	if isFile || isLink || f.st.dirs[r] {
		return false, nil
	}
	if err := f.put(r, data); err != nil {
		return false, err
	}
	return true, nil
}

// OverwriteAt は 既に在る file の中身を その場で上書きする。長さ・識別・権限は変えない。誤りの組は real と同じ。記録の Args は path と off。
func (f *FS) OverwriteAt(p string, off int64, data []byte) error {
	f.record("OverwriteAt", p, strconv.FormatInt(off, 10))
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	if f.st.dirs[r] {
		return pathErr("overwrite", c, errors.New("普通の file でない"))
	}
	old, ok := f.st.files[r]
	if !ok {
		return pathErr("overwrite", c, fs.ErrNotExist)
	}
	if f.st.perms[r]&0o200 == 0 {
		return pathErr("overwrite", c, fs.ErrPermission)
	}
	if err := rule.CheckOverwrite(int64(len(old)), off, len(data)); err != nil {
		return pathErr("overwrite", c, err)
	}
	if len(data) == 0 {
		return nil
	}
	out := append([]byte(nil), old...)
	copy(out[off:], data)
	f.st.files[r] = out
	f.touch(r)
	return nil
}

// SetLockErr は path p の TryLock を err を包む誤り (測れない) にする。err が nil なら 元に戻す。
// file が無くてもよい (symlink は 今の先へ辿る)。同じ木の View にも効く。
func (f *FS) SetLockErr(p string, err error) error {
	c, cerr := rule.CleanRel(p)
	if cerr != nil {
		return cerr
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, rerr := f.resolve(c, true)
	if rerr != nil {
		return rerr
	}
	if err == nil {
		delete(f.st.lockErrs, r)
		return nil
	}
	f.st.lockErrs[r] = err
	return nil
}

// TryLock は 実体 (識別) ごとの排他の印を 木に付ける。他の保持者は 同じ木の View か 同じ FS の TryLock で作り その unlock で外す。
// 誤りの組は real と同じ。効いた unlock は Unlock と記録する。
func (f *FS) TryLock(p string) (func(), bool, error) {
	f.record("TryLock", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return nil, false, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return nil, false, err
	}
	if err := f.st.lockErrs[r]; err != nil {
		return nil, false, pathErr("lock", c, err)
	}
	if f.st.dirs[r] {
		return nil, false, pathErr("lock", c, errors.New("普通の file でない"))
	}
	if _, ok := f.st.files[r]; !ok {
		if err := f.write("lock", c, nil, false); err != nil {
			return nil, false, err
		}
	}
	id := f.st.ids[r]
	if f.st.locks[id] {
		return nil, false, nil
	}
	f.st.locks[id] = true
	var once sync.Once
	return func() {
		once.Do(func() {
			f.record("Unlock", p)
			f.st.mu.Lock()
			defer f.st.mu.Unlock()
			delete(f.st.locks, id)
		})
	}, true, nil
}

func (f *FS) MkdirAll(p string) error {
	f.record("MkdirAll", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	return f.mkdirAll(r)
}

// Lstat は 最後の名前の symlink を辿らずに見る。symlink は IsSymlink で名乗る。
func (f *FS) Lstat(p string) (outside.FileInfo, error) {
	f.record("Lstat", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return outside.FileInfo{}, err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.lpath(c)
	if err != nil {
		return outside.FileInfo{}, err
	}
	if _, ok := f.st.links[r]; ok {
		return outside.FileInfo{Name: path.Base(c), IsSymlink: true, BirthTime: f.st.births[r], Owner: f.st.owners[r], ID: f.st.ids[r]}, nil
	}
	if data, ok := f.st.files[r]; ok {
		return outside.FileInfo{Name: path.Base(c), Size: int64(len(data)), Mode: f.st.perms[r], ModTime: f.st.mtimes[r], BirthTime: f.st.births[r], Owner: f.st.owners[r], ID: f.st.ids[r]}, nil
	}
	if f.st.dirs[r] {
		return outside.FileInfo{Name: path.Base(c), IsDir: true, Mode: f.st.perms[r], BirthTime: f.st.births[r], Owner: f.st.owners[r], ID: f.st.ids[r]}, nil
	}
	return outside.FileInfo{}, pathErr("lstat", c, fs.ErrNotExist)
}

func linkErr(from, to string, err error) error {
	return &fs.PathError{Op: "rename", Path: from + " -> " + to, Err: err}
}

// Rename は file・symlink (辿らない)・dir (中身ごと) を移す。to に file か symlink が在れば 置き換え、dir が在れば 誤り。
func (f *FS) Rename(from, to string) error {
	f.record("Rename", from, to)
	cf, err := rule.CleanRel(from)
	if err != nil {
		return err
	}
	ct, err := rule.CleanRel(to)
	if err != nil {
		return err
	}
	if cf == "." || ct == "." {
		return linkErr(cf, ct, errors.New("根は移せない"))
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	rf, err := f.lpath(cf)
	if err != nil {
		return err
	}
	rt, err := f.lpath(ct)
	if err != nil {
		return err
	}
	data, isFile := f.st.files[rf]
	target, isLink := f.st.links[rf]
	if !isFile && !isLink && !f.st.dirs[rf] {
		return linkErr(cf, ct, fs.ErrNotExist)
	}
	if rf == rt {
		return nil
	}
	isDir := !isFile && !isLink
	if isDir && rule.Within(rt, rf) {
		return linkErr(cf, ct, errors.New("dir を 自分の下へは移せない"))
	}
	parent := path.Dir(rt)
	if _, ok := f.st.files[parent]; ok {
		return linkErr(cf, ct, errors.New("移し先の親が dir ではない"))
	}
	if !f.st.dirs[parent] {
		return linkErr(cf, ct, fs.ErrNotExist)
	}
	if f.st.dirs[rt] {
		return linkErr(cf, ct, errors.New("移し先に dir が在る"))
	}
	_, dstFile := f.st.files[rt]
	_, dstLink := f.st.links[rt]
	switch {
	case isFile:
		f.moveDeclared(rf, rt)
		delete(f.st.files, rf)
		delete(f.st.links, rt)
		f.st.files[rt] = data
		f.st.perms[rt] = f.st.perms[rf]
		delete(f.st.perms, rf)
		f.st.mtimes[rt] = f.st.mtimes[rf]
		delete(f.st.mtimes, rf)
		f.st.ids[rt] = f.st.ids[rf]
		delete(f.st.ids, rf)
		return nil
	case isLink:
		f.moveDeclared(rf, rt)
		delete(f.st.links, rf)
		delete(f.st.files, rt)
		delete(f.st.perms, rt)
		f.st.links[rt] = target
		f.st.ids[rt] = f.st.ids[rf]
		delete(f.st.ids, rf)
		return nil
	}
	if dstFile || dstLink {
		return linkErr(cf, ct, errors.New("dir を file の上へは移せない"))
	}
	f.moveDeclared(rf, rt)
	moved := func(name string) string { return rt + strings.TrimPrefix(name, rf) }
	files := map[string][]byte{}
	for name, d := range f.st.files {
		if rule.Within(name, rf) {
			files[moved(name)] = d
			delete(f.st.files, name)
		}
	}
	links := map[string]string{}
	for name, tg := range f.st.links {
		if rule.Within(name, rf) {
			links[moved(name)] = tg
			delete(f.st.links, name)
		}
	}
	dirs := map[string]bool{}
	for name := range f.st.dirs {
		if rule.Within(name, rf) {
			dirs[moved(name)] = true
			delete(f.st.dirs, name)
		}
	}
	mtimes := map[string]time.Time{}
	for name, m := range f.st.mtimes {
		if rule.Within(name, rf) {
			mtimes[moved(name)] = m
			delete(f.st.mtimes, name)
		}
	}
	for name, m := range mtimes {
		f.st.mtimes[name] = m
	}
	ids := map[string]outside.FileID{}
	for name, id := range f.st.ids {
		if rule.Within(name, rf) {
			ids[moved(name)] = id
			delete(f.st.ids, name)
		}
	}
	for name, id := range ids {
		f.st.ids[name] = id
	}
	perms := map[string]fs.FileMode{}
	for name, m := range f.st.perms {
		if rule.Within(name, rf) {
			perms[moved(name)] = m
			delete(f.st.perms, name)
		}
	}
	for name, d := range files {
		f.st.files[name] = d
	}
	for name, tg := range links {
		f.st.links[name] = tg
	}
	for name := range dirs {
		f.st.dirs[name] = true
	}
	for name, m := range perms {
		f.st.perms[name] = m
	}
	return nil
}

// RemoveAll は path を 中身ごと消す (最後の名前の symlink は 辿らず link 自身を消す)。無い path は 誤りでない。根は 誤り。
func (f *FS) RemoveAll(p string) error {
	f.record("RemoveAll", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	if c == "." {
		return pathErr("removeall", c, errors.New("根は消せない"))
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.lpath(c)
	if err != nil {
		return err
	}
	if r == "." {
		return pathErr("removeall", c, errors.New("根は消せない"))
	}
	for name := range f.st.files {
		if rule.Within(name, r) {
			delete(f.st.files, name)
		}
	}
	for name := range f.st.links {
		if rule.Within(name, r) {
			delete(f.st.links, name)
		}
	}
	for name := range f.st.dirs {
		if rule.Within(name, r) {
			delete(f.st.dirs, name)
		}
	}
	for name := range f.st.perms {
		if rule.Within(name, r) {
			delete(f.st.perms, name)
		}
	}
	return nil
}

// Symlink は link に target (文字列のまま) を指す symlink を置く。link に symlink が在れば 貼り替える。
// link が file か dir なら 誤り。link の親の dir が無ければ 誤り (fs.ErrNotExist)。
func (f *FS) Symlink(target, link string) error {
	f.record("Symlink", target, link)
	c, err := rule.CleanRel(link)
	if err != nil {
		return err
	}
	if c == "." {
		return pathErr("symlink", c, errors.New("根は link にできない"))
	}
	if target == "" {
		return pathErr("symlink", c, errors.New("target が空"))
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.lpath(c)
	if err != nil {
		return err
	}
	if _, ok := f.st.files[r]; ok {
		return pathErr("symlink", c, errors.New("link に file が在る"))
	}
	if f.st.dirs[r] {
		return pathErr("symlink", c, errors.New("link に dir が在る"))
	}
	parent := path.Dir(r)
	if _, ok := f.st.files[parent]; ok {
		return pathErr("symlink", c, errors.New("link の親が dir ではない"))
	}
	if !f.st.dirs[parent] {
		return pathErr("symlink", c, fs.ErrNotExist)
	}
	f.st.links[r] = target
	f.fresh(r)
	return nil
}

// Readlink は Symlink に渡した target を返す。symlink でなければ 誤り。
func (f *FS) Readlink(p string) (string, error) {
	f.record("Readlink", p)
	c, err := rule.CleanRel(p)
	if err != nil {
		return "", err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	r, err := f.lpath(c)
	if err != nil {
		return "", err
	}
	if target, ok := f.st.links[r]; ok {
		return target, nil
	}
	if _, ok := f.st.files[r]; ok || f.st.dirs[r] {
		return "", pathErr("readlink", c, errors.New("symlink ではない"))
	}
	return "", pathErr("readlink", c, fs.ErrNotExist)
}
