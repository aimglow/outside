//go:build unix

package outside_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-ID (real): hard link は os.Link (test が作った dir の中だけ)。同じ根の 2 つ目の FS とも比べる。
func TestFSID_TC_OUT_FS_ID_real(t *testing.T) {
	dir := testDir(t)
	f, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := fileIDContract(t, f, func(target, link string) {
		if err := os.Link(filepath.Join(dir, target), filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	})
	g, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := g.Stat("c.txt"); err != nil || info.ID != a {
		t.Errorf("2 つ目の FS の識別 = %v, %v (want %v)", info.ID, err, a)
	}
}
