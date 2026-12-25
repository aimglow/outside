package outsidemock

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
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
// 辿る操作 (ReadFile・WriteFile・WriteFileSync・AppendFile・AppendFileSync・OverwriteAt・TryLock・TryRLock・ReadDir・Stat・Open・MkdirAll) は 根の中に解ける target だけを辿る
// (相対の target は link の dir からの相対。絶対 path と 根の外へ出る target は ErrOutsideRoot。循環は 上限で誤り)。
// Lstat・Remove・RemoveAll・Rename・Link・Readlink は 最後の名前の symlink を辿らず link 自身を扱う (途中の dir の symlink は辿る)。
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
	mu sync.Mutex
	// nodes は 整えた path → 実体。hard link の path は 同じ実体を指す (dir は 1 つの path だけが指す)。
	nodes map[string]*node
	clock outside.Clock
	// locks は 握られている実体 → 排他の印 (TryLock) なら lockedEx、共有の印 (TryRLock) なら その数。lockErrs は SetLockErr で決めた 解いた path → 誤り。
	locks    map[outside.FileID]int
	lockErrs map[string]error
	// syncErrs は SetSyncErr で決めた 解いた path → 誤り。
	syncErrs map[string]error
}

type nodeKind int

const (
	kindFile nodeKind = iota
	kindDir
	kindLink
)

// node は 1 つの実体 (file・dir・symlink)。Rename は path だけを付け替え 実体は変えない。
type node struct {
	kind nodeKind
	// data は file の中身。target は symlink の指す先 (文字列のまま)。
	data   []byte
	target string
	// perm は file と dir の権限 (symlink は 0)。
	perm fs.FileMode
	// mtime は file なら ModTime、dir なら EntriesTime (symlink は 零の時刻)。clock が在れば 書いた時・直下の出入りの時に その今、無ければ 零の時刻。
	mtime time.Time
	// birth は SetBirthTime・SetLinkBirthTime で、owner は SetOwner・SetLinkOwner で置いた値 (置いていなければ 零の時刻 と Known = false)。
	birth time.Time
	owner outside.FileOwner
	id    outside.FileID
}

// info は name という名前で見た n の FileInfo。
func (n *node) info(name string) outside.FileInfo {
	i := outside.FileInfo{
		Name: name, Size: int64(len(n.data)), IsDir: n.kind == kindDir, IsSymlink: n.kind == kindLink,
		Mode: n.perm, BirthTime: n.birth, Owner: n.owner, ID: n.id,
	}
	if i.IsDir {
		i.EntriesTime = n.mtime
	} else {
		i.ModTime = n.mtime
	}
	return i
}

// is は path r に kind の実体が在るかを返す。
func (st *fsState) is(r string, kind nodeKind) bool {
	n := st.nodes[r]
	return n != nil && n.kind == kind
}

// mockDev は mock の識別の device。inode は 全ての mock の FS で 通しで配る
// (別の木の file が 同じ識別にならない = real の 別の根と同じ)。値そのものは 作った順で変わる (等しいかだけを見る)。
const mockDev = 1

var mockIno atomic.Uint64

// newNode は 新しい識別を持つ実体を作る。
func newNode(kind nodeKind, perm fs.FileMode) *node {
	return &node{kind: kind, perm: perm, id: outside.FileID{Dev: mockDev, Ino: mockIno.Add(1)}}
}

// SetID は file p の識別を id にする (識別だけを替える。中身は共有しない = 中身も共有する hard link は Link で作る。symlink は辿る)。file でなければ 誤り。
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
	if !f.st.is(r, kindFile) {
		return pathErr("setid", c, errors.New("file でない"))
	}
	f.st.nodes[r].id = id
	return nil
}

// WithClock は 書いた file の ModTime と 直下に出入りの在った dir の EntriesTime を clock の今にする (無ければ 零の時刻)。同じ木の View も 同じ clock を使う。f を返す。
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
	if !f.st.is(r, kindFile) {
		return pathErr("chtimes", c, errors.New("file でない"))
	}
	f.st.nodes[r].mtime = t
	return nil
}

// SetEntriesTime は dir p の EntriesTime を t にする (test が 前から動いていない dir を宣言する。symlink は辿る。零の時刻で 測れない に戻す)。dir でなければ 誤り。
// 置いた値は 直下の出入りで clock の今へ動き (clock が無ければ 零の時刻)、dir 自身の Rename では動かない。NewFS の木の dir は 置くか 出入りが在るまで 零の時刻。
func (f *FS) SetEntriesTime(p string, t time.Time) error {
	var notDir error
	err := f.declare("setentriestime", p, false, func(n *node) {
		if n.kind != kindDir {
			notDir = pathErr("setentriestime", p, errors.New("dir ではない"))
			return
		}
		n.mtime = t
	})
	if err != nil {
		return err
	}
	return notDir
}

