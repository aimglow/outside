// Package outside は application とツールが 外を触る口 (port) を定める。
// 口の定義の正本は docs/developer/design.outside.yaml の ports の節。
package outside

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/aimglow/outside/go/internal/rule"
)

var (
	// ErrOutsideRoot は 宣言した根の外の path を指した時の誤り。
	ErrOutsideRoot = rule.ErrOutsideRoot
	// ErrStopRequested は 止める頼みの signal を受けて ctx が終わった事を表す。StopSignal.Watch の ctx の context.Cause が これに errors.Is で当たり 文に signal の名を含む。
	ErrStopRequested = rule.ErrStopRequested
	// ErrNotSynced は 頼んだ変更は全部済んだが disk に残る保証だけが無い事を表す (fsync の失敗。元の誤りも errors.Is で当たる)。
	// AppendFileSync・WriteFileSync・OverwriteAt・RenameSync・Link が返す。これに当たらない誤りは 変更が済んでいない (一部だけ書けている事はある)。
	// 元の誤りが fs.ErrNotExist 等の事もある ∴ 訳を分ける時は これを先に見る。
	// もう一度 fsync して nil でも 前の分が残るとは言えない (失敗した分を捨てて 次は成功と答える OS が在る)。
	ErrNotSynced = errors.New("outside: 書いたが disk に残る保証が無い")
	// ErrUndeclaredEnv は 宣言に無い環境変数を置こう・外そうとした時の誤り。
	ErrUndeclaredEnv = errors.New("outside: 宣言に無い環境変数")
	// ErrUndeclaredProgram は 宣言に無い program を起こそうとした時の誤り。
	ErrUndeclaredProgram = errors.New("outside: 宣言に無い program")
	// ErrNoWorkdirRoot は 作業場の置き場が 宣言されていないか 在らない時の誤り。
	ErrNoWorkdirRoot = errors.New("outside: 作業場の置き場が無い")
	// ErrUndetermined は 判定不能 (宣言が読めない・環境が宣言に合わない) を表す。ツールの合否とは別。
	ErrUndetermined = errors.New("outside: 判定不能")
)

// Clock は 今の時刻を返し 待つ。timer・ticker を掛ける。経過 (Since・Until) は Now() から引く。
type Clock interface {
	Now() time.Time
	// Sleep は d だけ待つ。0 以下は 待たない。
	Sleep(d time.Duration)
	// NewTimer は d 後に 1 回 C() へ時刻を送る Timer を返す。0 以下は すぐ送る。
	NewTimer(d time.Duration) Timer
	// NewTicker は d ごとに C() へ時刻を送る Ticker を返す。0 以下は panic (time.NewTicker と同じ)。
	NewTicker(d time.Duration) Ticker
	// After は d 後に 1 回 時刻が届く channel を返す (NewTimer(d).C() と同じ)。
	After(d time.Duration) <-chan time.Time
}

// Timer は 1 回だけ発火する timer。channel は 1 つ分の buffer を持ち 受け手が読まなければ 次の発火を落とす。
// Stop・Reset の後に 前の期限の値は届かない (time.Timer と同じ)。
type Timer interface {
	C() <-chan time.Time
	// Stop は 発火を止める。止めた時 true、済んでいたか 止まっていた時 false。
	Stop() bool
	// Reset は 期限を 今から d 後に掛け直す。掛け直す前に 動いていた時 true。
	Reset(d time.Duration) bool
}

// Ticker は 一定の間隔で発火する。受け手が遅れた分の発火は落ちる (time.Ticker と同じ)。
type Ticker interface {
	C() <-chan time.Time
	// Stop は 発火を止める。channel は閉じない。
	Stop()
}

// Env は 環境変数を名前で読む。この process の環境変数を名前で置く・外す。全部の一覧は持たない。
type Env interface {
	// Lookup は name の値を返す。無い名前は ok=false。
	Lookup(name string) (value string, ok bool)
	// LookupUntracked は Lookup と同じ値を返すが 読んだ事を go の test の入力に記録させない (Lookup の値が変われば test の cache は外れ LookupUntracked では外れない)。
	// 結果が その値に依らない読み (test の入口で HOME 等を 退避の先へ置き換えるために前の値を見る) だけに使う。依るのに使うと 古い合格が残る。
	LookupUntracked(name string) (value string, ok bool)
	// Names は 今 在る環境変数の名前を 名前の順で返す (値は返さない。値は Lookup で引く)。返した slice を書き換えても 環境は変わらない。
	// 名前を前もって知らない物を探す時 (前方一致で見つけて Cmd.Unset で外す・Lookup で値を引く) に使う。
	// RunTool の Env は 宣言に在る名前のうち 今 在る物だけを返す。
	Names() []string
	// Set は この process の環境変数 name を value にする。以後の Lookup と 以後に起こす子 process に効く (process 全体に効く)。
	// 名前が空・= か NUL を含む・値が NUL を含む時は 誤り (置かない)。
	Set(name, value string) error
	// Unset は この process の環境変数 name を外す。無い名前も 誤りでない。名前が空・= か NUL を含む時は 誤り。
	Unset(name string) error
}

