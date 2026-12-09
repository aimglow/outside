package rule

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// ErrStopRequested は 止める頼みの signal を受けて ctx が終わった事を表す (context.Cause で引く)。
var ErrStopRequested = errors.New("outside: 止める頼みの signal を受けた")

// StopSignals は StopSignal が受ける signal の組 (SIGINT と SIGTERM)。
var StopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}

// IsStopSignal は sig が StopSignals の 1 つかを返す。
func IsStopSignal(sig os.Signal) bool {
	for _, s := range StopSignals {
		if s == sig {
			return true
		}
	}
	return false
}

// StopCause は sig を受けて終わった ctx の Cause (ErrStopRequested に当たり 文に signal の名を含む)。
func StopCause(sig os.Signal) error {
	return fmt.Errorf("%w (%s)", ErrStopRequested, sig)
}
