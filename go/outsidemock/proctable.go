package outsidemock

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/internal/rule"
)

// ProcEntry は mock の ProcTable の process 1 つ。test が値として宣言する。
type ProcEntry struct {
	// ProcInfo は List が返す様子。SID・CPU・Name を渡さなければ その欄は 誤り。Exited なら SID・CPU は os.ErrProcessDone になる (real と同じ)。
	outside.ProcInfo
	// Cwd は 作業 dir。渡さなければ 誤り。
	Cwd outside.Reading[string]
	// Env は 起きた時の環境変数の全部 (EnvOf は 名指した名だけを返す)。nil なら 渡していない = 誤り (1 つも無い は 空の map)。
	Env map[string]string
	// EnvErr が在れば EnvOf は これを包んだ誤りを返す (outside.ErrEnvHidden・fs.ErrPermission 等)。
	EnvErr error
}

// ProcTable は 宣言した process の組で答える mock。機体の process を見ない。
type ProcTable struct {
	recorder
	mu      sync.Mutex
	entries []ProcEntry
	bad     error
	listErr error
	reads   int
	onRead  func(n int)
}

// NewProcTable は entries の process が動いている ProcTable を作る。
func NewProcTable(entries ...ProcEntry) *ProcTable {
	p := &ProcTable{}
	p.SetProcs(entries...)
	return p
}

// SetProcs は 動いている process の組を 丸ごと置き換える (起きた・終わった・番号が使い回された)。
// 番号の誤り・Start が無い・同じ番号が 2 つ は 次の読みから 誤りになる。
func (p *ProcTable) SetProcs(entries ...ProcEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries, p.bad = nil, nil
	for _, e := range entries {
		if err := rule.CheckProcID(e.PID, e.Start); err != nil {
			p.bad = fmt.Errorf("outsidemock: 宣言した process: %w", err)
		}
		if slices.ContainsFunc(p.entries, func(o ProcEntry) bool { return o.PID == e.PID }) {
			p.bad = fmt.Errorf("outsidemock: 番号 %d の process が 2 つ宣言されている", e.PID)
		}
		e.Env = maps.Clone(e.Env)
		if e.Exited {
			done := fmt.Errorf("outsidemock: process %d: %w", e.PID, os.ErrProcessDone)
			e.SID, e.CPU = outside.ReadFailed[int](done), outside.ReadFailed[time.Duration](done)
		}
		p.entries = append(p.entries, e)
	}
	slices.SortFunc(p.entries, func(a, b ProcEntry) int { return cmp.Compare(a.PID, b.PID) })
}

// OnRead は 読み (List・Cwds・EnvOf の 1 回) のたびに 答える前に呼ぶ関数を置く。n は 何回目の読みか (1 から)。
// 中で SetProcs・SetListErr を呼べば 読みと読みの間に 様子が変わった事を表せる。
func (p *ProcTable) OnRead(fn func(n int)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onRead = fn
}

// SetListErr は List の誤りを決める (nil で戻す)。
func (p *ProcTable) SetListErr(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.listErr = err
}

// begin は OnRead を呼んでから 今の組を返す。
func (p *ProcTable) begin() ([]ProcEntry, error, error) {
	p.mu.Lock()
	p.reads++
	n, fn := p.reads, p.onRead
	p.mu.Unlock()
	if fn != nil {
		fn(n)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.entries, p.listErr, p.bad
}

// List は 宣言した process を 番号の昇順で返す。1 つも宣言していなければ 誤り (real は 自分が必ず居る)。
func (p *ProcTable) List() ([]outside.ProcInfo, error) {
	p.record("List")
	entries, listErr, bad := p.begin()
	if err := errors.Join(bad, listErr); err != nil {
		return nil, fmt.Errorf("outsidemock: process の一覧を読めない: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("outsidemock: 動いている process が宣言されていない")
	}
	out := make([]outside.ProcInfo, len(entries))
	for i, e := range entries {
		out[i] = e.ProcInfo
	}
	return out, nil
}

// find は id の process を返す。居ない・終わった・番号が別の process の物なら os.ErrProcessDone。
func find(entries []ProcEntry, id outside.ProcID) (ProcEntry, error) {
	for _, e := range entries {
		if e.PID == id.PID && e.Start.Equal(id.Start) && !e.Exited {
			return e, nil
		}
	}
	return ProcEntry{}, fmt.Errorf("outsidemock: process %d: %w", id.PID, os.ErrProcessDone)
}

// Cwds は 宣言した Cwd を返す。番号の誤りは real と同じ。
func (p *ProcTable) Cwds(ids []outside.ProcID) ([]outside.Reading[string], error) {
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = strconv.Itoa(id.PID)
	}
	p.record("Cwds", args...)
	for _, id := range ids {
		if err := rule.CheckProcID(id.PID, id.Start); err != nil {
			return nil, err
		}
	}
	entries, _, bad := p.begin()
	if bad != nil {
		return nil, bad
	}
	out := make([]outside.Reading[string], len(ids))
	for i, id := range ids {
		if e, err := find(entries, id); err != nil {
			out[i] = outside.ReadFailed[string](err)
		} else {
			out[i] = e.Cwd
		}
	}
	return out, nil
}

// EnvOf は 宣言した Env から names の物だけを返す。番号と名の誤りは real と同じ。記録の Args は 番号と名 (値は残さない)。
func (p *ProcTable) EnvOf(id outside.ProcID, names ...string) (map[string]string, error) {
	p.record("EnvOf", append([]string{strconv.Itoa(id.PID)}, names...)...)
	if err := rule.CheckProcID(id.PID, id.Start); err != nil {
		return nil, err
	}
	if err := rule.CheckEnvNames(names); err != nil {
		return nil, err
	}
	entries, _, bad := p.begin()
	if bad != nil {
		return nil, bad
	}
	e, err := find(entries, id)
	if err == nil && e.EnvErr != nil {
		err = fmt.Errorf("outsidemock: process %d の環境変数を読めない: %w", id.PID, e.EnvErr)
	}
	if err == nil && e.Env == nil {
		err = fmt.Errorf("outsidemock: process %d の環境変数 (Env) が宣言されていない", id.PID)
	}
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range names {
		if v, ok := e.Env[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}