// DirEntry は ReadDir の 1 件。
type DirEntry struct {
	Name  string
	IsDir bool
}

// FileInfo は Stat・Lstat の結果。dir と symlink の Size は 0。
type FileInfo struct {
	Name  string
	Size  int64
	IsDir bool
	// IsSymlink は Lstat が symlink を辿らずに見た時だけ true (Stat は 辿った先を返す)。
	IsSymlink bool
	// Mode は 権限の bit (fs.FileMode の Perm の範囲)。Lstat が見た symlink は 0。
	Mode fs.FileMode
	// ModTime は file の最終更新時刻 (書けば その時の時刻)。dir と Lstat が見た symlink は 零の時刻
	// (dir の時刻は 中の出入りで動く別の意味の値 = EntriesTime)。Stat は 辿った先の file の時刻。
	ModTime time.Time
	// EntriesTime は dir の直下の entry が 最後に出入りした時刻 (作る・消す・名を替える・移す。OS の dir の更新時刻を その細かさのまま)。
	// 中の file の中身の書き換えと 孫の出入りでは 動かない。Stat は 辿った先の dir、Lstat は dir 自身。file と Lstat が見た symlink は 零の時刻。
	// dir の零の時刻 (IsZero) は 測れない: dir の時刻を持たない file system (OS が 1970 年以前を返す)。動いていないとは 読まない。
	// file system の刻みに切り捨てた値 = 実際の出入りより前に出る (APFS は ns、HFS+ は 1 秒、FAT は 2 秒)。touch 等で 過去へ直されると 出入りの跡は残らない。
	EntriesTime time.Time
	// BirthTime は file・dir の作成時刻。中への書き込みと 中の出入りと Rename で 動かない (dir の古さは これで測る)。
	// Stat は 辿った先、Lstat は symlink 自身の作成時刻。消して作り直せば 新しい時刻。
	// 零の時刻 (IsZero) は 測れない: darwin の外の OS と 作成時刻を持たない file system。古いとも新しいとも言わない (ModTime で埋めない)。
	// darwin は 更新時刻を 作成時刻より前へ直されると (touch -t・tar の展開・os.Chtimes) 作成時刻も そこまで下げ 戻さない。
	BirthTime time.Time
	// Owner は 持ち主の user と group の番号。Stat は 辿った先、Lstat は symlink 自身の持ち主。書き込みと Rename で 動かない。
	Owner FileOwner
	// ID は 実体の識別 (同じ device の同じ inode なら 同じ値)。symlink・相対 path・hard link を経ても 同じ実体なら 等しい。
	// 別の FS (別の根) の FileInfo とも比べられる。Lstat が見た symlink は symlink 自身の識別。零は 識別を持たない OS (判定不能)。
	ID FileID
}

// FileOwner は 持ち主の番号。Known が false なら 測れない (持ち主の番号を持たない OS = unix でない)。
// UID・GID の 0 は root と その group ∴ 番号を見る前に 必ず Known を見る (測れない を root の持ち物と読まない)。
// 名前は SysInfo の UserNameOf・GroupNameOf で引く。
type FileOwner struct {
	UID, GID int
	Known    bool
}

// FileID は 実体の識別 (device と inode)。比べられる値。零の値は 識別が無い = 同じかを決められない。
type FileID struct {
	Dev, Ino uint64
}

// Known は 識別を持つ (零でない) かを返す。零の時は 同じ実体かを決められない (判定不能として扱う)。
func (id FileID) Known() bool { return id != FileID{} }

