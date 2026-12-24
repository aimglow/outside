package outsidemock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/internal/rule"
)

// Func は ctx を受けて 結果を決める関数 (WithFunc で宣言する)。実の process・実時間を使わない。
type Func func(ctx context.Context, c outside.Cmd) (outside.Result, error)

// Proc は mock の子 process。起こされた内容を記録し 決めた結果を返す。program を起こさない。
type Proc struct {
	recorder
	mu       sync.Mutex
	programs map[string]Func
	paths    map[string]string
	cmds     []outside.Cmd
	execs    []outside.Cmd
	starts   []StartCall
	runPids  int
	signalFn func(pid int, sig os.Signal) error
	signals  []SentSignal
	// groupSignalFn は SignalGroup の結果を決める関数。
	groupSignalFn func(pgid int, sig os.Signal) error
	// niceFn・groupNiceFn は SetNice・SetNiceGroup の結果を決める関数。nices は 効いた物。
	niceFn, groupNiceFn func(n, nice int) error
	nices               []NiceSet
	// terminalStdin は 親の標準入力が端末か (WithTerminalStdin)。
	terminalStdin bool
}

// SentSignal は 届いた signal と 届いた相手の番号。Group が true なら Pid は process group の番号 (SignalGroup)。
type SentSignal struct {
	Pid    int
	Group  bool
	Signal os.Signal
}

// WithSignal は Signal の結果を決める関数 fn を宣言し p を返す (前の宣言は 置き換わる)。fn が返す物:
// nil = 届いた (Signals に残る) / os.ErrProcessDone = 居ない / fs.ErrPermission = 送る権限が無い / 他の誤り = 送れない。
// 相手が止まる事は fn の中で SysInfo.SetPidAlive(pid, false) を呼んで表す。
func (p *Proc) WithSignal(fn func(pid int, sig os.Signal) error) *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.signalFn = fn
	return p
}

// WithGroupSignal は SignalGroup の結果を決める関数 fn を宣言し p を返す。fn が返す物は WithSignal と同じ。
func (p *Proc) WithGroupSignal(fn func(pgid int, sig os.Signal) error) *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.groupSignalFn = fn
	return p
}

// Signal は WithSignal の関数で答える (process へ何も送らない)。宣言していなければ 誤り (居ないとも 届いたとも言わない)。
// 番号と signal の誤りは real と同じで 関数を呼ばない。記録の Args は 番号と signal の名。
func (p *Proc) Signal(pid int, sig os.Signal) error {
	p.record("Signal", strconv.Itoa(pid), fmt.Sprint(sig))
	return p.signal(pid, false, sig)
}

// SignalGroup は WithGroupSignal の関数で答える。他は Signal と同じ。
func (p *Proc) SignalGroup(pgid int, sig os.Signal) error {
	p.record("SignalGroup", strconv.Itoa(pgid), fmt.Sprint(sig))
	return p.signal(pgid, true, sig)
}

func (p *Proc) signal(n int, group bool, sig os.Signal) error {
	if err := rule.CheckTarget(n); err != nil {
		return err
	}
	s, err := rule.CheckSignal(sig)
	if err != nil {
		return err
	}
	p.mu.Lock()
	fn, what, with := p.signalFn, "process", "WithSignal"
	if group {
		fn, what, with = p.groupSignalFn, "process group", "WithGroupSignal"
	}
	p.mu.Unlock()
	if fn == nil {
		return fmt.Errorf("outsidemock: %s %d へ %s を送った時の結果 (%s) が宣言されていない", what, n, s, with)
	}
	if err := fn(n, s); err != nil {
		return fmt.Errorf("outsidemock: %s %d へ %s を送れない: %w", what, n, s, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.signals = append(p.signals, SentSignal{Pid: n, Group: group, Signal: s})
	return nil
}

// Signals は 届いた signal を 届いた順に返す (誤りになった分は Calls にだけ残る)。
func (p *Proc) Signals() []SentSignal {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]SentSignal(nil), p.signals...)
}

