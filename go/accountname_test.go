package outside_test

import (
	"errors"
	"io/fs"
	"math"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// noAccount は どの user・group も持たない番号。
const noAccount = 3987654321

// TC-OUT-SYSINFO-ACCOUNTNAME (real と mock に共通の契約)。users・groups は 在る番号 → 名前。
func accountNameContract(t *testing.T, s outside.SysInfo, users, groups map[int]string) {
	t.Helper()
	for _, c := range []struct {
		what string
		get  func(int) (string, bool, error)
		want map[int]string
	}{{"UserNameOf", s.UserNameOf, users}, {"GroupNameOf", s.GroupNameOf, groups}} {
		for id, want := range c.want {
			if name, ok, err := c.get(id); err != nil || !ok || name != want {
				t.Errorf("%s(%d) = %q, %v, %v (want %q)", c.what, id, name, ok, err, want)
			}
		}
		if name, ok, err := c.get(noAccount); err != nil || ok || name != "" {
			t.Errorf("%s(持たない番号) = %q, %v, %v (want 無い = false・nil)", c.what, name, ok, err)
		}
		for _, id := range []int{-1, math.MinInt, math.MaxUint32 + 1} {
			if name, ok, err := c.get(id); !errors.Is(err, fs.ErrInvalid) || ok || name != "" {
				t.Errorf("%s(%d) = %q, %v, %v (want ErrInvalid)", c.what, id, name, ok, err)
			}
		}
	}
}

func TestAccountName_TC_OUT_SYSINFO_ACCOUNTNAME_mock(t *testing.T) {
	users, groups := map[int]string{0: "root", 501: "alice"}, map[int]string{0: "wheel", 20: "staff"}
	s := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Uid: 501, UserNames: users, GroupNames: groups})
	accountNameContract(t, s, users, groups)
	if name, ok, err := s.UserNameOf(s.Uid()); err != nil || !ok || name != "alice" {
		t.Errorf("自分の名前 = %q, %v, %v (want alice)", name, ok, err)
	}
	accountNameContract(t, outsidemock.NewSysInfo(outsidemock.SysInfoValues{UserNames: map[int]string{}, GroupNames: map[int]string{}}), nil, nil)

	if _, ok, err := outsidemock.NewSysInfo(outsidemock.SysInfoValues{GroupNames: groups}).UserNameOf(0); err == nil || ok || errors.Is(err, fs.ErrInvalid) {
		t.Errorf("UserNames を渡さない UserNameOf = %v, %v (want 宣言の誤り)", ok, err)
	}
	if _, ok, err := outsidemock.NewSysInfo(outsidemock.SysInfoValues{UserNames: users}).GroupNameOf(0); err == nil || ok || errors.Is(err, fs.ErrInvalid) {
		t.Errorf("GroupNames を渡さない GroupNameOf = %v, %v (want 宣言の誤り)", ok, err)
	}
}