// FS は 宣言した根の下の file を読む・書く・一覧する。
// 新しく作る file と dir の権限は FS を作る時に決まる (NewFS = file 0644・dir 0755、NewPrivateFS = file 0600・dir 0700)。
// 既に在る file を WriteFile・AppendFile・OverwriteAt しても 権限は変えない。
// path は 根からの相対 (区切りは /)。根の外の path は ErrOutsideRoot。
// 無い path は errors.Is(err, fs.ErrNotExist) で判る。
type FS interface {
	ReadFile(path string) ([]byte, error)
	// WriteFile は 親の dir が無ければ作って書く。
	WriteFile(path string, data []byte) error
	// WriteFileSync は WriteFile と同じ動きの後 file の中身と path を引くのに通る dir (親の dir から根まで。symlink の先も) を
	// disk に書き終えて (fsync) から nil を返す = nil の後は 電源が落ちても path から data が読める。
	// 中身の置き換えは WriteFile と同じく途中が見え 途中で落ちれば 欠けうる (欠けを見せない書き方 = 一時の名前へ WriteFileSync してから Link。在る file を置き換えるなら RenameSync)。
	// 全部書けたが fsync に失敗した = ErrNotSynced。dir を fsync できない OS (unix の外) では 何も書かずに errors.ErrUnsupported。
	WriteFileSync(path string, data []byte) error
	// ReadDir は 名前の順で返す。
	ReadDir(path string) ([]DirEntry, error)
	Stat(path string) (FileInfo, error)
	// Remove は file か 空の dir を消す。
	Remove(path string) error
	// Open は file を 読むだけで開く (stream で読む)。dir は 誤り。読み終えたら Close する。
	Open(path string) (io.ReadCloser, error)
	// AppendFile は file の末尾に data を足す。file が無ければ作り 親の dir が無ければ作る。
	AppendFile(path string, data []byte) error
	// AppendFileSync は AppendFile と同じ動きの後 file の中身と path を引くのに通る dir (親の dir から根まで。symlink の先も) を
	// disk に書き終えて (fsync) から nil を返す = nil の後は 電源が落ちても 足した data が path から読める。
	// 全部足せたが fsync に失敗した = ErrNotSynced (足した data は 読める。もう一度足せば 2 重になる)。
	// 他の誤りは 足せていないか 途中まで足した。dir を fsync できない OS (unix の外) では 何も書かずに errors.ErrUnsupported。
	AppendFileSync(path string, data []byte) error
	// CreateExclusive は path に何も無い時だけ 新しい file を作って data を書く (O_EXCL)。親の dir が無ければ作る。
	// 作った = true / 既に在る = false で err が nil (触らない。file・dir・symlink (先が無くても) の どれでも 在る)。
	// 同時に呼んだ process のうち true を受けるのは 1 つだけ。作る事と書く事は 1 つの操作ではない = 他の process は 書きかけを読みうる。
	// true と誤りが一緒に返れば 作ったが書き切れていない (file は残る)。false と誤りは 作れなかった。
	CreateExclusive(path string, data []byte) (created bool, err error)
	// OverwriteAt は 既に在る普通の file の off から len(data) bytes を その場で上書きし fsync してから返す。
	// file を 作らず・伸ばさず・切り詰めず、実体 (FileInfo.ID) と権限を変えない (別の process が開いたままの file を直す時に使う)。
	// 無い path は fs.ErrNotExist。dir・普通の file でない物・off が負・off+len(data) が今の file 長を越える は 誤りで 1 byte も書かない。
	// 空の data は 同じ確かめの後 何も書かずに nil。確かめと書き込みの間に 他の process が file を縮めれば 書いた所まで伸びうる
	// (縮める相手が居る file は 呼び手が排他を取る)。途中の I/O の誤りの後は 一部だけ書けている事がある。
	// 全部書けたが fsync に失敗した = ErrNotSynced。fsync するのは file の中身だけ = 直前に作った名前や Rename した名前が残る事は 言わない。
	OverwriteAt(path string, off int64, data []byte) error
	// TryLock は path の file の排他の印を 待たずに試す。3 つを分けて返す:
	// 取れた = ok が true (unlock が在る) / 他が握っている = ok が false で err が nil / 測れない = err が在る (握られているとも空いているとも言わない)。
	// process を跨いで排他し、同じ process の 2 度目の TryLock (別の FS・symlink・hard link 越しも) とも排他する (印は file の実体に付く)。
	// 守られるのは TryLock (と flock) を使う相手だけで 読み書きは止めない。
	// file が無ければ FS の権限で空の file を作る (親の dir も)。在る file は 読むだけで開き 中身と権限を変えない。dir・普通の file でない物は 誤り。
	// unlock は 1 回だけ効き (2 度目からは 何もしない) file を消さない。捨てても 印は外れない。process が終われば OS が外す。Proc の起こす子は 継がない。
	// 印の付いた file を 消す・Rename で置き換えると 次の TryLock は 新しい実体に付き 排他が壊れる (lock の file は 消さない)。
	// 待ちの周回と上限は 呼び手が Clock で決める。flock を持たない OS (darwin・linux・BSD の外) では 誤り。
	TryLock(path string) (unlock func(), ok bool, err error)
	// TryRLock は 在る file の共有の印を 待たずに試す (読み手どうしは 同時に取れる)。結果の 3 つの分け方・印の付き方・unlock は TryLock と同じ。
	// 他が排他の印 (TryLock か flock の LOCK_EX) を握っている = ok が false で err が nil。共有の印が 1 つでも在る間 TryLock は ok が false。
	// file も 親の dir も 作らない (無い path は fs.ErrNotExist)。読めない file・dir・普通の file でない物は 誤り。
	// 印を 共有から排他へは 変えられない (自分の共有の印とも TryLock は排他する)。読み手が途切れず重なれば 書き手は取れないまま続く ∴ 短く握る。
	TryRLock(path string) (unlock func(), ok bool, err error)
	// MkdirAll は path と その親の dir を 無ければ作る。在れば 何もしない。途中が file なら 誤り。
	MkdirAll(path string) error
	// Lstat は symlink を辿らずに見る。symlink は FileInfo.IsSymlink で名乗る。
	Lstat(path string) (FileInfo, error)
	// Rename は from を to へ移す (両方とも 根の中)。to の親の dir は 在る事。
	// to に file が在れば 置き換える。to が dir なら 誤り。根は 移せない。from と to が 同じ実体の hard link なら 何もしない (両方とも残る)。
	Rename(from, to string) error
	// RenameSync は Rename と同じ動きの後 to を引くのに通る dir (親の dir から根まで) と from の親の dir を disk に書き終えて (fsync) から
	// nil を返す = nil の後は 電源が落ちても to は 移した物を指す。途中で落ちれば to は 前の物か 移した物の どちらか (dir が違えば from の名前も残りうる)。
	// from の中身は書き終えない ∴ 欠けを見せずに file を置き換える書き方 = 同じ dir の一時の名前へ WriteFileSync してから RenameSync。
	// 移せたが fsync に失敗した = ErrNotSynced (戻さない)。他の誤りは 移せていない。dir を fsync できない OS (unix の外) では 何も移さずに errors.ErrUnsupported。
	RenameSync(from, to string) error
	// Link は from (普通の file) と同じ実体を指す hard link を to に作り to を引くのに通る dir (親の dir から根まで) を disk に書き終えてから nil を返す。
	// 中身・権限・FileInfo.ID を共有し 片方を消しても もう片方は残る。同時に呼んだ process のうち 作れるのは 1 つだけ。
	// to に何か (file・dir・symlink (先が無くても)・根) が在る = 何も変えずに fs.ErrExist / from が無い・to の親の dir が無い = fs.ErrNotExist (親を作らない) /
	// from が dir・symlink・普通の file でない物、別の file system へ = その他の誤り。from が無ければ to に何が在っても fs.ErrNotExist。
	// from の中身は書き終えない (先に WriteFileSync で書く)。fs.ErrExist は 相手が dir を書き終えた事を言わない。
	// fs.ErrExist・fs.ErrNotExist は 作れていない。作れたが fsync に失敗した = ErrNotSynced (to は 残る。消さない)。
	// dir を fsync できない OS (unix の外) では 何も作らずに errors.ErrUnsupported。
	Link(from, to string) error
	// RemoveAll は path を 中身ごと消す。無い path は 誤りでない。根は 消せない (誤り)。
	RemoveAll(path string) error
	// Symlink は 根の中の link に target を指す symlink を作る。target は 文字列のまま記録する
	// (根の外を指す target も 作るだけなら誤りでない。辿る操作が 根の外を誤りにする)。
	// link に symlink が在れば 貼り替える (一時の名前で作ってから付け替える = 途中で link が無い時を作らない)。
	// link が file か dir なら 誤り。link の親の dir が無ければ 誤り (errors.Is(err, fs.ErrNotExist))。
	Symlink(target, link string) error
	// Readlink は link が指す target (Symlink に渡した文字列) を返す。symlink でなければ 誤り。
	Readlink(link string) (string, error)
}

