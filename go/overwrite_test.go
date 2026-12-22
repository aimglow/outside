package outside_test

import (
	"errors"
	"io/fs"
	"math"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-FS-OVERWRITE (real と mock に共通の契約)。f は 空の根から始まる。
func overwriteContract(t *testing.T, f outside.FS) {
	t.Helper()
	const p, start = "d/f.txt", "0123456789"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.WriteFile(p, []byte(start)))
	must(f.Symlink("f.txt", "d/link"))
	before, err := f.Stat(p)
	must(err)
	check := func(what, want string) {
		t.Helper()
		got, err := f.ReadFile(p)
		if err != nil || string(got) != want {
			t.Errorf("%s の後の中身 = %q, %v (want %q)", what, got, err, want)
		}
		info, err := f.Stat(p)
		if err != nil || info.Size != before.Size || info.ID != before.ID || info.Mode != before.Mode {
			t.Errorf("%s の後の Stat = %+v, %v (want Size・ID・Mode が前の %+v と同じ)", what, info, err, before)
		}
	}
	for _, c := range []struct {
		name, path string
		off        int64
		data, want string
	}{
		{"途中", p, 3, "abc", "012abc6789"},
		{"先頭", p, 0, "X", "X12abc6789"},
		{"末尾ちょうど", p, 8, "YZ", "X12abc67YZ"},
		{"symlink 越し", "d/link", 1, "--", "X--abc67YZ"},
		{"全体", p, 0, start, start},
		{"空の data (先頭)", p, 0, "", start},
		{"空の data (off = 長さ)", p, 10, "", start},
	} {
		if err := f.OverwriteAt(c.path, c.off, []byte(c.data)); err != nil {
			t.Errorf("%s の OverwriteAt = %v", c.name, err)
		}
		check(c.name, c.want)
	}
	for _, c := range []struct {
		name string
		off  int64
		data string
	}{
		{"off が負", -1, "a"}, {"空の data で off が負", -1, ""}, {"末尾を 1 byte 越える", 9, "ab"}, {"off = 長さ", 10, "a"},
		{"off が長さを越える", 11, "a"}, {"空の data で off が長さを越える", 11, ""}, {"off が int64 の上限", math.MaxInt64, "a"}, {"file より長い data", 0, start + "!"},
	} {
		if err := f.OverwriteAt(p, c.off, []byte(c.data)); err == nil {
			t.Errorf("%s の OverwriteAt が 誤りを返さない", c.name)
		}
		check(c.name, start)
	}
	// 無い path は 作らない (親の dir も)。空の data でも同じ。
	for _, data := range []string{"a", ""} {
		for _, no := range []string{"d/no.txt", "nodir/no.txt"} {
			if err := f.OverwriteAt(no, 0, []byte(data)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("OverwriteAt(%s, %q) = %v (want fs.ErrNotExist)", no, data, err)
			}
		}
	}
	for _, no := range []string{"d/no.txt", "nodir"} {
		if _, err := f.Lstat(no); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("無い path への OverwriteAt の後に %s が在る (%v)", no, err)
		}
	}
	for _, dir := range []string{"d", "."} {
		if err := f.OverwriteAt(dir, 0, nil); err == nil {
			t.Errorf("dir %q への OverwriteAt が 誤りを返さない", dir)
		}
	}
	for _, out := range []string{"..", "../x", "a/../../x", "/x", ""} {
		if err := f.OverwriteAt(out, 0, []byte("a")); !errors.Is(err, outside.ErrOutsideRoot) {
			t.Errorf("OverwriteAt(%q) = %v (want ErrOutsideRoot)", out, err)
		}
	}
	check("誤りの組の全部", start)
}

func TestFSOverwrite_TC_OUT_FS_OVERWRITE(t *testing.T) {
	t.Run("real", func(t *testing.T) {
		f, err := outside.NewFS(testDir(t))
		if err != nil {
			t.Fatal(err)
		}
		overwriteContract(t, f)
	})
	t.Run("mock", func(t *testing.T) {
		f, err := outsidemock.NewFS(nil)
		if err != nil {
			t.Fatal(err)
		}
		overwriteContract(t, f)
	})
	t.Run("mock の ModTime と記録", func(t *testing.T) {
		clk := outsidemock.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		f, err := outsidemock.NewFS(nil)
		if err != nil {
			t.Fatal(err)
		}
		f.WithClock(clk)
		if err := f.WriteFile("a", []byte("abc")); err != nil {
			t.Fatal(err)
		}
		wrote := clk.Now()
		clk.Advance(time.Hour)
		for _, c := range []struct {
			data string
			want time.Time
		}{{"", wrote}, {"X", wrote.Add(time.Hour)}} {
			if err := f.OverwriteAt("a", 1, []byte(c.data)); err != nil {
				t.Fatal(err)
			}
			if info, err := f.Stat("a"); err != nil || !info.ModTime.Equal(c.want) {
				t.Errorf("OverwriteAt(%q) の後の ModTime = %v, %v (want %v)", c.data, info.ModTime, err, c.want)
			}
		}
		n := 0
		for _, call := range f.Calls() {
			if call.Method == "OverwriteAt" && len(call.Args) == 2 && call.Args[0] == "a" && call.Args[1] == "1" {
				n++
			}
		}
		if n != 2 {
			t.Errorf("OverwriteAt の記録 = %d 件 (want 2。%+v)", n, f.Calls())
		}
	})
}
