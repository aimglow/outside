//go:build !unix

package outside

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// この file も 本物の実装 (real)。process group を持たない OS では Cmd.KillGroup を 誤りにする (黙って子だけを止めない)。

type killGroup struct{}

func newKillGroup(*exec.Cmd, time.Duration, *procStop, func(int)) (*killGroup, error) {
	return nil, errors.New("KillGroup は process group を持たない OS では使えない")
}

func (*killGroup) finish() {}

// probePid は unix でない OS では 誤り (signal 0 を持たない)。
func probePid(int) (bool, error) {
	return false, errors.New("PidAlive は unix でない OS では使えない")
}

// sendSignal は unix でない OS では 誤り。
func sendSignal(int, syscall.Signal) error {
	return errors.New("Signal は unix でない OS では使えない")
}

// sendGroupSignal は unix でない OS では 誤り。
func sendGroupSignal(int, syscall.Signal) error {
	return errors.New("SignalGroup は unix でない OS では使えない")
}

// execProcess は unix でない OS では 誤り (process を置き換える exec(2) を持たない)。
func execProcess(string, []string, []string) error {
	return errors.New("Exec は unix でない OS では使えない")
}

// newSessionAttr は unix でない OS では 誤り (新しい session を持たない)。
func newSessionAttr() (*syscall.SysProcAttr, error) {
	return nil, errors.New("新しい session (Start・Cmd.NewSession) は unix でない OS では使えない")
}

// detachProcess は unix でない OS では 誤り。
func detachProcess(_, _ *os.File) error {
	return errors.New("Detach は unix でない OS では使えない")
}