// SysInfo は 動いている機体と process の値を返す。
type SysInfo interface {
	// Hostname は host の名前を返す。引けなければ 誤り (空の文字で黙らない)。
	Hostname() (string, error)
	// HomeDir は 動かしている user の home の dir を返す。引けなければ 誤り。
	HomeDir() (string, error)
	// ConfigDir は user の設定の置き場 (os.UserConfigDir) を返す。引けなければ 誤り。
	ConfigDir() (string, error)
	// CacheDir は user の cache の置き場 (os.UserCacheDir) を返す。引けなければ 誤り。
	CacheDir() (string, error)
	// Getwd は process の今の作業 dir を返す。引けなければ 誤り。
	Getwd() (string, error)
	// Executable は この process の実行 file の path (os.Executable) を返す。引けなければ 誤り。
	// この process 自身を子として起こす時は この path を Proc の宣言に渡す。
	Executable() (string, error)
	// EvalSymlinks は 絶対 path の 途中と末尾の symlink を全部解いた 実体の path を返す (中身は読まない)。FS と違い 根に依らず 絶対の symlink も解く。
	// path の ../ は 前の symlink を解いた後の親へ戻る。大文字と小文字は 渡した儘 (実の名前へは直さない)。
	// 無い path・先の無い symlink = fs.ErrNotExist / 絶対 path でない = fs.ErrInvalid / symlink の輪・読めない dir = その他の誤り。
	EvalSymlinks(path string) (string, error)
	// Pid は この process の番号を返す。
	Pid() int
	// Ppid は 親の process の番号を返す。
	Ppid() int
	// PidAlive は 番号 pid の process が居るかを返す。何も送らない。3 つを分けて返す:
	// 居る = true (他の user の process・終わったが 親が待ち終えていない process も) / 居ない = false で err が nil / 測れない = err が在る。
	// pid が 0 以下か 32 bit を越える時と unix でない OS では 測れない。
	// 番号は 使い回される = 居る は 前に記録した process と同じとは限らない (持ち主が生きている間だけ握る印は FS.TryLock)。
	PidAlive(pid int) (alive bool, err error)
	// Uid は この process を動かしている user の番号 (os.Getuid = 実 uid) を返す。0 は root。uid を持たない OS (windows) では -1。
	Uid() int
	// UserNameOf は user の番号 uid の名前を返す (自分の名前 = UserNameOf(Uid()))。3 つを分けて返す:
	// 名前が在る = ok が true / その番号の user は 無い = ok が false で err が nil / 引けない = err が在る。
	// 負か 32 bit を越える番号は fs.ErrInvalid。番号で user を引けない OS (unix でない) では 誤り。cgo 無しの linux は /etc/passwd だけを見る。
	UserNameOf(uid int) (name string, ok bool, err error)
	// GroupNameOf は group の番号 gid の名前を返す。分け方は UserNameOf と同じ (cgo 無しの linux は /etc/group だけを見る)。
	GroupNameOf(gid int) (name string, ok bool, err error)
	// IsTTY は 標準入力が 端末か (端末の属性を読める = isatty) を返す。/dev/null と pipe は false。
	IsTTY() bool
	// IsStdoutTTY・IsStderrTTY は 標準出力・標準誤りが 端末かを IsTTY と同じ見方で返す。
	IsStdoutTTY() bool
	IsStderrTTY() bool
}

