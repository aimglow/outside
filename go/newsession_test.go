package outside_test

import (
	"context"
	"testing"

	"github.com/aimglow/outside/go"
	"github.com/aimglow/outside/go/outsidemock"
)

// TC-OUT-PROC-NEW-SESSION (mock): Cmds() に NewSession が渡した値で残る。
// Exec・Start の誤りは TC-OUT-PROC-EXEC・TC-OUT-PROC-START の誤りの組が持つ。(real は newsession_unix_test.go)
func TestProc_TC_OUT_PROC_NEW_SESSION_Mock(t *testing.T) {
	p := outsidemock.NewProc(map[string]func(outside.Cmd) outside.Result{"a": outsidemock.Fixed(outside.Result{ExitCode: 3, Stdout: []byte("o")})})
	for _, on := range []bool{true, false} {
		if res, err := p.Run(context.Background(), outside.Cmd{Name: "a", NewSession: on, KillGroup: on}); err != nil || res.ExitCode != 3 || string(res.Stdout) != "o" {
			t.Errorf("NewSession=%v の Run = %+v, %v", on, res, err)
		}
	}
	cmds := p.Cmds()
	if len(cmds) != 2 || !cmds[0].NewSession || cmds[1].NewSession {
		t.Errorf("記録の NewSession = %+v (want true・false の順)", cmds)
	}
}
