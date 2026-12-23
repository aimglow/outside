package outside_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// evalLinks は 両方の test が使う symlink の表 (root の下の link → target。@ は root)。
var evalLinks = map[string]string{
	"abs": "@/real/dir", "rel": "real/dir", "chain": "abs", "real/up": "../other",
	"dangling": "@/none", "loop1": "loop2", "loop2": "loop1",
}

// TC-OUT-SYSINFO-EVALSYMLINKS (real と mock に共通の契約)。root は symlink を含まない絶対 path で 下に real/dir/f と other と evalLinks が在る。
func evalSymlinksContract(t *testing.T, s outside.SysInfo, root string) {
	t.Helper()
	for in, want := range map[string]string{
		"": "", "/real/dir/f": "/real/dir/f", "/abs": "/real/dir", "/abs/f": "/real/dir/f", "/rel/f": "/real/dir/f",
		"/chain/f": "/real/dir/f", "/real/up": "/other", "/abs/../up": "/other", "/abs/./f": "/real/dir/f",
	} {
		if got, err := s.EvalSymlinks(root + in); err != nil || got != root+want {
			t.Errorf("EvalSymlinks(<root>%s) = %q, %v (want %q)", in, got, err, root+want)
		}
	}
	for _, c := range []struct {
		path             string
		missing, invalid bool
	}{
		{root + "/none", true, false}, {root + "/none/x", true, false}, {root + "/dangling", true, false},
		{root + "/loop1", false, false}, {"real/dir", false, true}, {"", false, true},
	} {
		got, err := s.EvalSymlinks(c.path)
		if err == nil || got != "" || errors.Is(err, fs.ErrNotExist) != c.missing || errors.Is(err, fs.ErrInvalid) != c.invalid {
			t.Errorf("EvalSymlinks(%q) = %q, %v (want 誤り: 無い = %v・渡し方の誤り = %v)", c.path, got, err, c.missing, c.invalid)
		}
	}
}

func TestEvalSymlinks_TC_OUT_SYSINFO_EVALSYMLINKS_real(t *testing.T) {
	root, err := filepath.EvalSymlinks(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "real", "dir"), 0o755))
	must(os.Mkdir(filepath.Join(root, "other"), 0o755))
	must(os.WriteFile(filepath.Join(root, "real", "dir", "f"), nil, 0o644))
	for link, target := range evalLinks {
		must(os.Symlink(atRoot(target, root), filepath.Join(root, link)))
	}
	evalSymlinksContract(t, outside.NewSysInfo(), root)
}

// atRoot は target の先頭の @ を root に置き換える。
func atRoot(target, root string) string {
	if target[0] == '@' {
		return root + target[1:]
	}
	return target
}

func TestEvalSymlinks_TC_OUT_SYSINFO_EVALSYMLINKS_mock(t *testing.T) {
	links := map[string]string{}
	for link, target := range evalLinks {
		links["/r/"+link] = atRoot(target, "/r")
	}
	s := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Links: links, MissingPaths: []string{"/r/none"}})
	evalSymlinksContract(t, s, "/r")
	if got, err := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Links: map[string]string{}}).EvalSymlinks("/any/path"); err != nil || got != "/any/path" {
		t.Errorf("表に無い path = %q, %v (want そのまま)", got, err)
	}
	for what, links := range map[string]map[string]string{
		"渡していない表": nil, "相対の key": {"a": "/b"}, "整っていない key": {"/a/": "/b"}, "途中に link を含む key": {"/a": "/b", "/a/c": "/d"},
	} {
		if got, err := outsidemock.NewSysInfo(outsidemock.SysInfoValues{Links: links}).EvalSymlinks("/x"); err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
			t.Errorf("%s の EvalSymlinks = %q, %v (want 宣言の誤り)", what, got, err)
		}
	}
}
