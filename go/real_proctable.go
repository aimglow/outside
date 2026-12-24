package outside

// この file も 本物の実装 (real)。

import (
	"fmt"
	"os"

	"github.com/aimglow/outside/go/internal/rule"
)

type realProcTable struct{}

// NewProcTable は この機体の process を読む ProcTable を返す。
func NewProcTable() ProcTable { return realProcTable{} }

func (realProcTable) List() ([]ProcInfo, error) {
	list, err := listProcs()
	if err != nil {
		return nil, fmt.Errorf("outside: process の一覧を読めない: %w", err)
	}
	return list, nil
}

func (realProcTable) Cwds(ids []ProcID) ([]Reading[string], error) {
	for _, id := range ids {
		if err := rule.CheckProcID(id.PID, id.Start); err != nil {
			return nil, err
		}
	}
	if err := procTableSupported(); err != nil {
		return nil, fmt.Errorf("outside: process の作業 dir を読めない: %w", err)
	}
	out := make([]Reading[string], len(ids))
	for i, id := range ids {
		dir, err := readSame(id, func() (string, error) { return cwdOf(id.PID) })
		if err != nil {
			out[i] = ReadFailed[string](fmt.Errorf("outside: process %d の作業 dir を読めない: %w", id.PID, err))
			continue
		}
		out[i] = ReadOK(dir)
	}
	return out, nil
}

func (realProcTable) EnvOf(id ProcID, names ...string) (map[string]string, error) {
	if err := rule.CheckProcID(id.PID, id.Start); err != nil {
		return nil, err
	}
	if err := rule.CheckEnvNames(names); err != nil {
		return nil, err
	}
	vals, err := readSame(id, func() (map[string]string, error) { return envOf(id.PID, names) })
	if err != nil {
		return nil, fmt.Errorf("outside: process %d の環境変数を読めない: %w", id.PID, err)
	}
	return vals, nil
}

// readSame は read の前と後で 番号が id の process の物である事を確かめる。違うか 終わっていれば 読んだ物を捨てて os.ErrProcessDone。
func readSame[T any](id ProcID, read func() (T, error)) (T, error) {
	var none T
	if err := sameProc(id); err != nil {
		return none, err
	}
	v, readErr := read()
	// 読めなかった時も 先に見る: 読む間に終わった process の誤りは 訳が当てにならない。
	if err := sameProc(id); err != nil {
		return none, err
	}
	if readErr != nil {
		return none, readErr
	}
	return v, nil
}

// sameProc は id の process が 今も動いているかを確かめる。
func sameProc(id ProcID) error {
	start, running, err := procStart(id.PID)
	if err != nil {
		return err
	}
	if !running || !start.Equal(id.Start) {
		return os.ErrProcessDone
	}
	return nil
}
