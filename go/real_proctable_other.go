//go:build !darwin

package outside

import (
	"errors"
	"time"
)

// この file も 本物の実装 (real)。process の表を読む口は darwin だけが持つ。

func procTableSupported() error { return errors.ErrUnsupported }

func listProcs() ([]ProcInfo, error) { return nil, errors.ErrUnsupported }

func procStart(int) (time.Time, bool, error) { return time.Time{}, false, errors.ErrUnsupported }

func cwdOf(int) (string, error) { return "", errors.ErrUnsupported }

func envOf(int, []string) (map[string]string, error) { return nil, errors.ErrUnsupported }