// SetBirthTime は file か dir の p の BirthTime を t にする (test が 古い dir を宣言する。symlink は辿る。零の時刻で 測れない に戻す)。
// 置いた値は 書き込み・SetModTime・WithClock の clock で動かず、Rename に付いて動き、消して作り直すと 零に戻る。無い path は fs.ErrNotExist。
func (f *FS) SetBirthTime(p string, t time.Time) error {
	return f.declare("setbirthtime", p, false, func(n *node) { n.birth = t })
}

// SetLinkBirthTime は symlink p 自身の BirthTime (Lstat が返す) を t にする。値の動き方は SetBirthTime と同じ。
// 無い path は fs.ErrNotExist、symlink でなければ 誤り。
func (f *FS) SetLinkBirthTime(p string, t time.Time) error {
	return f.declare("setbirthtime", p, true, func(n *node) { n.birth = t })
}

// SetOwner は file か dir の p の Owner を o にする (symlink は辿る。Known も 渡した儘 = root の持ち物は FileOwner{Known: true})。
// 置いた値は 書き込みで動かず、Rename に付いて動き、消して作り直すと Known = false に戻る。無い path は fs.ErrNotExist。
func (f *FS) SetOwner(p string, o outside.FileOwner) error {
	return f.declare("setowner", p, false, func(n *node) { n.owner = o })
}

// SetLinkOwner は symlink p 自身の Owner (Lstat が返す) を o にする。値の動き方は SetOwner と同じ。
// 無い path は fs.ErrNotExist、symlink でなければ 誤り。
func (f *FS) SetLinkOwner(p string, o outside.FileOwner) error {
	return f.declare("setowner", p, true, func(n *node) { n.owner = o })
}

// declare は p を解き 在る事を確かめて put を呼ぶ。link が true なら symlink 自身、false なら 辿った先の file か dir。
func (f *FS) declare(op, p string, link bool, put func(n *node)) error {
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
	n := f.st.nodes[r]
	switch {
	case n == nil:
		return pathErr(op, c, fs.ErrNotExist)
	case link && n.kind != kindLink:
		return pathErr(op, c, errors.New("symlink ではない"))
	}
	put(n)
	return nil
}

// touch は file n の ModTime・dir n の EntriesTime を 今にする (clock が無ければ 零の時刻)。
func (f *FS) touch(n *node) {
	n.mtime = time.Time{}
	if f.st.clock != nil {
		n.mtime = f.st.clock.Now()
	}
}

// attach は path r に n を置き 親の dir の EntriesTime を動かす。親は 在る事。
func (f *FS) attach(r string, n *node) {
	f.st.nodes[r] = n
	f.touch(f.st.nodes[path.Dir(r)])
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
		nodes:    map[string]*node{".": newNode(kindDir, dirPerm)},
		locks:    map[outside.FileID]int{},
		lockErrs: map[string]error{},
		syncErrs: map[string]error{},
	}
	f := &FS{st: st, filePerm: filePerm, dirPerm: dirPerm}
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

// mkdirAll は p と その親を dir にする。途中が file か symlink なら 何も作らずに 誤り。
func (f *FS) mkdirAll(p string) error {
	var missing []string
	for d := p; d != "."; d = path.Dir(d) {
		switch n := f.st.nodes[d]; {
		case n == nil:
			missing = append(missing, d)
		case n.kind == kindFile:
			return pathErr("mkdir", d, errors.New("file が在る"))
		case n.kind == kindLink:
			return pathErr("mkdir", d, errors.New("symlink が在る"))
		}
	}
	for _, d := range slices.Backward(missing) {
		n := newNode(kindDir, f.dirPerm)
		f.touch(n)
		f.attach(d, n)
	}
	return nil
}

// put は p に file を置く。親の dir は 無ければ作る。
func (f *FS) put(p string, data []byte) error {
	if f.st.is(p, kindDir) {
		return pathErr("write", p, errors.New("dir が在る"))
	}
	if err := f.mkdirAll(path.Dir(p)); err != nil {
		return err
	}
	n := newNode(kindFile, f.filePerm)
	n.data = append([]byte(nil), data...)
	f.touch(n)
	f.attach(p, n)
	return nil
}

