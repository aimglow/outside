package outsidemock

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/aimglow/outside/go/internal/rule"
)

// EvalSymlinks は SysInfoValues の Links と MissingPaths で解く (disk を見ない)。誤りの組は real と同じ。
func (s *SysInfo) EvalSymlinks(p string) (string, error) {
	s.record("EvalSymlinks", p)
	if !path.IsAbs(p) {
		return "", fmt.Errorf("outsidemock: %q は 絶対 path でない: %w", p, fs.ErrInvalid)
	}
	if s.v.Links == nil {
		return "", errors.New("outsidemock: symlink の表 (Links) が宣言されていない")
	}
	for link := range s.v.Links {
		if !path.IsAbs(link) || path.Clean(link) != link || link == "/" {
			return "", fmt.Errorf("outsidemock: Links の宣言が誤り: %q は 整えた絶対 path でない", link)
		}
		for dir := path.Dir(link); dir != "/"; dir = path.Dir(dir) {
			if _, ok := s.v.Links[dir]; ok {
				return "", fmt.Errorf("outsidemock: Links の宣言が誤り: %s の途中の %s も link (解いた先の path で書く)", link, dir)
			}
		}
	}
	out, err := s.evalSymlinks(p)
	if err != nil {
		return "", &fs.PathError{Op: "evalsymlinks", Path: p, Err: err}
	}
	return out, nil
}

// evalSymlinks は p の名前を 前から 1 つずつ解く (.. は 解いた後の親へ戻る)。
func (s *SysInfo) evalSymlinks(p string) (string, error) {
	cur, rest, hops := "/", strings.Split(p, "/"), 0
	for len(rest) > 0 {
		cur, rest = path.Join(cur, rest[0]), rest[1:]
		if slices.Contains(s.v.MissingPaths, cur) {
			return "", fs.ErrNotExist
		}
		target, ok := s.v.Links[cur]
		if !ok {
			continue
		}
		if hops++; hops > rule.MaxLinkHops {
			return "", errors.New("symlink の辿りが上限を超えた (循環)")
		}
		cur = path.Dir(cur)
		if path.IsAbs(target) {
			cur = "/"
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return cur, nil
}
