// Package rule は real と mock が共に使う path の決めを持つ。外は触らない。
package rule

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// ErrOutsideRoot は 根の外を指す path を表す。
var ErrOutsideRoot = errors.New("outside: 根の外の path")

// CleanRel は 根からの相対 path を整える。絶対 path と 根の外へ出る path は 誤り。
func CleanRel(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("%w: 空の path", ErrOutsideRoot)
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return "", fmt.Errorf("%w: %s", ErrOutsideRoot, p)
	}
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("%w: %s", ErrOutsideRoot, p)
	}
	return c, nil
}

// WorkdirName は 作業場の名前を確かめる。区切りを含む名前と . と .. は 誤り。
func WorkdirName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("outside: 作業場の名前が使えない: %q", name)
	}
	return nil
}

// EnvName は 環境変数の名前を確かめる。空・= か NUL を含む名前は 誤り (誤りの文に 名前を載せない)。
func EnvName(name string) error {
	if name == "" {
		return errors.New("outside: 環境変数の名前が空")
	}
	if strings.ContainsAny(name, "=\x00") {
		return errors.New("outside: 環境変数の名前が = か NUL を含む")
	}
	return nil
}

// EnvNames は 環境 (NAME=値 の並び) に在る名前を 重ねずに 名前の順で返す。
// = の無い物と 名前として使えない物 (windows の =C: 等) は 載せない (Lookup で引けない)。
func EnvNames(environ []string) []string {
	names := make([]string, 0, len(environ))
	for _, kv := range environ {
		if name, _, ok := strings.Cut(kv, "="); ok && EnvName(name) == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// EnvValue は 環境変数の値を確かめる。NUL を含む値は 誤り (誤りの文に 値を載せない)。
func EnvValue(value string) error {
	if strings.Contains(value, "\x00") {
		return errors.New("outside: 環境変数の値が NUL を含む")
	}
	return nil
}

// Within は 整えた相対 path p が dir そのものか その下に在るかを返す。dir が "." なら 全て。
func Within(p, dir string) bool {
	return dir == "." || p == dir || strings.HasPrefix(p, dir+"/")
}