func pathErr(op, p string, err error) error {
	return &fs.PathError{Op: op, Path: p, Err: err}
}

// resolve は 整えた相対 path c の symlink を 根の中で解いた path (symlink を含まない) を返す。
// followLast が false なら 最後の名前は辿らない。無い名前は そのまま残す。
func (f *FS) resolve(c string, followLast bool) (string, error) {
	r, _, err := rule.Resolve(c, followLast, func(p string) (string, bool, error) {
		if !f.st.is(p, kindLink) {
			return "", false, nil
		}
		return f.st.nodes[p].target, true, nil
	})
	return r, err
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
	if f.st.is(r, kindDir) {
		return pathErr(op, c, errors.New("dir が在る"))
	}
	if !f.st.is(path.Dir(r), kindDir) {
		return pathErr(op, c, fs.ErrNotExist)
	}
	n := f.st.nodes[r]
	if n != nil && n.perm&0o200 == 0 {
		// 持ち主の書く bit が無い file は 書けない (real は OS が EACCES で止める)。
		return pathErr(op, c, fs.ErrPermission)
	}
	if n == nil {
		n = newNode(kindFile, f.filePerm)
		f.attach(r, n)
	}
	var out []byte
	if appendMode {
		out = append(out, n.data...)
	}
	n.data = append(out, data...)
	f.touch(n)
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
	if f.st.is(r, kindFile) {
		return append([]byte(nil), f.st.nodes[r].data...), nil
	}
	if f.st.is(r, kindDir) {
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

// WriteFileSync は WriteFile と同じ (memory の木に 書き終わりの待ちは無い)。記録の名前で WriteFile と見分ける。fsync の失敗は SetSyncErr で起こす。
func (f *FS) WriteFileSync(p string, data []byte) error {
	f.record("WriteFileSync", p)
	return f.writeSync("writesync", p, data, false)
}

// AppendFileSync は AppendFile と同じ。記録の名前と fsync の失敗は WriteFileSync と同じ形。
func (f *FS) AppendFileSync(p string, data []byte) error {
	f.record("AppendFileSync", p)
	return f.writeSync("appendsync", p, data, true)
}

func (f *FS) writeSync(op, p string, data []byte, appendMode bool) error {
	c, err := rule.CleanRel(p)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	if err := f.write(op, c, data, appendMode); err != nil {
		return err
	}
	r, err := f.resolve(c, true)
	if err != nil {
		return err
	}
	return f.syncErr(op, c, r)
}

// syncErr は 解いた path r に SetSyncErr で決めた誤りを ErrNotSynced にして返す (無ければ nil)。書いた後に呼ぶ。
func (f *FS) syncErr(op, c, r string) error {
	err := f.st.syncErrs[r]
	if err == nil {
		return nil
	}
	return pathErr(op, c, fmt.Errorf("%w: %w", outside.ErrNotSynced, err))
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
	if f.st.is(r, kindFile) {
		return nil, pathErr("readdir", c, errors.New("dir ではない"))
	}
	if !f.st.is(r, kindDir) {
		return nil, pathErr("readdir", c, fs.ErrNotExist)
	}
	out := []outside.DirEntry{}
	// symlink は 辿らずに 1 件 (IsDir = false。real の ReadDir と同じ)。
	for name, n := range f.st.nodes {
		if name != "." && path.Dir(name) == r {
			out = append(out, outside.DirEntry{Name: path.Base(name), IsDir: n.kind == kindDir})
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
	if n := f.st.nodes[r]; n != nil {
		return n.info(path.Base(c)), nil
	}
	return outside.FileInfo{}, pathErr("stat", c, fs.ErrNotExist)
}

// hasChild は dir r の直下に 何か在るかを返す。
func (f *FS) hasChild(r string) bool {
	for name := range f.st.nodes {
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
	n := f.st.nodes[r]
	if n == nil {
		return pathErr("remove", c, fs.ErrNotExist)
	}
	if r == "." {
		return pathErr("remove", c, errors.New("根は消せない"))
	}
	if n.kind == kindDir && f.hasChild(r) {
		return pathErr("remove", c, errors.New("dir が空ではない"))
	}
	delete(f.st.nodes, r)
	f.touch(f.st.nodes[path.Dir(r)])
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
	if f.st.is(r, kindFile) {
		return io.NopCloser(bytes.NewReader(append([]byte(nil), f.st.nodes[r].data...))), nil
	}
	if f.st.is(r, kindDir) {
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
	if f.st.nodes[r] != nil {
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
	n := f.st.nodes[r]
	switch {
	case n == nil:
		return pathErr("overwrite", c, fs.ErrNotExist)
	case n.kind != kindFile:
		return pathErr("overwrite", c, errors.New("普通の file でない"))
	case n.perm&0o200 == 0:
		return pathErr("overwrite", c, fs.ErrPermission)
	}
	if err := rule.CheckOverwrite(int64(len(n.data)), off, len(data)); err != nil {
		return pathErr("overwrite", c, err)
	}
	if len(data) == 0 {
		return nil
	}
	copy(n.data[off:], data)
	f.touch(n)
	return f.syncErr("overwrite", c, r)
}

// SetSyncErr は path p を書く AppendFileSync・WriteFileSync・OverwriteAt と p を to にする RenameSync・Link の fsync を失敗させる。
// 中身の変更は全部済み 返す誤りは outside.ErrNotSynced と err の両方に errors.Is で当たる (real と同じ)。err が nil なら 元に戻す。
// file が無くてもよい (symlink は 今の先へ辿る)。同じ木の View にも効く。fsync しない WriteFile・AppendFile 等には効かない。
// to に symlink が在る RenameSync には効かない (RenameSync は link 自身を置き換え p は その先を指す)。
func (f *FS) SetSyncErr(p string, err error) error {
	return f.setErr(f.st.syncErrs, p, err)
}

// SetLockErr は path p の TryLock・TryRLock を err を包む誤り (測れない) にする。err が nil なら 元に戻す。
// file が無くてもよい (symlink は 今の先へ辿る)。同じ木の View にも効く。
func (f *FS) SetLockErr(p string, err error) error {
	return f.setErr(f.st.lockErrs, p, err)
}

func (f *FS) setErr(errs map[string]error, p string, err error) error {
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
		delete(errs, r)
		return nil
	}
	errs[r] = err
	return nil
}

// TryLock は 実体 (識別) ごとの排他の印を 木に付ける。他の保持者は 同じ木の View か 同じ FS の TryLock で作り その unlock で外す。
// 誤りの組は real と同じ。効いた unlock は Unlock と記録する。
func (f *FS) TryLock(p string) (func(), bool, error) {
	f.record("TryLock", p)
	return f.tryLock(p, false)
}

// TryRLock は 共有の印を TryLock と同じ所に付ける (印を取り合う)。無い file は作らない。記録と誤りの起こし方は TryLock と同じ。
func (f *FS) TryRLock(p string) (func(), bool, error) {
	f.record("TryRLock", p)
	return f.tryLock(p, true)
}

// lockedEx は 排他の印が付いた実体の locks の値。
const lockedEx = -1

func (f *FS) tryLock(p string, shared bool) (func(), bool, error) {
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
	if f.st.is(r, kindDir) {
		return nil, false, pathErr("lock", c, errors.New("普通の file でない"))
	}
	if f.st.nodes[r] == nil {
		if shared {
			return nil, false, pathErr("lock", c, fs.ErrNotExist)
		}
		if err := f.write("lock", c, nil, false); err != nil {
			return nil, false, err
		}
	}
	id := f.st.nodes[r].id
	held := f.st.locks[id]
	if held == lockedEx || (held > 0 && !shared) {
		return nil, false, nil
	}
	f.st.locks[id] = lockedEx
	if shared {
		f.st.locks[id] = held + 1
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			f.record("Unlock", p)
			f.st.mu.Lock()
			defer f.st.mu.Unlock()
			if f.st.locks[id] > 1 {
				f.st.locks[id]--
				return
			}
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
	if n := f.st.nodes[r]; n != nil {
		return n.info(path.Base(c)), nil
	}
	return outside.FileInfo{}, pathErr("lstat", c, fs.ErrNotExist)
}

func renameErr(from, to string, err error) error {
	return &fs.PathError{Op: "rename", Path: from + " -> " + to, Err: err}
}

// Rename は file・symlink (辿らない)・dir (中身ごと) を移す。to に file か symlink が在れば 置き換え、dir が在れば 誤り。
func (f *FS) Rename(from, to string) error {
	f.record("Rename", from, to)
	return f.rename(from, to, false)
}

// RenameSync は Rename と同じ (memory の木に 書き終わりの待ちは無い)。記録の名前で Rename と見分ける。fsync の失敗は SetSyncErr(to) で起こす。
func (f *FS) RenameSync(from, to string) error {
	f.record("RenameSync", from, to)
	return f.rename(from, to, true)
}

func (f *FS) rename(from, to string, sync bool) error {
	cf, err := rule.CleanRel(from)
	if err != nil {
		return err
	}
	ct, err := rule.CleanRel(to)
	if err != nil {
		return err
	}
	if cf == "." || ct == "." {
		return renameErr(cf, ct, errors.New("根は移せない"))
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
	synced := func() error {
		if !sync {
			return nil
		}
		return f.syncErr("rename", ct, rt)
	}
	src, dst := f.st.nodes[rf], f.st.nodes[rt]
	if src == nil {
		return renameErr(cf, ct, fs.ErrNotExist)
	}
	if src == dst {
		return synced() // 同じ path か 同じ実体の hard link。何もしない (両方とも残る。real は OS がこう振る舞う)。
	}
	isDir := src.kind == kindDir
	if isDir && rule.Within(rt, rf) {
		return renameErr(cf, ct, errors.New("dir を 自分の下へは移せない"))
	}
	parent := path.Dir(rt)
	if f.st.is(parent, kindFile) {
		return renameErr(cf, ct, errors.New("移し先の親が dir ではない"))
	}
	if !f.st.is(parent, kindDir) {
		return renameErr(cf, ct, fs.ErrNotExist)
	}
	if f.st.is(rt, kindDir) {
		return renameErr(cf, ct, errors.New("移し先に dir が在る"))
	}
	if isDir && dst != nil {
		return renameErr(cf, ct, errors.New("dir を file の上へは移せない"))
	}
	moved := map[string]*node{}
	for name, n := range f.st.nodes {
		if rule.Within(name, rf) {
			moved[rt+strings.TrimPrefix(name, rf)] = n
			delete(f.st.nodes, name)
		}
	}
	for name, n := range moved {
		f.st.nodes[name] = n
	}
	f.touch(f.st.nodes[path.Dir(rf)])
	f.touch(f.st.nodes[parent])
	return synced()
}

// Link は from の file と 同じ実体を指す hard link を to に置く (中身・権限・時刻・持ち主・識別を共有する)。誤りの組は real と同じ。
func (f *FS) Link(from, to string) error {
	f.record("Link", from, to)
	cf, err := rule.CleanRel(from)
	if err != nil {
		return err
	}
	ct, err := rule.CleanRel(to)
	if err != nil {
		return err
	}
	f.st.mu.Lock()
	defer f.st.mu.Unlock()
	rf, err := f.lpath(cf)
	if err != nil {
		return err
	}
	src := f.st.nodes[rf]
	if src == nil {
		return linkErr(cf, ct, fs.ErrNotExist)
	}
	if src.kind != kindFile {
		return linkErr(cf, ct, errors.New("from が 普通の file でない"))
	}
	rt, err := f.lpath(ct)
	if err != nil {
		return err
	}
	if f.st.nodes[rt] != nil {
		return linkErr(cf, ct, fs.ErrExist)
	}
	parent := path.Dir(rt)
	if f.st.is(parent, kindFile) {
		return linkErr(cf, ct, errors.New("to の親が dir ではない"))
	}
	if !f.st.is(parent, kindDir) {
		return linkErr(cf, ct, fs.ErrNotExist)
	}
	f.attach(rt, src)
	return f.syncErr("link", ct, rt)
}

func linkErr(from, to string, err error) error {
	return &fs.PathError{Op: "link", Path: from + " -> " + to, Err: err}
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
	if f.st.nodes[r] == nil {
		return nil
	}
	for name := range f.st.nodes {
		if rule.Within(name, r) {
			delete(f.st.nodes, name)
		}
	}
	f.touch(f.st.nodes[path.Dir(r)])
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
	if f.st.is(r, kindFile) {
		return pathErr("symlink", c, errors.New("link に file が在る"))
	}
	if f.st.is(r, kindDir) {
		return pathErr("symlink", c, errors.New("link に dir が在る"))
	}
	parent := path.Dir(r)
	if f.st.is(parent, kindFile) {
		return pathErr("symlink", c, errors.New("link の親が dir ではない"))
	}
	if !f.st.is(parent, kindDir) {
		return pathErr("symlink", c, fs.ErrNotExist)
	}
	n := newNode(kindLink, 0)
	n.target = target
	f.attach(r, n)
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
	n := f.st.nodes[r]
	switch {
	case n == nil:
		return "", pathErr("readlink", c, fs.ErrNotExist)
	case n.kind != kindLink:
		return "", pathErr("readlink", c, errors.New("symlink ではない"))
	}
	return n.target, nil
}
