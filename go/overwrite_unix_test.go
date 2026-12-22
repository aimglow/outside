//go:build darwin || linux

package outside_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/aimglow/outside/go"
)

// TC-OUT-FS-OVERWRITE (real だけ): 開いたままの fd・ModTime・named pipe・根の外を指す symlink。
func TestFSOverwrite_TC_OUT_FS_OVERWRITE_real(t *testing.T) {
	dir := testDir(t)
	f, err := outside.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("O_APPEND で開いたままの fd は 同じ file の末尾に足し続ける", func(t *testing.T) {
		abs := filepath.Join(dir, "log")
		h, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		if _, err := h.WriteString("line1\nline2\n"); err != nil {
			t.Fatal(err)
		}
		old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(abs, old, old); err != nil {
			t.Fatal(err)
		}
		if err := f.OverwriteAt("log", 0, []byte("LINE1")); err != nil {
			t.Fatal(err)
		}
		if info, err := f.Stat("log"); err != nil || info.Size != 12 || info.Mode != 0o600 || time.Since(info.ModTime) > time.Minute {
			t.Errorf("上書きの後の Stat = %+v, %v (want Size 12・Mode 0600・ModTime が今)", info, err)
		}
		if _, err := h.WriteString("line3\n"); err != nil {
			t.Fatal(err)
		}
		if got, err := f.ReadFile("log"); err != nil || string(got) != "LINE1\nline2\nline3\n" {
			t.Errorf("追記の後の中身 = %q, %v", got, err)
		}
	})
	t.Run("named pipe は 止まらずに誤り", func(t *testing.T) {
		abs := filepath.Join(dir, "pipe")
		if err := syscall.Mkfifo(abs, 0o600); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- f.OverwriteAt("pipe", 0, nil) }()
		select {
		case err := <-done:
			if err == nil {
				t.Error("named pipe への OverwriteAt が 誤りを返さない")
			}
		case <-time.After(5 * time.Second):
			t.Error("named pipe への OverwriteAt が 5s 止まった")
			// 止まった open を 読み手を付けて放す。
			if r, err := os.OpenFile(abs, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
				<-done
				r.Close()
			}
		}
	})
	t.Run("根の外を指す symlink 越しに書かない", func(t *testing.T) {
		secret := filepath.Join(testDir(t), "secret.txt")
		if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, filepath.Join(dir, "out")); err != nil {
			t.Fatal(err)
		}
		if err := f.OverwriteAt("out", 0, []byte("X")); err == nil {
			t.Error("根の外の file へ書けた")
		}
		if got, err := os.ReadFile(secret); err != nil || string(got) != "secret" {
			t.Errorf("根の外の file = %q, %v", got, err)
		}
	})
}
