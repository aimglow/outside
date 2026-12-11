package outside_test

import (
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-ID (両方に共通の形): hardlink は c.txt の hard link h.txt を作る (real = os.Link、mock = SetID)。

func fileIDContract(t *testing.T, f outside.FS, hardlink func(target, link string)) outside.FileID {
	t.Helper()
	for p, body := range map[string]string{"a.txt": "a", "b.txt": "b"} {
		if err := f.WriteFile(p, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Symlink("a.txt", "l"); err != nil {
		t.Fatal(err)
	}
	if err := f.MkdirAll("d"); err != nil {
		t.Fatal(err)
	}
	id := func(stat func(string) (outside.FileInfo, error), p string) outside.FileID {
		t.Helper()
		info, err := stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ID.Known() {
			t.Fatalf("%s の識別が 零 (この OS は識別を持つはず)", p)
		}
		return info.ID
	}
	a := id(f.Stat, "a.txt")
	if got := id(f.Stat, "l"); got != a {
		t.Errorf("symlink の Stat の識別 %v != a.txt %v", got, a)
	}
	if got := id(f.Stat, "d/../a.txt"); got != a {
		t.Errorf("相対 path の識別 %v != a.txt %v", got, a)
	}
	for _, c := range []struct {
		name string
		got  outside.FileID
	}{{"b.txt", id(f.Stat, "b.txt")}, {"l の Lstat", id(f.Lstat, "l")}, {"d", id(f.Stat, "d")}} {
		if c.got == a {
			t.Errorf("%s の識別が a.txt と同じ %v", c.name, a)
		}
	}
	if err := f.Rename("a.txt", "c.txt"); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile("c.txt", []byte("rewritten")); err != nil {
		t.Fatal(err)
	}
	if got := id(f.Stat, "c.txt"); got != a {
		t.Errorf("Rename と書き直しの後の識別 %v != 前の %v", got, a)
	}
	hardlink("c.txt", "h.txt")
	if got := id(f.Stat, "h.txt"); got != a {
		t.Errorf("hard link の識別 %v != %v", got, a)
	}
	return a
}

func TestFSID_TC_OUT_FS_ID_mock(t *testing.T) {
	f, err := outsidemock.NewFS(outsidemock.Tree{})
	if err != nil {
		t.Fatal(err)
	}
	fileIDContract(t, f, func(target, link string) {
		info, err := f.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.WriteFile(link, nil); err != nil {
			t.Fatal(err)
		}
		if err := f.SetID(link, info.ID); err != nil {
			t.Fatal(err)
		}
	})
	other, err := outsidemock.NewFS(outsidemock.Tree{"c.txt": "x"})
	if err != nil {
		t.Fatal(err)
	}
	mine, _ := f.Stat("c.txt")
	theirs, _ := other.Stat("c.txt")
	if mine.ID == theirs.ID {
		t.Errorf("別の木の file が 同じ識別 %v", mine.ID)
	}
	if err := f.SetID("d", mine.ID); err == nil {
		t.Errorf("dir への SetID が 誤りにならない")
	}
}