// StartCall は Start に渡された Cmd と 出力の path と 返した pid。
type StartCall struct {
	Cmd  outside.Cmd
	Path string
	Pid  int
}

// startPidBase は mock の Start が返す pid の初め (呼んだ順に 1 ずつ増える)。
const startPidBase = 1001

// runPidBase は mock の Run の子の pid の初め (起こした順に 1 ずつ増える。Start とは別の列)。
const runPidBase = 2001

// Starts は Start に渡された物を 渡された順に返す。
func (p *Proc) Starts() []StartCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]StartCall(nil), p.starts...)
}

// Start は 記録して out の path の file を 無ければ作り 決めた pid (1001 から 呼んだ順に 1 ずつ) を返す (子を起こさない)。
// 宣言に無い名前は ErrUndeclaredProgram、Name・Args・Env・Unset・Dir の外の field と 根の外の path は 誤り (real と同じ。記録しない)。
func (p *Proc) Start(cmd outside.Cmd, out outside.FS, path string) (int, error) {
	p.record("Start", append([]string{cmd.Name}, cmd.Args...)...)
	p.mu.Lock()
	_, ok := p.programs[cmd.Name]
	p.mu.Unlock()
	if !ok {
		return 0, fmt.Errorf("%w: %s", outside.ErrUndeclaredProgram, cmd.Name)
	}
	if cmd.Stdin != nil || cmd.StdinReader != nil || cmd.InheritStdin || cmd.StdoutLimit != 0 || cmd.KillGroup || cmd.KillGrace != 0 || cmd.NewSession || cmd.Stdout != nil || cmd.Stderr != nil || cmd.OnStart != nil || cmd.BeforeKill != nil {
		return 0, errors.New("outsidemock: Start は Name・Args・Env・Unset・Dir だけを使う")
	}
	if out == nil {
		return 0, errors.New("outsidemock: Start の out が nil")
	}
	if err := out.AppendFile(path, nil); err != nil {
		return 0, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	call := StartCall{Cmd: cmd, Path: path, Pid: startPidBase + len(p.starts)}
	call.Cmd.Args = append([]string(nil), cmd.Args...)
	call.Cmd.Env = append([]string(nil), cmd.Env...)
	call.Cmd.Unset = append([]string(nil), cmd.Unset...)
	p.starts = append(p.starts, call)
	return call.Pid, nil
}

// WithTerminalStdin は 親の標準入力が端末である事を宣言し p を返す (宣言しなければ 端末でない)。
// 端末なら InheritStdin と KillGroup・NewSession を一緒に渡す Run は 誤り (real と同じ)。
func (p *Proc) WithTerminalStdin() *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.terminalStdin = true
	return p
}

// NiceSet は 効いた優先度の決め。Group が true なら Pid は process group の番号 (SetNiceGroup)。
type NiceSet struct {
	Pid   int
	Group bool
	Nice  int
}

// WithNice は SetNice の結果を決める関数 fn を宣言し p を返す (前の宣言は 置き換わる)。
// fn が返す物: nil = 効いた (Nices に残る) / os.ErrProcessDone = 居ない / fs.ErrPermission = 権限が無い / 他の誤り = 決められない。
func (p *Proc) WithNice(fn func(pid, nice int) error) *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.niceFn = fn
	return p
}

// WithGroupNice は SetNiceGroup の結果を決める関数 fn を宣言し p を返す。fn が返す物は WithNice と同じ。
func (p *Proc) WithGroupNice(fn func(pgid, nice int) error) *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.groupNiceFn = fn
	return p
}

// SetNice は WithNice の関数で答える (process に触らない)。宣言していなければ 誤り。番号と nice の誤りは real と同じで 関数を呼ばない。
func (p *Proc) SetNice(pid, nice int) error {
	p.record("SetNice", strconv.Itoa(pid), strconv.Itoa(nice))
	return p.setNice(pid, false, nice)
}

// SetNiceGroup は WithGroupNice の関数で答える。他は SetNice と同じ。
func (p *Proc) SetNiceGroup(pgid, nice int) error {
	p.record("SetNiceGroup", strconv.Itoa(pgid), strconv.Itoa(nice))
	return p.setNice(pgid, true, nice)
}

