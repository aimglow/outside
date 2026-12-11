package outsidemock

import (
	"errors"
	"sync"

	"github.com/aimglow/outside/go"
)

// Session は 端末から切り離す口の mock。この process を変えない。並行に呼んでも安全。
type Session struct {
	recorder
	mu       sync.Mutex
	detaches []string
}

// NewSession は 何も切り離していない Session を作る。
func NewSession() *Session { return &Session{} }

// Detach は 記録して out の path の file を 無ければ作り nil を返す (標準出力・signal は変えない)。根の外の path は 誤り (real と同じ)。
func (s *Session) Detach(out outside.FS, path string) error {
	s.record("Detach", path)
	if out == nil {
		return errors.New("outsidemock: Detach の out が nil")
	}
	if err := out.AppendFile(path, nil); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detaches = append(s.detaches, path)
	return nil
}

// Detaches は Detach に渡された path を 渡された順に返す。
func (s *Session) Detaches() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.detaches...)
}