// IdGen は 新しい ID を返す。
type IdGen interface {
	// NewID は 呼ぶたびに 違う ID を返す。
	NewID() string
}

// Random は 暗号に使う乱数の byte 列を返す (鍵・nonce・token)。io.Reader と同じ形 = crypto の API へ そのまま渡せる。
// 鍵の生成のうち 渡した読み手を無視する物 (Go 1.26 の crypto/ecdh の GenerateKey 等) は Random で読んだ byte から作る。
type Random interface {
	// Read は p を埋めて 埋めた数を返す。
	Read(p []byte) (n int, err error)
}

// StopSignalOf は err (context.Cause(ctx)・それを %w で包んだ誤り) が 止める頼みなら 受けた signal と true を返す。
// 止める頼みでない誤り・nil は (nil, false)。どの signal で止まったかを 文を読まずに引く時に使う。
func StopSignalOf(err error) (os.Signal, bool) { return rule.SignalOf(err) }

// StopSignal は process へ届く 止める頼みの signal (SIGTERM と SIGINT、望めば SIGHUP も) を受ける。
// 受けている間は Go の既定の終わり方 (即時の終了) をせず、呼び手が 受付を止め 受付中の仕事を猶予の内に終えてから止まれる。
type StopSignal interface {
	// Watch は 止める頼みを受けた時・parent が終わった時・stop を呼んだ時に終わる ctx を返す (標準の signal.NotifyContext と同じ)。
	// signal で終わった ctx の context.Cause は ErrStopRequested に当たる。stop で終わった ctx の Cause は context.Canceled。
	// stop は 受けるのをやめ (以後は 既定の終わり方に戻る) ctx を終える。2 度呼んでも 誤りでない。呼び手は stop を必ず呼ぶ。
	Watch(parent context.Context) (ctx context.Context, stop func())
	// WatchWithHangup は Watch と同じ形で SIGHUP (端末・ssh の切断) も受ける。受けている間は SIGHUP を無視していても (nohup・Session.Detach) 受ける。
	// stop の後 SIGHUP の扱いは 呼ぶ前に戻る (無視していれば 無視に戻る。並べた分は 最後の stop で戻す)。unix でない OS では SIGHUP が届かない。
	WatchWithHangup(parent context.Context) (ctx context.Context, stop func())
}

