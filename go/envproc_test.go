package outside_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-ENV-SET: Set は 以後の Lookup に効き Unset は外す。使えない名前と値は 誤りで 前の値のまま。real と mock に同じ契約を掛ける。
const envSetName = "OUTSIDE_TEST_ENV_SET"

func envSetContract(t *testing.T, e outside.Env) {
	t.Helper()
	if err := e.Set(envSetName, "one"); err != nil {
		t.Fatalf("Set = %v", err)
	}
	if v, ok := e.Lookup(envSetName); !ok || v != "one" {
		t.Errorf("Set の後の Lookup = %q, %v", v, ok)
	}
	if !slices.Contains(e.Names(), envSetName) {
		t.Error("Set の後の Names に 名前が無い")
	}
	if err := e.Set(envSetName, ""); err != nil {
		t.Fatalf("空の値の Set = %v", err)
	}
	if v, ok := e.Lookup(envSetName); !ok || v != "" {
		t.Errorf("空の値の Set の後の Lookup = %q, %v (want 在る 空)", v, ok)
	}
	if err := e.Set(envSetName, "two"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ name, value string }{
		{"", "x"}, {"A=B", "x"}, {"A\x00B", "x"}, {envSetName, "x\x00y"},
	} {
		if err := e.Set(bad.name, bad.value); err == nil {
			t.Errorf("Set(%q, %q) が通った", bad.name, bad.value)
		} else if bad.value != "x" && strings.Contains(err.Error(), bad.value) {
			t.Errorf("誤りの文に 値が載った: %v", err)
		}
	}
	if v, ok := e.Lookup(envSetName); !ok || v != "two" {
		t.Errorf("誤りの Set の後の Lookup = %q, %v (want 前の値 two)", v, ok)
	}
	for _, bad := range []string{"", "A=B", "A\x00B"} {
		if err := e.Unset(bad); err == nil {
			t.Errorf("Unset(%q) が通った", bad)
		}
	}
	if err := e.Unset(envSetName); err != nil {
		t.Fatalf("Unset = %v", err)
	}
	if v, ok := e.Lookup(envSetName); ok || v != "" {
		t.Errorf("Unset の後の Lookup = %q, %v (want 無い)", v, ok)
	}
	if slices.Contains(e.Names(), envSetName) {
		t.Error("Unset の後の Names に 名前が残る")
	}
	if err := e.Unset(envSetName); err != nil {
		t.Errorf("無い名前の Unset = %v (want 誤り無し)", err)
	}
}

func TestContract_TC_OUT_ENV_SET(t *testing.T) {
	t.Run("real", func(t *testing.T) {
		// test が自分で決めた名前だけを触る。t.Setenv が 終わりに元へ戻す。
		t.Setenv(envSetName, "before")
		envSetContract(t, outside.NewEnv())
	})
	t.Run("real の子は Set の値を受ける", func(t *testing.T) {
		t.Setenv(envSetName, "before")
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		e := outside.NewEnv()
		p := outside.NewProc(map[string]string{"helper": self})
		run := func() string {
			t.Helper()
			res, err := p.Run(context.Background(), outside.Cmd{Name: "helper", Args: []string{"outside-helper", "getenv", envSetName}})
			if err != nil || res.ExitCode != 0 {
				t.Fatalf("Run = %+v, %v", res, err)
			}
			return string(res.Stdout)
		}
		if err := e.Set(envSetName, "after"); err != nil {
			t.Fatal(err)
		}
		if got := run(); got != "set:after" {
			t.Errorf("Set の後の子 = %q (want set:after)", got)
		}
		if err := e.Unset(envSetName); err != nil {
			t.Fatal(err)
		}
		if got := run(); got != "unset" {
			t.Errorf("Unset の後の子 = %q (want unset)", got)
		}
	})
	t.Run("mock", func(t *testing.T) {
		if _, ok := os.LookupEnv(envSetName); ok {
			t.Skipf("機体に %s が在る (mock が変えていない事を確かめられない)", envSetName)
		}
		e := outsidemock.NewEnv(map[string]string{envSetName: "before"})
		envSetContract(t, e)
		if err := e.Set(envSetName, "kept"); err != nil {
			t.Fatal(err)
		}
		if _, ok := os.LookupEnv(envSetName); ok {
			t.Error("mock の Set が 機体の環境変数を変えた")
		}
		for _, c := range outsidemock.CallsOf(e.Calls(), "Set") {
			for _, a := range c.Args {
				if a == "kept" {
					t.Error("mock の記録に Set の値が載った")
				}
			}
		}
	})
}

