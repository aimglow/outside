package rule

import (
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
)

// TC-OUT-PROCTABLE (並びの読み方)。
func TestProcArgsEnv_TC_OUT_PROCTABLE(t *testing.T) {
	build := func(argc int, path, rest string) []byte {
		b := binary.LittleEndian.AppendUint32(nil, uint32(int32(argc)))
		b = append(b, path...)
		b = append(b, make([]byte, 8-len(path)%8)...)
		return append(b, rest...)
	}
	const tail = "\x00\x00\x00ptr=0x1\x00A=kernel\x00"
	names := []string{"A", "B", "N"}
	for _, c := range []struct {
		what  string
		b     []byte
		want  map[string]string
		shown bool
		bad   bool
	}{
		{"普通", build(2, "/bin/x", "x\x00y\x00A=1\x00OTHER=secret\x00B=\x00"+tail), map[string]string{"A": "1", "B": ""}, true, false},
		{"path の長さが 8 の倍数の手前", build(1, "/bin/xy", "x\x00A=1\x00"+tail), map[string]string{"A": "1"}, true, false},
		{"path の長さが 8 の倍数", build(1, "/bin/xyz", "x\x00A=1\x00"+tail), map[string]string{"A": "1"}, true, false},
		{"空の引数", build(3, "/bin/x", "\x00\x00z\x00A=1\x00"+tail), map[string]string{"A": "1"}, true, false},
		{"引数が A= の形", build(2, "/bin/x", "x\x00A=arg\x00B=1\x00"+tail), map[string]string{"B": "1"}, true, false},
		{"同じ名は 先の物", build(1, "/bin/x", "x\x00A=1\x00A=2\x00"+tail), map[string]string{"A": "1"}, true, false},
		{"値に =", build(1, "/bin/x", "x\x00A=b=c\x00N\x00"+tail), map[string]string{"A": "b=c"}, true, false},
		{"環境が 0 件", build(1, "/bin/x", "x\x00"+tail), map[string]string{}, true, false},
		{"引数が無い", build(0, "/bin/x", "A=1\x00"+tail), map[string]string{"A": "1"}, true, false},
		{"見せない", build(2, "/bin/x", "x\x00y\x00"), nil, false, false},
		{"見せない (NUL だけ残る)", build(2, "/bin/x", "x\x00y\x00\x00\x00"), nil, false, false},
		{"短い", []byte{1, 0}, nil, false, true},
		{"path が終わらない", append([]byte{1, 0, 0, 0}, "/bin/x"...), nil, false, true},
		{"引数が足りない", build(3, "/bin/x", "x\x00y\x00"), nil, false, true},
		{"負の数", build(-1, "/bin/x", "x\x00"), nil, false, true},
		{"埋めに NUL でない物", append([]byte{1, 0, 0, 0}, "/bin/x\x00q"+"x\x00A=1\x00\x00"...), nil, false, true},
		{"環境が途中で切れる", build(1, "/bin/x", "x\x00OTHER=secret\x00A=sec"), nil, false, true},
	} {
		got, shown, err := ProcArgsEnv(c.b, names)
		if (err != nil) != c.bad || shown != c.shown || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %v, %v, %v (want %v, %v, 誤り %v)", c.what, got, shown, err, c.want, c.shown, c.bad)
		}
		if err != nil && strings.Contains(err.Error(), "sec") {
			t.Errorf("%s の誤りに 値が出る: %v", c.what, err)
		}
	}
}
