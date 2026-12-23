package outside_test

import (
	"math"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

func wantAlive(t *testing.T, s outside.SysInfo, pid int, want bool, what string) {
	t.Helper()
	if got, err := s.PidAlive(pid); err != nil || got != want {
		t.Errorf("%s の PidAlive(%d) = %v, %v (want %v)", what, pid, got, err, want)
	}
}

func wantUnknown(t *testing.T, s outside.SysInfo, pid int, what string) {
	t.Helper()
	if got, err := s.PidAlive(pid); err == nil || got {
		t.Errorf("%s の PidAlive(%d) = %v, %v (want 誤り)", what, pid, got, err)
	}
}

// TC-OUT-SYSINFO-PIDALIVE (real と mock に共通の契約)。
func pidAliveContract(t *testing.T, s outside.SysInfo) {
	t.Helper()
	self := s.Pid()
	wantAlive(t, s, self, true, "自分")
	for _, pid := range []int{0, -1, -self, math.MaxInt32 + 1, 1<<32 + self, math.MinInt} {
		wantUnknown(t, s, pid, "process の番号でない値")
	}
}

func TestPidAlive_TC_OUT_SYSINFO_PIDALIVE_mock(t *testing.T) {
	s := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Pid: 7, AlivePids: []int{10, 11}, UnknownPids: []int{12}})
	pidAliveContract(t, s)
	wantAlive(t, s, 10, true, "渡した番号")
	wantAlive(t, s, 99, false, "渡した組に無い番号")
	wantUnknown(t, s, 12, "UnknownPids")
	s.SetPidAlive(10, false)
	s.SetPidAlive(99, true)
	s.SetPidAlive(12, false)
	wantAlive(t, s, 10, false, "止まった")
	wantAlive(t, s, 99, true, "起きた")
	wantAlive(t, s, 12, false, "測れるようになった")
	wantAlive(t, s, 11, true, "変えていない番号")
	if c := outsidemock.CallsOf(s.Calls(), "PidAlive"); c[len(c)-1].Args[0] != "11" {
		t.Errorf("記録の末尾 = %+v (want 11)", c[len(c)-1])
	}

	undeclared := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Pid: 7})
	pidAliveContract(t, undeclared)
	wantUnknown(t, undeclared, 10, "AlivePids を渡していない")
	wantAlive(t, outsidemock.NewSysInfo(outsidemock.SysInfoValues{AlivePids: []int{}}), 10, false, "空の AlivePids")
}