func (p *Proc) setNice(n int, group bool, nice int) error {
	if err := rule.CheckTarget(n); err != nil {
		return err
	}
	if err := rule.CheckNice(nice); err != nil {
		return err
	}
	p.mu.Lock()
	fn, what, with := p.niceFn, "process", "WithNice"
	if group {
		fn, what, with = p.groupNiceFn, "process group", "WithGroupNice"
	}
	p.mu.Unlock()
	if fn == nil {
		return fmt.Errorf("outsidemock: %s %d の nice を %d にした時の結果 (%s) が宣言されていない", what, n, nice, with)
	}
	if err := fn(n, nice); err != nil {
		return fmt.Errorf("outsidemock: %s %d の nice を %d にできない: %w", what, n, nice, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nices = append(p.nices, NiceSet{Pid: n, Group: group, Nice: nice})
	return nil
}

// Nices は 効いた SetNice・SetNiceGroup を 効いた順に返す (誤りになった分は Calls にだけ残る)。
func (p *Proc) Nices() []NiceSet {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]NiceSet(nil), p.nices...)
}

// Execs は Exec に渡された Cmd を 渡された順に返す (置き換えの中身を test が検める)。
func (p *Proc) Execs() []outside.Cmd {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]outside.Cmd, len(p.execs))
	for i, c := range p.execs {
		c.Args = append([]string(nil), c.Args...)
		c.Env = append([]string(nil), c.Env...)
		c.Unset = append([]string(nil), c.Unset...)
		out[i] = c
	}
	return out
}

// Exec は 記録して 置き換えた事として nil を返す (real は 置き換えに成功すれば 戻らない)。記録の Args は 名前に続けて 引数。
// 宣言に無い名前は ErrUndeclaredProgram、Name・Args・Env・Unset の外の field は 誤り (real と同じ。記録しない)。
func (p *Proc) Exec(cmd outside.Cmd) error {
	p.record("Exec", append([]string{cmd.Name}, cmd.Args...)...)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.programs[cmd.Name]; !ok {
		return fmt.Errorf("%w: %s", outside.ErrUndeclaredProgram, cmd.Name)
	}
	if cmd.Dir != "" || cmd.Stdin != nil || cmd.StdinReader != nil || cmd.InheritStdin || cmd.StdoutLimit != 0 || cmd.KillGroup || cmd.KillGrace != 0 || cmd.NewSession || cmd.Stdout != nil || cmd.Stderr != nil || cmd.OnStart != nil || cmd.BeforeKill != nil {
		return errors.New("outsidemock: Exec は Name・Args・Env・Unset だけを使う")
	}
	p.execs = append(p.execs, cmd)
	return nil
}

// Cmds は 起こされた Cmd を 起こされた順に返す (Stdin・InheritStdin・Env・Unset・Dir・KillGroup・KillGrace・NewSession・Stdout・Stderr まで test から読める)。
func (p *Proc) Cmds() []outside.Cmd {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]outside.Cmd, len(p.cmds))
	for i, c := range p.cmds {
		c.Args = append([]string(nil), c.Args...)
		c.Env = append([]string(nil), c.Env...)
		c.Unset = append([]string(nil), c.Unset...)
		c.Stdin = append([]byte(nil), c.Stdin...)
		out[i] = c
	}
	return out
}

// NewProc は programs (名前 → 結果を決める関数) を宣言した Proc を返す。
// 関数が nil の名前は 空の結果 (exit 0) を返す。
func NewProc(programs map[string]func(outside.Cmd) outside.Result) *Proc {
	m := make(map[string]Func, len(programs))
	for k, v := range programs {
		if v == nil {
			m[k] = nil
			continue
		}
		fn := v
		m[k] = func(_ context.Context, c outside.Cmd) (outside.Result, error) { return fn(c), nil }
	}
	return &Proc{programs: m}
}