// Cmd は 起こす program と その引数。
type Cmd struct {
	Name string
	Args []string
	// Dir は 子 process の作業 dir。空なら 親と同じ。
	Dir string
	// Env は 子 process に足す環境変数 (NAME=値)。
	Env []string
	// Unset は 親の環境変数から外して 子へ渡さない名。Env より先に当てる (Env で同じ名を足せば Env が効く)。
	// 外の program の向き先を変える変数を 子へ継がせない時に使う。
	Unset []string
	// StdoutLimit が 0 より大きければ Result.Stdout は 先頭の StdoutLimit bytes まで (超えた分は読み捨て 子は止めない)。
	// 0 は 上限なし。負は 誤り (子を起こさない)。巨大な出力の先頭だけを読む時に memory を上限までに収める。
	StdoutLimit int
	// Stdin は 子 process の標準入力に渡す中身。nil なら 何も渡さない。
	// 秘密 (鍵・password) を disk にも argv にも載せずに渡す時に使う。
	Stdin []byte
	// StdinReader が在れば 子の標準入力へ 読んだ順に流し EOF で閉じる (全体を memory に置かない)。Stdin と一緒は 誤り。
	// reader の誤り (EOF の外) は Run の誤りになる。子が読まなくなった時の書けない誤りは 誤りにしない。
	// Run は 子が終わったら reader を待たずに戻る (読みかけの Read が 1 つ残る事はある。止まった書き手は 呼び手が pipe を CloseWithError で止める)。
	// Exec・Start では 誤り。
	StdinReader io.Reader
	// InheritStdin が true なら Run の子は 親の標準入力を そのまま使う (親が端末なら 子から見ても端末)。Stdin・StdinReader と一緒は 誤り。
	// 親と子は 同じ入力を取り合う = Run の間 親は 標準入力を読まない。
	// 親の標準入力が端末の時に KillGroup か NewSession と一緒に渡すのは 誤り (子を起こさない): 端末の前景から外れた子は 読んだ所で止まり 終わらない。
	// 端末でなければ (pipe・file・/dev/null) 一緒に使える。端末かで分ける時は SysInfo.IsTTY を先に見る。Exec・Start では 誤り。
	InheritStdin bool
	// KillGroup が true なら 子を 新しい process group で起こし ctx が終わった時 group 全体 (孫まで) へ SIGTERM、
	// KillGrace の後に まだ居れば SIGKILL を送る。false なら 子だけを止める。
	// process group を持たない OS (unix でない) では 誤り (黙って子だけを止めない)。
	KillGroup bool
	// KillGrace は KillGroup の SIGTERM から SIGKILL までの猶予。0 以下は 5s。
	KillGrace time.Duration
	// NewSession が true なら Run は 子を 新しい session の頭 (setsid) で起こす。子は 親の制御端末を継がず /dev/tty を開けない。
	// 入出力・終わりを待つ事・ctx の終わりの扱いは false の時と同じ (切り離さない。切り離すのは Start)。端末からの signal (SIGINT・SIGHUP) は 子に届かない。
	// KillGroup と一緒に使える (子の pid が group の番号)。NewSession だけなら ctx の終わりで 子だけを止める。
	// session を持たない OS (unix でない) では 誤り (黙って 親の session で起こさない)。Exec・Start では 誤り。
	NewSession bool
	// Stdout が nil でなければ 子の標準出力は 出た順に ここへ流れ Result.Stdout は 空。Run は 子が終わり 出力を渡し終えてから戻る
	// (読みながら待つ時は Run を goroutine で呼び io.Pipe 等の先を読む。writer が止まると 子も書けずに止まる)。
	// Write の誤りは Run の誤りになる。StdoutLimit (0 より大) と一緒に渡すのは 誤り (子を起こさない)。
	Stdout io.Writer
	// Stderr が nil でなければ 子の標準誤りは 出た順に ここへ流れ Result.Stderr は 空。
	// Stdout と同じ writer を渡せば その Write を 同時に 2 つ呼ばない。
	Stderr io.Writer
	// OnStart が在れば Run は 子を起こせた直後に 子の pid で 1 度呼び 戻ってから 子の終わりを待つ。起こせなかった時は 呼ばない。
	// 走行中の子の木を pid から測る時に使う。子の出力は OnStart の間も 読み続ける。Exec・Start では 誤り。
	OnStart func(pid int)
	// BeforeKill が在れば ctx が終わって 走行中の子を止める時 止める signal を送る前に 子の pid で 1 度呼ぶ (KillGroup なら pid = group の番号)。
	// Run が 子の終わりを待ち終えた後は 呼ばない。Result.Killed = true なら 呼ばれ終えている。Run とは別の goroutine で呼ばれ 戻るまで 子は止まらない
	// (中の仕事は 呼び手が自分の期限で区切る)。KillGrace は 戻ってから数える。Exec・Start では 誤り。
	BeforeKill func(pid int)
}

