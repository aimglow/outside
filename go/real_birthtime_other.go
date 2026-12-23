//go:build !darwin

package outside

import (
	"io/fs"
	"time"
)

// この file も 本物の実装 (real)。darwin でない OS では 作成時刻を読まない (零の時刻 = 測れない)。
func birthTime(fs.FileInfo) time.Time { return time.Time{} }
