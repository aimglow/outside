package outsidemock

import (
	"maps"
	"slices"
	"sync"

	"github.com/aimglow/outside/go/internal/rule"
)

// Env は mock の環境変数。渡した表だけを返し Set・Unset は その表を書き換える (機体の環境変数は 読まず 変えない)。
type Env struct {
	recorder
	mu   sync.Mutex
	vars map[string]string
}

// NewEnv は vars の写しを持つ Env を返す。
func NewEnv(vars map[string]string) *Env {
	m := make(map[string]string, len(vars))
	for k, v := range vars {
		m[k] = v
	}
	return &Env{vars: m}
}

func (e *Env) Lookup(name string) (string, bool) {
	e.record("Lookup", name)
	return e.lookup(name)
}

// LookupUntracked は Lookup と同じ。記録の名前で見分ける (mock は どちらも 機体の環境変数を読まない)。
func (e *Env) LookupUntracked(name string) (string, bool) {
	e.record("LookupUntracked", name)
	return e.lookup(name)
}

func (e *Env) lookup(name string) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	v, ok := e.vars[name]
	return v, ok
}

// Names は 表に在る名前を 名前の順で返す (Set・Unset の後の表)。
func (e *Env) Names() []string {
	e.record("Names")
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Sorted(maps.Keys(e.vars))
}

// Set は 表の name を value にする。名前と値の誤りは real と同じ (置かない)。記録には 名前だけを載せる (値は載せない)。
func (e *Env) Set(name, value string) error {
	e.record("Set", name)
	if err := rule.EnvName(name); err != nil {
		return err
	}
	if err := rule.EnvValue(value); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.vars[name] = value
	return nil
}

// Unset は 表から name を外す。無い名前も 誤りでない。名前の誤りは real と同じ。
func (e *Env) Unset(name string) error {
	e.record("Unset", name)
	if err := rule.EnvName(name); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.vars, name)
	return nil
}