// TC-OUT-ENV-SET (RunTool): 宣言に無い名前の Set・Unset は ErrUndeclaredEnv で 置かない・外さない。
func TestRunTool_TC_OUT_ENV_SET_Declared(t *testing.T) {
	w := newWorld(t, "repo")
	decl := outside.Decl{Env: []string{"ALLOWED", "ABSENT"}}
	err := outside.RunToolWith(decl, w.base(), func(s outside.Set) error {
		if got := s.Env.Names(); !slices.Equal(got, []string{"ALLOWED"}) {
			t.Errorf("Names = %v (want 宣言に在り 今 在る ALLOWED だけ)", got)
		}
		if v, ok := s.Env.LookupUntracked("ALLOWED"); !ok || v == "" {
			t.Errorf("宣言に在る名前の LookupUntracked = %q, %v", v, ok)
		}
		if v, ok := s.Env.LookupUntracked("OTHER"); ok || v != "" {
			t.Errorf("宣言に無い名前の LookupUntracked = %q, %v (want 無い)", v, ok)
		}
		if err := s.Env.Set("ALLOWED", "changed"); err != nil {
			t.Errorf("宣言に在る名前の Set = %v", err)
		}
		if err := s.Env.Set("OTHER", "changed"); !errors.Is(err, outside.ErrUndeclaredEnv) {
			t.Errorf("宣言に無い名前の Set = %v (want ErrUndeclaredEnv)", err)
		}
		if err := s.Env.Unset("OTHER"); !errors.Is(err, outside.ErrUndeclaredEnv) {
			t.Errorf("宣言に無い名前の Unset = %v (want ErrUndeclaredEnv)", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := w.env.Lookup("ALLOWED"); v != "changed" {
		t.Errorf("宣言に在る名前が置かれていない: %q", v)
	}
	if v, ok := w.env.Lookup("OTHER"); !ok || v != "hidden" {
		t.Errorf("宣言に無い名前が変わった: %q, %v", v, ok)
	}
}

// errWriter は 必ず誤りを返す writer。
type errWriter struct{}

var errWrite = errors.New("書けない writer")

func (errWriter) Write([]byte) (int, error) { return 0, errWrite }

// TC-OUT-PROC-STREAM: writer へ 子の出力が流れ Result は 空。誤りの writer は Run の誤り。Stdout と StdoutLimit の組は 子を起こさず誤り。
// mark は 起こされたら 印を残す helper の引数。started は その印が在るかを返す。
func procStreamContract(t *testing.T, p outside.Proc, mark string, started func() bool) {
	t.Helper()
	ctx := context.Background()
	args := func(a ...string) []string { return append([]string{"outside-helper"}, a...) }

	var out, errb bytes.Buffer
	res, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: args("both", "out-text", "err-text", "3"), Stdout: &out, Stderr: &errb})
	if err != nil || res.ExitCode != 3 {
		t.Errorf("both = %+v, %v", res, err)
	}
	if out.String() != "out-text" || errb.String() != "err-text" {
		t.Errorf("writer の中身 = %q / %q", out.String(), errb.String())
	}
	if len(res.Stdout) != 0 || len(res.Stderr) != 0 {
		t.Errorf("writer を渡したのに Result に出力が在る: %q / %q", res.Stdout, res.Stderr)
	}

	// Stderr だけ流す: Stdout は Result に残る。
	errb.Reset()
	res, err = p.Run(ctx, outside.Cmd{Name: "helper", Args: args("both", "o", "e", "0"), Stderr: &errb})
	if err != nil || string(res.Stdout) != "o" || len(res.Stderr) != 0 || errb.String() != "e" {
		t.Errorf("Stderr だけ = %+v (writer %q), %v", res, errb.String(), err)
	}

	// 同じ writer を両方に渡す。
	var both bytes.Buffer
	if _, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: args("both", "A", "B", "0"), Stdout: &both, Stderr: &both}); err != nil {
		t.Errorf("同じ writer = %v", err)
	}
	if got := both.String(); len(got) != 2 || !strings.Contains(got, "A") || !strings.Contains(got, "B") {
		t.Errorf("同じ writer の中身 = %q", got)
	}

	// 読みながら待つ: pipe の buffer より大きい出力を io.Pipe の先で読み切る。
	const n = 1 << 20
	pr, pw := io.Pipe()
	var got int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		got, _ = io.Copy(io.Discard, pr)
	}()
	res, err = p.Run(ctx, outside.Cmd{Name: "helper", Args: args("bytes", "1048576", "0"), Stdout: pw})
	_ = pw.Close()
	wg.Wait()
	if err != nil || res.ExitCode != 0 || got != n || len(res.Stdout) != 0 {
		t.Errorf("pipe = exit %d, %v, 読んだ %d (want %d), Result.Stdout %d bytes (want 0)", res.ExitCode, err, got, n, len(res.Stdout))
	}

	// 誤りの writer は Run の誤り。
	if _, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: args("echo", "x"), Stdout: errWriter{}}); err == nil {
		t.Error("誤りの writer で Run が誤り無し")
	}

	// Stdout と StdoutLimit の組は 子を起こさない。
	if _, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: args("mark", mark), Stdout: &out, StdoutLimit: 4}); err == nil {
		t.Error("Stdout と StdoutLimit の組が通った")
	}
	if started() {
		t.Error("Stdout と StdoutLimit の組で 子が起きた")
	}
	// 陽性対照: 組でなければ 同じ子は起きて 印を残す (印で 起きた事が判る)。
	if _, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: args("mark", mark), Stdout: &out}); err != nil {
		t.Errorf("mark = %v", err)
	}
	if !started() {
		t.Error("mark の子が起きても 印が見えない (この確かめが 効いていない)")
	}
}

