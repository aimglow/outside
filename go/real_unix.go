//go:build unix

package outside

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// この file も 本物の実装 (real)。process group を持つ OS (unix) で Cmd.KillGroup を扱う。

// newSessionAttr は 子を 新しい session の頭で起こす属性。
func newSessionAttr() (*syscall.SysProcAttr, error) {
	return &syscall.SysProcAttr{Setsid: true}, nil
}

// detachProcess は SIGHUP・SIGPIPE を無視し 標準入力を null に、標準出力と標準誤りを out に向け直す。
func detachProcess(null, out *os.File) error {
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	for _, d := range []struct {
		from *os.File
		to   int
		name string
	}{{null, 0, "標準入力"}, {out, 1, "標準出力"}, {out, 2, "標準誤り"}} {
		if err := dupFd(int(d.from.Fd()), d.to); err != nil {
			return fmt.Errorf("outside: %s を向け直せない: %w", d.name, err)
		}
	}
	return nil
}

// probePid は pid へ signal 0 (届くかだけを見る。何も送らない) を試す。
func probePid(pid int) (bool, error) { return aliveOf(syscall.Kill(pid, 0)) }

// sendSignal は pid へ sig を送る。
func sendSignal(pid int, sig syscall.Signal) error { return sentOf(syscall.Kill(pid, sig)) }

// sendGroupSignal は group pgid の全員へ sig を送る。
func sendGroupSignal(pgid int, sig syscall.Signal) error { return sentOf(syscall.Kill(-pgid, sig)) }

// sentOf は 居ない を os.ErrProcessDone へ読み替える。EPERM は そのまま fs.ErrPermission に当たる。
func sentOf(err error) error {
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// aliveOf は signal 0 の結果を 居る・居ない・測れない へ読み替える。EPERM は 送る権限の無い process が 居る。
func aliveOf(err error) (bool, error) {
	switch {
	case err == nil, errors.Is(err, syscall.EPERM):
		return true, nil
	case errors.Is(err, syscall.ESRCH):
		return false, nil
	}
	return false, err
}

// execProcess は この process を file で置き換える (成功すれば 戻らない)。
func execProcess(file string, argv, env []string) error {
	return syscall.Exec(file, argv, env)
}

// killGroup は 新しい process group で起こした子と その孫を ctx の終わりで止める。
type killGroup struct {
	cmd   *exec.Cmd
	grace time.Duration
	stop  *procStop
}

// groupGoneWait は SIGKILL の後に group が消えるのを待つ上限。
const groupGoneWait = time.Second

// newKillGroup は cmd を 新しい process group で起こす形にする (Setsid を先に決めた cmd は その session の group を使う)。
// ctx が終わると Cancel が group 全体へ SIGTERM を送り、WaitDelay (= grace) が 子と pipe を待つ上限になる。
// grace を過ぎて group に まだ居る物は finish が SIGKILL で止める。
// before は SIGTERM を送る前に 子の pid (= group の番号) で呼ぶ。
func newKillGroup(cmd *exec.Cmd, grace time.Duration, stop *procStop, before func(pid int)) (*killGroup, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// 新しい session の頭は 既に 新しい group の頭 (session の頭の setpgid は EPERM で 子を起こせない)。
	cmd.SysProcAttr.Setpgid = !cmd.SysProcAttr.Setsid
	cmd.Cancel = func() error {
		before(cmd.Process.Pid)
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		if err == nil {
			stop.mark()
		}
		return err
	}
	cmd.WaitDelay = grace
	return &killGroup{cmd: cmd, grace: grace, stop: stop}, nil
}

// finish は Run が子を待ち終えた後に呼ぶ。止めに入っていれば SIGTERM から grace の間 group が消えるのを待ち、
// 残っていれば group へ SIGKILL を送り 消えるのを待つ (上限 groupGoneWait)。
func (g *killGroup) finish() {
	at, ok := g.stop.since()
	if !ok || g.cmd.Process == nil {
		return
	}
	pgid := g.cmd.Process.Pid
	if waitGroupGone(pgid, time.Until(at.Add(g.grace))) {
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	waitGroupGone(pgid, groupGoneWait)
}

// waitGroupGone は d の間 group pgid が消えるのを待つ。消えたら true。
func waitGroupGone(pgid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}