// WithFunc は name を ctx を受ける関数 fn で宣言し p を返す (同じ名前の前の宣言は 置き換わる)。
// fn が nil なら 空の結果 (exit 0) を返す。fn の前か後に ctx が終わっていれば Run は Killed = true と ctx の誤りを返す
// (fn は ctx.Done() を待って 止められる子を表せる)。
func (p *Proc) WithFunc(name string, fn Func) *Proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.programs[name] = fn
	return p
}

// WithPaths は LookPath が返す path (名前 → 実行 file の path) を渡し p を返す。前に渡した表は 置き換わる。
// 表に無い名前の LookPath は 見つからない誤り (errors.Is(err, exec.ErrNotFound))。
func (p *Proc) WithPaths(paths map[string]string) *Proc {
	m := make(map[string]string, len(paths))
	for k, v := range paths {
		m[k] = v
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paths = m
	return p
}

// LookPath は WithPaths で渡した path を返す。NewProc・WithFunc で宣言していない名前は ErrUndeclaredProgram。
func (p *Proc) LookPath(name string) (string, error) {
	p.record("LookPath", name)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.programs[name]; !ok {
		return "", fmt.Errorf("%w: %s", outside.ErrUndeclaredProgram, name)
	}
	if file, ok := p.paths[name]; ok && file != "" {
		return file, nil
	}
	return "", fmt.Errorf("outsidemock: program %s の path が渡されていない: %w", name, exec.ErrNotFound)
}

// Fixed は 引数に依らず r を返す関数を作る。
func Fixed(r outside.Result) func(outside.Cmd) outside.Result {
	return func(outside.Cmd) outside.Result { return r }
}

// Run は 記録して 決めた結果を返す。記録の Args は 名前に続けて 引数。
// ctx が 関数の前か後に終わっていれば Result.Killed = true と ctx の誤りを返す。
// 子の pid は 2001 から 起こした順。OnStart は 関数の前に その pid で呼ぶ。BeforeKill が在れば 関数の見る ctx は
// Run の ctx が終わった時に BeforeKill を呼び終えてから 同じ Cause で終わる (real の 止める前に呼ぶ順)。
// 関数が ctx を見ずに戻っても Run の ctx が終わっていれば BeforeKill を呼んでから Killed = true を返す。
func (p *Proc) Run(ctx context.Context, cmd outside.Cmd) (outside.Result, error) {
	none := outside.Result{ExitCode: rule.NoExitCode}
	p.record("Run", append([]string{cmd.Name}, cmd.Args...)...)
	p.mu.Lock()
	p.cmds = append(p.cmds, cmd)
	fn, ok := p.programs[cmd.Name]
	terminal := p.terminalStdin
	p.mu.Unlock()
	if !ok {
		return none, fmt.Errorf("%w: %s", outside.ErrUndeclaredProgram, cmd.Name)
	}
	if cmd.StdoutLimit < 0 {
		return none, fmt.Errorf("outsidemock: StdoutLimit が負 (%d)", cmd.StdoutLimit)
	}
	if cmd.Stdout != nil && cmd.StdoutLimit > 0 {
		return none, errors.New("outsidemock: Stdout の writer と StdoutLimit は 一緒に渡せない")
	}
	if cmd.Stdin != nil && cmd.StdinReader != nil {
		return none, errors.New("outsidemock: Stdin と StdinReader は 一緒に渡せない")
	}
	if cmd.InheritStdin && (cmd.Stdin != nil || cmd.StdinReader != nil) {
		return none, errors.New("outsidemock: InheritStdin と Stdin・StdinReader は 一緒に渡せない")
	}
	if cmd.InheritStdin && (cmd.KillGroup || cmd.NewSession) && terminal {
		return none, errors.New("outsidemock: 標準入力が端末の時 InheritStdin と KillGroup・NewSession は 一緒に使えない")
	}
	if err := ctx.Err(); err != nil {
		return outside.Result{Killed: true, ExitCode: rule.NoExitCode}, err
	}
	p.mu.Lock()
	pid := runPidBase + p.runPids
	p.runPids++
	p.mu.Unlock()
	if cmd.OnStart != nil {
		cmd.OnStart(pid)
	}
	child := newMockChild(ctx, cmd.BeforeKill, pid)
	var res outside.Result
	var err error
	if fn != nil {
		res, err = fn(child.ctx, cmd)
		if err != nil && res.ExitCode == 0 {
			res.ExitCode = rule.NoExitCode // 誤りだけを決めた関数 = 子は code を返していない
		}
	}
	ctxErr := child.finish()
	res = limitStdout(res, cmd.StdoutLimit)
	res, werr := streamOutput(res, cmd)
	if werr != nil && err == nil {
		err = werr
	}
	if ctxErr != nil {
		res.Killed = true
		res.ExitCode = rule.NoExitCode // 止めた子の code は 結果にしない (real と同じ)
		return res, ctxErr
	}
	return res, err
}

// mockChild は 走行中の子を表す。Run の ctx が終わると BeforeKill を 1 度呼び その後に 子の見る ctx を同じ Cause で終える。
type mockChild struct {
	ctx    context.Context // 子の関数が見る ctx
	parent context.Context
	cancel context.CancelCauseFunc
	before func(pid int)
	pid    int
	mu     sync.Mutex
	state  childState
	quit   chan struct{}
	done   chan struct{}
}

type childState int

const (
	childRunning childState = iota
	childKilling
	childWaited
)

func newMockChild(parent context.Context, before func(pid int), pid int) *mockChild {
	if before == nil {
		return &mockChild{ctx: parent, parent: parent}
	}
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(parent))
	c := &mockChild{ctx: ctx, parent: parent, cancel: cancel, before: before, pid: pid, quit: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(c.done)
		select {
		case <-parent.Done():
			c.kill()
		case <-c.quit:
		}
	}()
	return c
}

