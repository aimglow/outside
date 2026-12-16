package outside_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-STDIN-READER: StdinReader の中身は 読んだ順に 子の標準入力へ流れ EOF で閉じる。
// real は helper (この test の実行 file) が 数えた byte 数と sha256 を書く。

func init() {
	helperExtra["stdin-sum"] = func([]string) {
		h := sha256.New()
		n, err := io.Copy(h, os.Stdin)
		if err != nil {
			os.Exit(66)
		}
		fmt.Printf("%d %s", n, hex.EncodeToString(h.Sum(nil)))
	}
}

// patternReader は size byte の 決まった列 (位置の下位 8 bit) を 少しずつ返す。
type patternReader struct {
	off, size int
	err       error // size を読み終えた後に返す誤り (nil は EOF)
}

func (r *patternReader) Read(p []byte) (int, error) {
	if r.off >= r.size {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	n := min(len(p), r.size-r.off, 7000)
	for i := range n {
		p[i] = byte(r.off + i)
	}
	r.off += n
	return n, nil
}

func patternSum(size int) string {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i)
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%d %s", size, hex.EncodeToString(sum[:]))
}

// readerReturnWait は 子が読まずに終えた時 Run が戻るのを待つ上限。
const readerReturnWait = 10 * time.Second

func TestProc_TC_OUT_PROC_STDIN_READER_Real(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := outside.NewProc(map[string]string{"helper": self})
	ctx := context.Background()
	const size = 8 << 20

	res, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "stdin-sum"}, StdinReader: &patternReader{size: size}})
	if err != nil || res.ExitCode != 0 || string(res.Stdout) != patternSum(size) {
		t.Errorf("8 MiB を流した Run = %q, exit %d, %v (want %q)", res.Stdout, res.ExitCode, err, patternSum(size))
	}

	boom := errors.New("archive が途中で落ちた")
	res, err = p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "stdin-sum"}, StdinReader: &patternReader{size: 1000, err: boom}})
	if !errors.Is(err, boom) || res.ExitCode != 0 || string(res.Stdout) != patternSum(1000) {
		t.Errorf("誤りの reader の Run = %q, exit %d, %v (want %v と 子の結果)", res.Stdout, res.ExitCode, err, boom)
	}

	// 書き手が閉じない pipe: 子が読まずに終えても Run は reader を待たずに戻る。
	pr, pw := io.Pipe()
	defer pw.Close()
	go func() { _, _ = pw.Write([]byte("partial")) }()
	done := make(chan runResult, 1)
	go func() {
		res, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "exit", "4"}, StdinReader: pr})
		done <- runResult{res, err}
	}()
	select {
	case out := <-done:
		if out.err != nil || out.res.ExitCode != 4 {
			t.Errorf("読まずに終える子の Run = %+v, %v (want exit 4・誤り無し)", out.res, out.err)
		}
	case <-time.After(readerReturnWait):
		t.Fatalf("子が終えた後 %v の内に Run が戻らない (reader を待っている)", readerReturnWait)
	}
	pw.CloseWithError(errors.New("test の終わり"))

	// Stdin と一緒は 誤りで 子を起こさない。
	mark := filepath.Join(testDir(t), "mark")
	if _, err := p.Run(ctx, outside.Cmd{Name: "helper", Args: []string{"outside-helper", "mark", mark}, Stdin: []byte("x"), StdinReader: bytes.NewReader(nil)}); err == nil {
		t.Error("Stdin と StdinReader の両方を渡した Run が 誤りでない")
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("Stdin と StdinReader の両方を渡した Run が 子を起こした")
	}
	out, err := outside.NewFS(testDir(t))
	if err != nil {
		t.Fatal(err)
	}
	stdinReaderRejected(t, p, out, "helper")
}

type runResult struct {
	res outside.Result
	err error
}

func TestProc_TC_OUT_PROC_STDIN_READER_Mock(t *testing.T) {
	var got []byte
	p := outsidemock.NewProc(nil).WithFunc("tar", func(_ context.Context, c outside.Cmd) (outside.Result, error) {
		b, err := io.ReadAll(c.StdinReader)
		got = b
		return outside.Result{}, err
	})
	if _, err := p.Run(context.Background(), outside.Cmd{Name: "tar", StdinReader: bytes.NewReader([]byte("tree"))}); err != nil || string(got) != "tree" {
		t.Errorf("mock の関数が読んだ = %q, %v", got, err)
	}
	if _, err := p.Run(context.Background(), outside.Cmd{Name: "tar", Stdin: []byte("x"), StdinReader: bytes.NewReader(nil)}); err == nil {
		t.Error("mock で Stdin と StdinReader の両方を渡した Run が 誤りでない")
	}
	out, err := outsidemock.NewFS(nil)
	if err != nil {
		t.Fatal(err)
	}
	stdinReaderRejected(t, p, out, "tar")
}

// stdinReaderRejected は Exec・Start に StdinReader を渡すと 誤りになる事を確かめる (real と mock で同じ)。
// name は 宣言した名前 (宣言の外の誤りで 通ってしまわない)。
func stdinReaderRejected(t *testing.T, p outside.Proc, out outside.FS, name string) {
	t.Helper()
	c := outside.Cmd{Name: name, StdinReader: bytes.NewReader(nil)}
	if err := p.Exec(c); err == nil {
		t.Error("StdinReader を渡した Exec が 誤りでない")
	}
	if _, err := p.Start(c, out, "start.log"); err == nil {
		t.Error("StdinReader を渡した Start が 誤りでない")
	}
}
