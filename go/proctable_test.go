package outside_test

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// procWant は 契約の相手の process (走っている物) の 知っている値。
type procWant struct {
	pid, ppid, pgid, sid, uid int
	name, cwd                 string
}

// secretValue は 名指さない環境変数の値。戻り値にも 誤りの文にも 出てはならない。
const secretValue = "do-not-show"

// procEnv は 契約の相手が起きた時の環境変数。
var procEnv = map[string]string{"PT_FOO": "1=2", "PT_EMPTY": "", "PT_SECRET": secretValue}

// TC-OUT-PROCTABLE: 走っている process w を List で見つけ 作業 dir と 名指した環境変数を読む (real と mock で同じ)。
func procTableContract(t *testing.T, p outside.ProcTable, w procWant) outside.ProcInfo {
	t.Helper()
	list, err := p.List()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(list, func(a, b outside.ProcInfo) int { return a.PID - b.PID }) || list[0].PID <= 0 {
		t.Errorf("List が 1 以上の番号の昇順でない (先頭 %d)", list[0].PID)
	}
	i := slices.IndexFunc(list, func(x outside.ProcInfo) bool { return x.PID == w.pid })
	if i < 0 {
		t.Fatalf("List に process %d が居ない", w.pid)
	}
	got := list[i]
	if got.PPID != w.ppid || got.PGID != w.pgid || got.UID != w.uid || got.Exited || got.Start.IsZero() || got.Start.Location() != time.UTC {
		t.Errorf("process = %+v (want %+v・Exited = false・UTC の Start)", got, w)
	}
	if sid, err := got.SID.Get(); err != nil || sid != w.sid {
		t.Errorf("SID = %d, %v (want %d)", sid, err, w.sid)
	}
	if name, err := got.Name.Get(); err != nil || name != w.name {
		t.Errorf("Name = %q, %v (want %q)", name, err, w.name)
	}
	if cpu, err := got.CPU.Get(); err != nil || cpu < 0 {
		t.Errorf("CPU = %v, %v", cpu, err)
	}

	// 番号が同じでも 始まった時刻が違えば 別の process。渡した順に返る。
	other := outside.ProcID{PID: got.PID, Start: got.Start.Add(-time.Microsecond)}
	dirs, err := p.Cwds([]outside.ProcID{other, got.ProcID, other, other})
	if err != nil || len(dirs) != 4 {
		t.Fatalf("Cwds = %v, %v (want 4 件)", dirs, err)
	}
	if dir, err := dirs[1].Get(); err != nil || dir != w.cwd {
		t.Errorf("作業 dir = %q, %v (want %q)", dir, err, w.cwd)
	}
	for _, i := range []int{0, 2, 3} {
		if dir, err := dirs[i].Get(); !errors.Is(err, os.ErrProcessDone) || dir != "" {
			t.Errorf("別の process の作業 dir = %q, %v (want os.ErrProcessDone)", dir, err)
		}
	}
	if dirs, err := p.Cwds(nil); err != nil || len(dirs) != 0 {
		t.Errorf("Cwds(無し) = %v, %v", dirs, err)
	}

	env, err := p.EnvOf(got.ProcID, "PT_FOO", "PT_ABSENT", "PT_EMPTY", "PT_FOO")
	if want := map[string]string{"PT_FOO": "1=2", "PT_EMPTY": ""}; err != nil || !reflect.DeepEqual(env, want) {
		t.Errorf("EnvOf = %v, %v (want %v)", env, err, want)
	}
	if env, err := p.EnvOf(got.ProcID, "PT_ABSENT"); err != nil || env == nil || len(env) != 0 {
		t.Errorf("無い名の EnvOf = %v, %v (want 空の map)", env, err)
	}
	if env, err := p.EnvOf(other, "PT_FOO"); !errors.Is(err, os.ErrProcessDone) || env != nil {
		t.Errorf("別の process の EnvOf = %v, %v (want os.ErrProcessDone)", env, err)
	}

	// 渡し方の誤りは 1 件も読まない。
	for _, bad := range []outside.ProcID{{PID: got.PID}, {PID: 0, Start: got.Start}, {PID: -1, Start: got.Start}, {PID: 1<<32 + got.PID, Start: got.Start}} {
		if dirs, err := p.Cwds([]outside.ProcID{got.ProcID, bad}); !errors.Is(err, fs.ErrInvalid) || dirs != nil {
			t.Errorf("Cwds(%v) = %v, %v (want fs.ErrInvalid)", bad, dirs, err)
		}
		if _, err := p.EnvOf(bad, "PT_FOO"); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("EnvOf(%v) = %v (want fs.ErrInvalid)", bad, err)
		}
	}
	for _, names := range [][]string{nil, {""}, {"PT_FOO", "A=B"}, {"A\x00B"}} {
		if _, err := p.EnvOf(got.ProcID, names...); !errors.Is(err, fs.ErrInvalid) || strings.Contains(err.Error(), secretValue) {
			t.Errorf("EnvOf(%q) = %v (want fs.ErrInvalid)", names, err)
		}
	}
	return got
}