func TestContract_TC_OUT_PROC_STREAM(t *testing.T) {
	t.Run("real", func(t *testing.T) {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		// 印は test が作った dir の中にだけ置く。
		mark := filepath.Join(testDir(t), "started")
		procStreamContract(t, outside.NewProc(map[string]string{"helper": self}), mark, func() bool {
			_, err := os.Stat(mark)
			return err == nil
		})
	})
	t.Run("mock", func(t *testing.T) {
		var mu sync.Mutex
		marked := false
		p := outsidemock.NewProc(nil).WithFunc("helper", func(_ context.Context, c outside.Cmd) (outside.Result, error) {
			switch c.Args[1] {
			case "mark":
				mu.Lock()
				marked = true
				mu.Unlock()
				return outside.Result{}, nil
			case "both":
				code := 0
				if c.Args[4] == "3" {
					code = 3
				}
				return outside.Result{Stdout: []byte(c.Args[2]), Stderr: []byte(c.Args[3]), ExitCode: code}, nil
			case "bytes":
				return outside.Result{Stdout: bytes.Repeat([]byte("x"), 1<<20)}, nil
			case "echo":
				return outside.Result{Stdout: []byte(strings.Join(c.Args[2:], " "))}, nil
			}
			return outside.Result{ExitCode: 64}, nil
		})
		procStreamContract(t, p, "mark", func() bool { mu.Lock(); defer mu.Unlock(); return marked })
		if cmds := p.Cmds(); len(cmds) == 0 || cmds[0].Stdout == nil || cmds[0].Stderr == nil {
			t.Error("Cmds() に Stdout・Stderr の writer が残らない")
		}
	})
}
