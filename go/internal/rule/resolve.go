package rule

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// MaxLinkHops は 1 つの path を解く間に辿る symlink の上限 (超えたら 循環とみなし 誤り)。
const MaxLinkHops = 40

// Resolve は 整えた相対 path c の symlink を 根の中で 前から 1 つずつ解き symlink を含まない path を返す (.. は 解いた後の親へ戻る)。
// followLast が false なら 最後の名前は辿らない。readlink は 解いた path が symlink なら target を返す (無い名前は symlink でない = そのまま残る)。
// dirs は 名前を引いた dir (どれか 1 つの中身が失われると c に着けなくなる dir の全て)。根 "." を必ず含む。
func Resolve(c string, followLast bool, readlink func(p string) (target string, isLink bool, err error)) (resolved string, dirs []string, err error) {
	cur, rest, hops := ".", strings.Split(c, "/"), 0
	dirs = []string{"."}
	for len(rest) > 0 {
		name := rest[0]
		rest = rest[1:]
		switch name {
		case "", ".":
			continue
		case "..":
			if cur == "." {
				return "", nil, fmt.Errorf("%w: %s の symlink が 根の外を指す", ErrOutsideRoot, c)
			}
			cur = path.Dir(cur)
			continue
		}
		if !slices.Contains(dirs, cur) {
			dirs = append(dirs, cur)
		}
		next := path.Join(cur, name)
		if len(rest) == 0 && !followLast {
			return next, dirs, nil
		}
		target, isLink, err := readlink(next)
		if err != nil {
			return "", nil, err
		}
		if !isLink {
			cur = next
			continue
		}
		if hops++; hops > MaxLinkHops {
			return "", nil, fmt.Errorf("%s: %w", c, errors.New("symlink の辿りが上限を超えた (循環)"))
		}
		if strings.HasPrefix(target, "/") {
			return "", nil, fmt.Errorf("%w: symlink %s が 根の外 %s を指す", ErrOutsideRoot, next, target)
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return cur, dirs, nil
}
