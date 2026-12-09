package outsidemock

import (
	"context"
	"os"
	"sync"

	"github.com/aimglow/outside/go/internal/rule"
)

// StopSignal は 止める頼みの signal の mock。Send で 同期に「受けた」事にする (実の signal と実の時刻を使わない)。並行に呼んでも安全。
type StopSignal struct {
	recorder
	mu       sync.Mutex
	next     int
	watching map[int]context.CancelCauseFunc
}

// NewStopSignal は 何も受けていない StopSignal を作る。
func NewStopSignal() *StopSignal {
	return &StopSignal{watching: map[int]context.CancelCauseFunc{}}
}

// Watch は 記録して Send・parent・stop で終わる ctx を返す。Cause の形は real と同じ。
func (s *StopSignal) Watch(parent context.Context) (context.Context, func()) {
	s.record("Watch")
	ctx, cancel := context.WithCancelCause(parent)
	s.mu.Lock()
	id := s.next
	s.next++
	s.watching[id] = cancel
	s.mu.Unlock()
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			s.record("Stop")
			s.mu.Lock()
			delete(s.watching, id)
			s.mu.Unlock()
			cancel(context.Canceled)
		})
	}
}

// Send は 記録して その時に受けている (stop していない) Watch の ctx を 全部 終えてから戻る。
// 記録の Args は signal の名。SIGTERM と SIGINT の外は どの ctx も終えない (real が受けない signal)。
func (s *StopSignal) Send(sig os.Signal) {
	s.record("Send", sig.String())
	if !rule.IsStopSignal(sig) {
		return
	}
	s.mu.Lock()
	cancels := make([]context.CancelCauseFunc, 0, len(s.watching))
	for _, c := range s.watching {
		cancels = append(cancels, c)
	}
	s.mu.Unlock()
	for _, c := range cancels {
		c(rule.StopCause(sig))
	}
}