// doneContract は 終わった id の作業 dir と環境が os.ErrProcessDone になる事を確かめる。
func doneContract(t *testing.T, p outside.ProcTable, id outside.ProcID, what string) {
	t.Helper()
	dirs, err := p.Cwds([]outside.ProcID{id})
	if err != nil || len(dirs) != 1 {
		t.Fatalf("%s の Cwds = %v, %v", what, dirs, err)
	}
	if _, err := dirs[0].Get(); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("%s の作業 dir = %v (want os.ErrProcessDone)", what, err)
	}
	if _, err := p.EnvOf(id, "PT_FOO"); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("%s の EnvOf = %v (want os.ErrProcessDone)", what, err)
	}
}

func TestReading_TC_OUT_PROCTABLE(t *testing.T) {
	boom := errors.New("boom")
	if v, err := outside.ReadOK(0).Get(); v != 0 || err != nil {
		t.Errorf("ReadOK(0) = %v, %v", v, err)
	}
	if _, err := outside.ReadFailed[int](boom).Get(); !errors.Is(err, boom) {
		t.Errorf("ReadFailed = %v", err)
	}
	for what, r := range map[string]outside.Reading[int]{"zero 値": {}, "訳が nil": outside.ReadFailed[int](nil)} {
		if _, err := r.Get(); err == nil {
			t.Errorf("%s の Get が 誤りでない", what)
		}
	}
}

func TestProcTable_TC_OUT_PROCTABLE_Mock(t *testing.T) {
	start := time.Date(2026, 12, 25, 0, 0, 0, 5000, time.UTC)
	entry := func(pid int) outsidemock.ProcEntry {
		return outsidemock.ProcEntry{
			ProcInfo: outside.ProcInfo{
				ProcID: outside.ProcID{PID: pid, Start: start}, PPID: 10, PGID: 20, UID: 501,
				SID: outside.ReadOK(30), CPU: outside.ReadOK(time.Second), Name: outside.ReadOK("worker"),
			},
			Cwd: outside.ReadOK("/virtual/work"), Env: procEnv,
		}
	}
	want := procWant{pid: 40, ppid: 10, pgid: 20, sid: 30, uid: 501, name: "worker", cwd: "/virtual/work"}
	p := outsidemock.NewProcTable(entry(41), entry(40))
	got := procTableContract(t, p, want)
	for _, c := range p.Calls() {
		if strings.Contains(strings.Join(c.Args, " "), secretValue) {
			t.Errorf("記録に値が残る: %v", c)
		}
	}

	// 終わったが 待たれていない → 居ない。
	z := entry(40)
	z.Exited = true
	p.SetProcs(z)
	list, err := p.List()
	if err != nil || len(list) != 1 || !list[0].Exited {
		t.Fatalf("zombie の List = %+v, %v", list, err)
	}
	if _, err := list[0].SID.Get(); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("zombie の SID = %v", err)
	}
	if _, err := list[0].CPU.Get(); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("zombie の CPU = %v", err)
	}
	doneContract(t, p, got.ProcID, "zombie")

	// 読みと読みの間に 番号が別の process に渡る。
	p = outsidemock.NewProcTable(entry(40))
	p.OnRead(func(n int) {
		if n == 2 {
			reused := entry(40)
			reused.Start = start.Add(time.Hour)
			p.SetProcs(reused)
		}
	})
	if list, err := p.List(); err != nil || !list[0].Start.Equal(start) {
		t.Fatalf("1 回目の List = %+v, %v", list, err)
	}
	doneContract(t, p, got.ProcID, "番号が使い回された後")

	// 決めた誤り。
	hidden, denied, undeclared := entry(1), entry(2), outsidemock.ProcEntry{ProcInfo: outside.ProcInfo{ProcID: outside.ProcID{PID: 3, Start: start}}}
	hidden.EnvErr, denied.EnvErr = outside.ErrEnvHidden, fs.ErrPermission
	p = outsidemock.NewProcTable(hidden, denied, undeclared)
	if _, err := p.EnvOf(hidden.ProcID, "PT_FOO"); !errors.Is(err, outside.ErrEnvHidden) {
		t.Errorf("見せない process の EnvOf = %v", err)
	}
	if _, err := p.EnvOf(denied.ProcID, "PT_FOO"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("権限の無い process の EnvOf = %v", err)
	}
	if _, err := p.EnvOf(undeclared.ProcID, "PT_FOO"); err == nil || errors.Is(err, os.ErrProcessDone) {
		t.Errorf("Env を宣言していない EnvOf = %v", err)
	}
	if dirs, err := p.Cwds([]outside.ProcID{undeclared.ProcID}); err != nil {
		t.Error(err)
	} else if _, err := dirs[0].Get(); err == nil {
		t.Error("Cwd を宣言していないのに 読めた")
	}
	boom := errors.New("boom")
	p.SetListErr(boom)
	if list, err := p.List(); !errors.Is(err, boom) || list != nil {
		t.Errorf("SetListErr の List = %v, %v", list, err)
	}
	p.SetListErr(nil)
	if _, err := p.List(); err != nil {
		t.Errorf("誤りを戻した List = %v", err)
	}

	// 有り得ない宣言は 誤り。
	noStart := entry(5)
	noStart.Start = time.Time{}
	for what, entries := range map[string][]outsidemock.ProcEntry{"無し": nil, "同じ番号": {entry(5), entry(5)}, "Start が無い": {noStart}, "番号 0": {entry(0)}} {
		if list, err := outsidemock.NewProcTable(entries...).List(); err == nil {
			t.Errorf("宣言が %s の List = %v (want 誤り)", what, list)
		}
	}
}