// defaultKillGrace は Cmd.KillGrace が 0 以下の時の猶予。
const defaultKillGrace = 5 * time.Second

// Result は 子 process の結果。0 以外の ExitCode も 誤りではなく Result で返る。
type Result struct {
	// ExitCode は 子が自分で終えた時の code。子が code を返していない時 (起こせない・signal で死んだ・ctx の終わりで止めた) は -1 で Run は必ず誤りを返す。
	// signal を受けた子が 自分で code を返した時 (shell の 128+番号 等) は その code で 誤り無し。
	// 誤りが在っても 子が自分で終えていれば (StdinReader・writer の誤り、出力の pipe の待ちを切った時) その code = 0 もありうる ゆえ 誤りを先に見る。
	ExitCode int
	Stdout   []byte
	Stderr   []byte
	// StdoutTruncated は Cmd.StdoutLimit を超えて Stdout を切った時 true。
	StdoutTruncated bool
	// Killed は ctx の終わりで止めた時 true (その時 Run の誤りは ctx の誤りを包む)。子が自分で終えた時は false。
	Killed bool
	// Usage は 子の資源の使い方 (子と 子が待ち終えた孫の分)。ctx で止めた子も 待ち終えた後の値。
	Usage Usage
}

// Usage は 子 process の資源の使い方。Known が false (起こせなかった・測る口を持たない OS) なら 値は 0 で 測った 0 ではない。
type Usage struct {
	// CPU は user と system の CPU 時間の和。
	CPU time.Duration
	// PeakRSSKB は 最大の常駐 memory (KiB)。OS ごとの単位の違い (darwin は byte) は 揃えてある。
	PeakRSSKB int64
	// Known は 測れた時 true。
	Known bool
}

