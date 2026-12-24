package outside_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aimglow/outside/go"
)

const (
	untrackedChild = "OUTSIDE_TEST_UNTRACKED_CHILD"
	untrackedName  = "OUTSIDE_TEST_UNTRACKED"
	trackedName    = "OUTSIDE_TEST_TRACKED"
)

// TC-OUT-ENV-UNTRACKED (real): 子の test の入力の記録 (go test が cache の鍵に使う file) に Lookup の名前だけが載る。
func TestEnv_TC_OUT_ENV_UNTRACKED(t *testing.T) {
	if os.Getenv(untrackedChild) != "" {
		e := outside.NewEnv()
		if v, ok := e.LookupUntracked(untrackedName); !ok || v != "u" {
			t.Errorf("LookupUntracked = %q, %v", v, ok)
		}
		if v, ok := e.Lookup(trackedName); !ok || v != "t" {
			t.Errorf("Lookup = %q, %v", v, ok)
		}
		e.Names()
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(testDir(t), "testlog")
	cmd := exec.Command(self, "-test.run=^TestEnv_TC_OUT_ENV_UNTRACKED$", "-test.testlogfile="+log)
	cmd.Env = append(os.Environ(), untrackedChild+"=1", untrackedName+"=u", trackedName+"=t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("子 = %v\n%s", err, out)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := "\n" + string(b) + "\n"
	if !strings.Contains(lines, "\ngetenv "+trackedName+"\n") {
		t.Errorf("Lookup の名前が 記録に無い (この確かめが働いていない):%s", lines)
	}
	if strings.Contains(lines, "\ngetenv "+untrackedName+"\n") {
		t.Errorf("LookupUntracked の名前が 記録に在る:%s", lines)
	}
}
