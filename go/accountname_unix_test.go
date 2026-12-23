//go:build unix

package outside_test

import (
	"os"
	"os/user"
	"strconv"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-SYSINFO-ACCOUNTNAME (real): 期待は os/user に 直に聞く (root だけは 名前を決めて見る)。
func TestAccountName_TC_OUT_SYSINFO_ACCOUNTNAME_real(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	groups := map[int]string{}
	for _, gid := range []int{0, os.Getgid()} {
		g, err := user.LookupGroupId(strconv.Itoa(gid))
		if err != nil {
			t.Fatal(err)
		}
		groups[gid] = g.Name
	}
	accountNameContract(t, outside.NewSysInfo(), map[int]string{os.Getuid(): me.Username, 0: "root"}, groups)
}
