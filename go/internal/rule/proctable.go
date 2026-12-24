package rule

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// CheckProcID は pid と start が process 1 つを指すかを確かめる (real と mock で同じ)。誤りは fs.ErrInvalid に当たる。
func CheckProcID(pid int, start time.Time) error {
	if err := CheckPid(pid); err != nil {
		return err
	}
	if start.IsZero() {
		return fmt.Errorf("outside: process %d の始まった時刻が無い (番号だけでは 同じ process と言えない): %w", pid, fs.ErrInvalid)
	}
	return nil
}

// CheckEnvNames は names が 読む環境変数の名として正しいかを確かめる (real と mock で同じ)。誤りは fs.ErrInvalid に当たる。
func CheckEnvNames(names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("outside: 読む環境変数の名が無い: %w", fs.ErrInvalid)
	}
	for _, n := range names {
		if n == "" || strings.ContainsAny(n, "=\x00") {
			return fmt.Errorf("outside: 環境変数の名が 空か = か NUL を含む: %w", fs.ErrInvalid)
		}
	}
	return nil
}

var errProcArgs = errors.New("outside: process の引数と環境の並びが 知っている形でない")

// ProcArgsEnv は darwin の kern.procargs2 の並び b から names の環境変数だけを抜く。
// 並び = argc (4 byte)・実行 file の path (NUL で終わり 8 byte の境目まで NUL で埋まる)・argc 個の引数・環境変数・空の文字・kernel が足した文字列。
// 環境を見せない process では 引数の後に 何も無い ∴ shown = false (環境が 0 件の process でも kernel の足した分は在る)。
// 誤りの文に b の中身を入れない。
func ProcArgsEnv(b []byte, names []string) (vals map[string]string, shown bool, err error) {
	if len(b) < 4 {
		return nil, false, errProcArgs
	}
	argc, r := int(int32(binary.LittleEndian.Uint32(b))), b[4:]
	end := bytes.IndexByte(r, 0)
	// 引数の始まりは 計算で決める (NUL を読み飛ばすと 空の先頭の引数を 埋めと取り違える)。
	start := (end + 8) / 8 * 8
	if argc < 0 || end < 0 || start > len(r) || !allZero(r[end:start]) {
		return nil, false, errProcArgs
	}
	r = r[start:]
	for range argc {
		i := bytes.IndexByte(r, 0)
		if i < 0 {
			return nil, false, errProcArgs
		}
		r = r[i+1:]
	}
	if allZero(r) {
		return nil, false, nil
	}
	vals = map[string]string{}
	for {
		i := bytes.IndexByte(r, 0)
		if i < 0 {
			return nil, false, errProcArgs
		}
		if i == 0 {
			return vals, true, nil
		}
		name, value, ok := bytes.Cut(r[:i], []byte("="))
		if ok && slices.Contains(names, string(name)) {
			if _, dup := vals[string(name)]; !dup { // 同じ名が 2 つ在れば 先の物 (getenv と同じ)
				vals[string(name)] = string(value)
			}
		}
		r = r[i+1:]
	}
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}