// Proc は 宣言した名前の program を起こし 結果を返す。宣言に無い名前は ErrUndeclaredProgram。
type Proc interface {
	Run(ctx context.Context, cmd Cmd) (Result, error)
	// LookPath は 宣言した program の 実行 file の path を返す。宣言に無い名前は ErrUndeclaredProgram、
	// 宣言に在っても 実行 file が見つからなければ errors.Is(err, exec.ErrNotFound) の誤り。
	// この process 自身の実行 file を起こす時は SysInfo.Executable() の path を NewProc の宣言に渡す。
	LookPath(name string) (string, error)
	// Exec は この process を 宣言した program で置き換える (exec(2))。argv = [実行 file の path, Args...]。
	// 環境変数は Run の子と同じ (親の環境変数から Unset を外し Env を足した物)。使う field は Name・Args・Env・Unset だけで
	// 他の field を渡すのは 誤り。成功すれば 戻らない。戻るのは 置き換えられない時だけ (誤りを返す)。unix でない OS では 誤り。
	Exec(cmd Cmd) error
	// Start は 子を 新しい session (setsid) で起こし 終わりを待たずに pid を返す (親が止まっても 子は残る)。
	// 子の標準入力は 無し、標準出力と標準誤りは out の path の file の末尾へ足す (無ければ out の権限で作る)。out は real の FS に限る。
	// 使う field は Name・Args・Env・Unset・Dir。他の field を渡すのは 誤り (子を起こさない)。unix でない OS では 誤り。
	Start(cmd Cmd, out FS, path string) (pid int, err error)
	// Signal は 番号 pid の process 1 つへ sig を送る。誤りは 3 つを分ける:
	// 居ない = os.ErrProcessDone / 送る権限が無い = fs.ErrPermission / 番号か signal の誤り = fs.ErrInvalid (送らない)。
	// 番号の誤り = 1 以下と 32 bit を越える番号。signal の誤り = nil・0 (居るかは SysInfo.PidAlive)・syscall.Signal でない物・64 を越える番号。
	// nil は 送れた だけを言う = 相手が止まったとは限らない (無視も 後始末もできる。終わりは SysInfo.PidAlive で見る)。
	// 番号は 使い回される = 前に記録した番号へ送る時は 送る直前に 同じ process かを 呼び手が確かめる。
	// unix でない OS では 誤り。RunTool の Proc は 送らず ErrUndeclaredProgram (宣言に 相手を書く所が無い)。
	Signal(pid int, sig os.Signal) error
	// SignalGroup は 番号 pgid の process group の全員へ sig を送る。誤りの分け方は Signal と同じ (pgid は 正の番号で渡す)。
	// nil は 1 つ以上へ送れた事を言う。darwin は 終わったが待たれていない process だけの group に 権限が無い を返す。
	SignalGroup(pgid int, sig os.Signal) error
	// SetNice は 番号 pid の process の優先度を nice (-20 から 19。大きいほど他へ譲る。今の値への足し算ではない) にする。
	// 誤りの分け方と番号の誤りは Signal と同じで、nice の範囲の外も fs.ErrInvalid。値を小さくする (優先を上げる) のは root でなければ 権限が無い。
	// 後から起こす子は 値を継ぎ、既に居る子は 変わらない。linux の値は thread ごと = 最初の thread と その後に そこから起こす thread だけが変わる。
	// setpriority を持たない OS (darwin・linux・BSD の外) では 誤り。RunTool の Proc は 変えず ErrUndeclaredProgram。
	SetNice(pid, nice int) error
	// SetNiceGroup は 番号 pgid の process group に今 居る process の優先度を nice にする。他は SetNice と同じ。
	SetNiceGroup(pgid, nice int) error
}

// Session は この process を 端末から切り離す (端末の pane が消えても 仕事を続ける)。
type Session interface {
	// Detach は SIGHUP と SIGPIPE を無視し 標準入力を /dev/null に、標準出力と標準誤りを out の path の file の末尾に向け直す
	// (無ければ out の権限で作る。out は real の FS に限る)。process 全体に効き 戻せない。新しい session は作らない
	// (process group の頭では setsid が EPERM で失敗する。新しい session の子は Proc.Start)。unix でない OS では 誤り。
	Detach(out FS, path string) error
}

// Workdir は 宣言した置き場の下に 作業場を作り 終わりに消す。
type Workdir interface {
	// New は 置き場の直下に name の作業場を作り path を返す。同じ名前が在れば 誤り。
	New(name string) (string, error)
	// Path は 最後に作った作業場の path を返す。無ければ 空。
	Path() string
	// Cleanup は この口が作った作業場を 全て消す。
	Cleanup() error
	// FS は この口が作った作業場 path を根にした FS を返す。この口が作っていない path は 誤り。
	FS(path string) (FS, error)
}

// Set は 1 つの処理に渡す port の組。
type Set struct {
	Clock      Clock
	Env        Env
	FS         FS
	Proc       Proc
	Workdir    Workdir
	SysInfo    SysInfo
	IdGen      IdGen
	Random     Random
	StopSignal StopSignal
	Session    Session
	ProcTable  ProcTable
}