// kill は 走行中なら BeforeKill を呼んでから 子の ctx を Run の ctx の Cause で終える。
func (c *mockChild) kill() {
	c.mu.Lock()
	if c.state != childRunning {
		c.mu.Unlock()
		return
	}
	c.state = childKilling
	c.mu.Unlock()
	c.before(c.pid)
	c.cancel(context.Cause(c.parent))
}

// finish は 子の関数が戻った時に呼ぶ。Run の ctx の誤りを返す (終わっていなければ nil)。
// 誤りを返す時は BeforeKill を呼び終えている。返った後に BeforeKill は呼ばれない。
func (c *mockChild) finish() error {
	if c.before == nil {
		return c.parent.Err()
	}
	c.mu.Lock()
	ctxErr := c.parent.Err()
	if ctxErr == nil && c.state == childRunning {
		c.state = childWaited
	}
	c.mu.Unlock()
	if ctxErr != nil {
		c.kill()
	}
	close(c.quit)
	<-c.done
	c.cancel(context.Canceled)
	return ctxErr
}

// streamOutput は real と同じく Cmd.Stdout・Cmd.Stderr の writer へ 決めた出力を書き Result では 空にする。
// Write の誤りは 返す (real は 子の出力を写す途中の誤りを Run の誤りにする)。
func streamOutput(res outside.Result, cmd outside.Cmd) (outside.Result, error) {
	var errs []error
	if cmd.Stdout != nil {
		if len(res.Stdout) > 0 {
			if _, err := cmd.Stdout.Write(res.Stdout); err != nil {
				errs = append(errs, fmt.Errorf("outsidemock: Stdout の writer: %w", err))
			}
		}
		res.Stdout = nil
	}
	if cmd.Stderr != nil {
		if len(res.Stderr) > 0 {
			if _, err := cmd.Stderr.Write(res.Stderr); err != nil {
				errs = append(errs, fmt.Errorf("outsidemock: Stderr の writer: %w", err))
			}
		}
		res.Stderr = nil
	}
	return res, errors.Join(errs...)
}

// limitStdout は real と同じく Stdout を 先頭の limit bytes までにし 切った事を StdoutTruncated で名乗る (0 は 上限なし)。
func limitStdout(res outside.Result, limit int) outside.Result {
	if limit > 0 && len(res.Stdout) > limit {
		res.Stdout = append([]byte(nil), res.Stdout[:limit]...)
		res.StdoutTruncated = true
	}
	return res
}
