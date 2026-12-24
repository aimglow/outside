//go:build darwin

package outside

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"syscall"
	"time"
	"unsafe"

	"github.com/aimglow/outside/go/internal/rule"
)

// この file も 本物の実装 (real)。process の表を kernel へ直に尋ねる (sysctl と proc_info。signal を送らず program も起こさない)。

// sysctl の番号 (sys/sysctl.h)。
const (
	ctlKern      = 1
	kernArgmax   = 8
	kernProc     = 14
	kernProcAll  = 0
	kernProcPid  = 1
	kernProcargs = 49 // KERN_PROCARGS2
)

// kinfo_proc の大きさと 読む欄の位置 (sys/sysctl.h・sys/proc.h。64 bit)。
const (
	kinfoSize    = 648
	kinfoSec     = 0
	kinfoUsec    = 8
	kinfoStat    = 36
	kinfoPid     = 40
	kinfoComm    = 243
	kinfoCommLen = 17
	kinfoUID     = 420
	kinfoPpid    = 560
	kinfoPgid    = 564
	statZombie   = 5 // SZOMB
)

// proc_info の PROC_PIDINFO と 尋ねる種類・答えの大きさと 読む欄の位置 (sys/proc_info.h)。
const (
	procInfoPid     = 2
	pidTaskInfo     = 4
	pidTaskInfoSize = 96
	taskUser        = 16
	taskSystem      = 24
	pidVnodePath    = 9
	pidVnodeSize    = 2352
	cwdPathAt       = 152
	cwdPathEnd      = cwdPathAt + 1024
	pidPath         = 11
	pidPathSize     = 4096
)

func procTableSupported() error { return nil }

// kproc は kinfo_proc の 読む欄。
type kproc struct {
	pid, ppid, pgid, uid int
	start                time.Time
	exited               bool
	comm                 string
}

func parseKinfo(b []byte) ([]kproc, error) {
	if len(b)%kinfoSize != 0 {
		return nil, fmt.Errorf("process の表の大きさ %d byte が %d の倍数でない", len(b), kinfoSize)
	}
	i32 := func(k []byte, at int) int { return int(int32(binary.LittleEndian.Uint32(k[at:]))) }
	var out []kproc
	for k := range slices.Chunk(b, kinfoSize) {
		out = append(out, kproc{
			pid: i32(k, kinfoPid), ppid: i32(k, kinfoPpid), pgid: i32(k, kinfoPgid),
			uid:    int(binary.LittleEndian.Uint32(k[kinfoUID:])),
			start:  time.Unix(int64(binary.LittleEndian.Uint64(k[kinfoSec:])), int64(i32(k, kinfoUsec))*1000).UTC(),
			exited: k[kinfoStat] == statZombie,
			comm:   cString(k[kinfoComm : kinfoComm+kinfoCommLen]),
		})
	}
	return out, nil
}

func cString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// sysctlInto は mib の答えを buf に受け 受けた byte 数を返す。buf が空なら 要る大きさだけを返す。
func sysctlInto(mib []int32, buf []byte) (int, error) {
	n := uintptr(len(buf))
	var p unsafe.Pointer
	if len(buf) > 0 {
		p = unsafe.Pointer(&buf[0])
	}
	_, _, e := syscall.Syscall6(syscall.SYS___SYSCTL, uintptr(unsafe.Pointer(&mib[0])), uintptr(len(mib)), uintptr(p), uintptr(unsafe.Pointer(&n)), 0, 0)
	if e != 0 {
		return 0, e
	}
	return int(n), nil
}

