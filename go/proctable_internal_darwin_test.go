//go:build darwin

package outside

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TC-OUT-PROCTABLE (real の中): 読む間に 終わった process・番号が使い回された process の欄を 捨てる。
func TestJoinProcs_TC_OUT_PROCTABLE(t *testing.T) {
	at := time.Unix(100, 0).UTC()
	long := strings.Repeat("n", kinfoCommLen-1)
	k := func(pid int, start time.Time, comm string) kproc { return kproc{pid: pid, start: start, comm: comm} }
	f := procFields{sid: ReadOK(7), cpu: ReadOK(time.Second), path: ReadOK("/x/" + long + "-rest")}
	exited := k(5, at, "zombie")
	exited.exited = true
	got := joinProcs(
		[]kproc{exited, k(4, at, "reused"), k(3, at, long), k(2, at, long), k(1, at, "short"), k(0, at, "kernel")},
		map[int]procFields{1: f, 2: f, 3: f, 4: f},
		[]kproc{k(1, at, ""), k(2, at, ""), k(4, at.Add(time.Microsecond), ""), exited},
	)
	if len(got) != 5 {
		t.Fatalf("%d 件 (want 5 = 番号 0 を除く)", len(got))
	}
	for i, want := range []struct {
		name string // 空なら 読めない
		live bool
	}{{"short", true}, {long + "-rest", true}, {"", false}, {"reused", false}, {"zombie", false}} {
		p := got[i]
		if p.PID != i+1 {
			t.Errorf("%d 件目の番号 = %d", i, p.PID)
		}
		sid, sidErr := p.SID.Get()
		_, cpuErr := p.CPU.Get()
		if want.live && (sidErr != nil || cpuErr != nil || sid != 7) {
			t.Errorf("process %d = SID %d, %v・CPU %v (want 読めた値)", p.PID, sid, sidErr, cpuErr)
		}
		if !want.live && (!errors.Is(sidErr, os.ErrProcessDone) || !errors.Is(cpuErr, os.ErrProcessDone)) {
			t.Errorf("process %d = SID %v・CPU %v (want os.ErrProcessDone)", p.PID, sidErr, cpuErr)
		}
		name, err := p.Name.Get()
		if name != want.name || (err != nil) != (want.name == "") {
			t.Errorf("process %d の Name = %q, %v (want %q)", p.PID, name, err, want.name)
		}
	}
}

func TestTicks_TC_OUT_PROCTABLE(t *testing.T) {
	const freq = 24_000_000
	for in, want := range map[uint64]time.Duration{0: 0, 12_000_000: 500 * time.Millisecond, freq * 3600 * 24 * 30: 30 * 24 * time.Hour} {
		if got := ticks(in, freq); got != want {
			t.Errorf("ticks(%d) = %v (want %v)", in, got, want)
		}
	}
}

func TestReadSame_TC_OUT_PROCTABLE(t *testing.T) {
	k, ok, err := one(os.Getpid())
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	id := ProcID{PID: k.pid, Start: k.start}
	if v, err := readSame(id, func() (int, error) { return 1, nil }); v != 1 || err != nil {
		t.Errorf("同じ process = %d, %v", v, err)
	}
	// 前に違えば 読まない。
	id.Start = id.Start.Add(time.Microsecond)
	if _, err := readSame(id, func() (int, error) { t.Error("別の process を読んだ"); return 1, nil }); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("別の process = %v", err)
	}
	if _, err := parseKinfo(make([]byte, kinfoSize+1)); err == nil {
		t.Error("大きさの合わない表が 誤りでない")
	}
}

// 尋ねる間に終わった process は OS が ESRCH で答える (表には zombie で残る事が在る)。
func TestProcErr_TC_OUT_PROCTABLE(t *testing.T) {
	for e, want := range map[syscall.Errno]error{0: nil, syscall.ESRCH: os.ErrProcessDone, syscall.EPERM: fs.ErrPermission, syscall.EINVAL: syscall.EINVAL} {
		if got := procErr(e); !errors.Is(got, want) {
			t.Errorf("procErr(%d) = %v (want %v)", e, got, want)
		}
	}
	if err := procErr(syscall.EINVAL); errors.Is(err, os.ErrProcessDone) || errors.Is(err, fs.ErrPermission) {
		t.Errorf("procErr(EINVAL) = %v (want 測れない)", err)
	}
}