func procInfo(pid, flavor int, buf []byte) (int, error) {
	n, _, e := syscall.Syscall6(syscall.SYS_PROC_INFO, procInfoPid, uintptr(pid), uintptr(flavor), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return int(n), procErr(e)
}

// procErr は 居ない (ESRCH) を os.ErrProcessDone に読み替える。権限が無い (EPERM) は そのままで fs.ErrPermission に当たる。
func procErr(e syscall.Errno) error {
	switch e {
	case 0:
		return nil
	case syscall.ESRCH:
		return os.ErrProcessDone
	}
	return e
}

// snapshot は 今の process の表を 1 回で読む。
func snapshot() ([]kproc, error) {
	mib := []int32{ctlKern, kernProc, kernProcAll}
	for range 8 { // 大きさを尋ねてから読むまでに process が増えると ENOMEM
		n, err := sysctlInto(mib, nil)
		if err != nil {
			return nil, err
		}
		buf := make([]byte, n+n/8+16*kinfoSize)
		n, err = sysctlInto(mib, buf)
		if errors.Is(err, syscall.ENOMEM) {
			continue
		}
		if err != nil {
			return nil, err
		}
		procs, err := parseKinfo(buf[:n])
		if err != nil {
			return nil, err
		}
		// この process が 知っている値で居なければ 表の形が違う (黙って違う値を返さない)。
		if !slices.ContainsFunc(procs, func(k kproc) bool { return k.pid == os.Getpid() && k.uid == os.Geteuid() }) {
			return nil, errors.New("process の表に この process が居ない")
		}
		return procs, nil
	}
	return nil, syscall.ENOMEM
}

// procFields は 表の外で 1 件ずつ尋ねる欄。
type procFields struct {
	sid  Reading[int]
	cpu  Reading[time.Duration]
	path Reading[string]
}

func listProcs() ([]ProcInfo, error) {
	procs, err := snapshot()
	if err != nil {
		return nil, err
	}
	freq, freqErr := timebase()
	fields := make(map[int]procFields, len(procs))
	for _, k := range procs {
		if k.pid > 0 && !k.exited {
			fields[k.pid] = readFields(k, freq, freqErr)
		}
	}
	after, err := snapshot()
	if err != nil {
		return nil, err
	}
	return joinProcs(procs, fields, after), nil
}

// readFields は k の番号で 1 件ずつ尋ねる。番号が まだ k の物かは joinProcs が見る。
func readFields(k kproc, freq uint64, freqErr error) procFields {
	var f procFields
	sid, _, e := syscall.Syscall(syscall.SYS_GETSID, uintptr(k.pid), 0, 0)
	f.sid = readingOf(k.pid, "session の番号", int(sid), procErr(e))
	cpu, err := time.Duration(0), freqErr
	if err == nil {
		cpu, err = cpuOf(k.pid, freq)
	}
	f.cpu = readingOf(k.pid, "CPU 時間", cpu, err)
	if len(k.comm) == kinfoCommLen-1 { // 切れているかもしれない時だけ path を尋ねる
		buf := make([]byte, pidPathSize)
		_, err := procInfo(k.pid, pidPath, buf)
		f.path = readingOf(k.pid, "実行 file の path", cString(buf), err)
	}
	return f
}

func readingOf[T any](pid int, what string, v T, err error) Reading[T] {
	if err != nil {
		return ReadFailed[T](fmt.Errorf("outside: process %d の%sを読めない: %w", pid, what, err))
	}
	return ReadOK(v)
}

// joinProcs は 表 procs に fields を合わせる。後で読み直した表 after に 同じ番号と始まった時刻で居ない process の欄は
// 別の process の値かもしれない ゆえ 捨てて os.ErrProcessDone にする。
func joinProcs(procs []kproc, fields map[int]procFields, after []kproc) []ProcInfo {
	still := make(map[int]time.Time, len(after))
	for _, k := range after {
		still[k.pid] = k.start
	}
	out := make([]ProcInfo, 0, len(procs))
	for _, k := range procs {
		if k.pid <= 0 {
			continue
		}
		f := fields[k.pid]
		if start, ok := still[k.pid]; k.exited || !ok || !start.Equal(k.start) {
			f = procFields{
				sid:  readingOf(k.pid, "session の番号", 0, os.ErrProcessDone),
				cpu:  readingOf(k.pid, "CPU 時間", time.Duration(0), os.ErrProcessDone),
				path: readingOf(k.pid, "実行 file の path", "", os.ErrProcessDone),
			}
		}
		out = append(out, ProcInfo{
			ProcID: ProcID{PID: k.pid, Start: k.start}, PPID: k.ppid, PGID: k.pgid, UID: k.uid, Exited: k.exited,
			SID: f.sid, CPU: f.cpu, Name: nameOfProc(k, f.path),
		})
	}
	slices.SortFunc(out, func(a, b ProcInfo) int { return cmp.Compare(a.PID, b.PID) })
	return out
}

// nameOfProc は 表の名が切れていなければ それを、切れていれば path の末尾を返す。
func nameOfProc(k kproc, full Reading[string]) Reading[string] {
	if len(k.comm) < kinfoCommLen-1 {
		return ReadOK(k.comm)
	}
	p, err := full.Get()
	if err != nil {
		return ReadFailed[string](fmt.Errorf("outside: process %d の名が %d byte で切れていて 続きを読めない: %w", k.pid, len(k.comm), err))
	}
	return ReadOK(path.Base(p))
}

// timebase は CPU 時間の 1 秒あたりの刻みの数 (hw.tbfrequency) を返す。
func timebase() (uint64, error) {
	s, err := syscall.Sysctl("hw.tbfrequency")
	if err != nil {
		return 0, err
	}
	var b [8]byte // Sysctl は 末尾の NUL を落とす
	copy(b[:], s)
	freq := binary.LittleEndian.Uint64(b[:])
	if freq == 0 {
		return 0, errors.New("hw.tbfrequency が 0")
	}
	return freq, nil
}

func cpuOf(pid int, freq uint64) (time.Duration, error) {
	buf := make([]byte, pidTaskInfoSize)
	n, err := procInfo(pid, pidTaskInfo, buf)
	if err != nil {
		return 0, err
	}
	if n != pidTaskInfoSize {
		return 0, fmt.Errorf("答えが %d byte (want %d)", n, pidTaskInfoSize)
	}
	return ticks(binary.LittleEndian.Uint64(buf[taskUser:])+binary.LittleEndian.Uint64(buf[taskSystem:]), freq), nil
}

// ticks は 刻みの数を 時間にする (秒と端数を分ける = 掛け算を溢れさせない)。
func ticks(t, freq uint64) time.Duration {
	return time.Duration(t/freq)*time.Second + time.Duration(t%freq*uint64(time.Second)/freq)
}

// one は 番号 pid の process 1 つを読む。居なければ ok = false。
func one(pid int) (k kproc, ok bool, err error) {
	buf := make([]byte, kinfoSize)
	n, err := sysctlInto([]int32{ctlKern, kernProc, kernProcPid, int32(pid)}, buf)
	if err != nil {
		return kproc{}, false, err
	}
	procs, err := parseKinfo(buf[:n])
	if err != nil || len(procs) == 0 {
		return kproc{}, false, err
	}
	if procs[0].pid != pid {
		return kproc{}, false, fmt.Errorf("process の表の答えの番号が %d", procs[0].pid)
	}
	return procs[0], true, nil
}

func procStart(pid int) (time.Time, bool, error) {
	k, ok, err := one(pid)
	return k.start, ok && !k.exited, err
}

func cwdOf(pid int) (string, error) {
	buf := make([]byte, pidVnodeSize)
	n, err := procInfo(pid, pidVnodePath, buf)
	if err != nil {
		return "", err
	}
	if n != pidVnodeSize {
		return "", fmt.Errorf("答えが %d byte (want %d)", n, pidVnodeSize)
	}
	dir := cString(buf[cwdPathAt:cwdPathEnd])
	if dir == "" {
		return "", errors.New("OS が path を返さない")
	}
	return dir, nil
}

func envOf(pid int, names []string) (map[string]string, error) {
	size := make([]byte, 4)
	if _, err := sysctlInto([]int32{ctlKern, kernArgmax}, size); err != nil {
		return nil, err
	}
	// 小さい buffer では 途中までが返る ゆえ 上限の大きさで受ける。
	buf := make([]byte, int(binary.LittleEndian.Uint32(size))+4)
	n, err := sysctlInto([]int32{ctlKern, kernProcargs, int32(pid)}, buf)
	if errors.Is(err, syscall.EINVAL) {
		// 他の user の process も EINVAL で返る。
		if k, ok, e := one(pid); e == nil && ok && k.uid != os.Geteuid() && os.Geteuid() != 0 {
			return nil, fmt.Errorf("他の user の process: %w", fs.ErrPermission)
		}
	}
	if err != nil {
		return nil, err
	}
	vals, shown, err := rule.ProcArgsEnv(buf[:n], names)
	if err != nil {
		return nil, err
	}
	if !shown {
		return nil, ErrEnvHidden
	}
	return vals, nil
}
