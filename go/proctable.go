package outside

import (
	"errors"
	"time"
)

// ErrEnvHidden は 動いている process の環境変数を OS が見せない事を表す (darwin の OS 付属の binary)。名が無い事とは別。
var ErrEnvHidden = errors.New("outside: OS が process の環境変数を見せない")

// errNotRead は 値も訳も渡されていない Reading の誤り。
var errNotRead = errors.New("outside: 読んでいない欄")

// Reading は 読めた値か 読めなかった訳の どちらかを持つ。zero 値は 読んでいない = 誤り (0 や空を 読めた値と読ませない)。
type Reading[T any] struct {
	value T
	err   error
	ok    bool
}

// ReadOK は 読めた値 v を持つ Reading を返す。
func ReadOK[T any](v T) Reading[T] { return Reading[T]{value: v, ok: true} }

// ReadFailed は 読めなかった訳 err を持つ Reading を返す。
func ReadFailed[T any](err error) Reading[T] { return Reading[T]{err: err} }

// Get は 読めた値か 読めなかった訳を返す。
func (r Reading[T]) Get() (T, error) {
	switch {
	case r.ok:
		return r.value, nil
	case r.err != nil:
		return r.value, r.err
	}
	return r.value, errNotRead
}

// ProcID は 動いている process 1 つを指す。番号は 使い回されるので 始まった時刻と組で持つ (組が同じなら 同じ process)。
type ProcID struct {
	PID int
	// Start は OS が持つ 始まった時刻 (UTC、darwin は μs まで)。
	Start time.Time
}

// ProcInfo は 動いている process 1 つの様子。Reading の欄は その process だけ読めない事が在る:
// 終わった = os.ErrProcessDone / 読む権限が無い = fs.ErrPermission / 他は 測れない (errors.Is で分ける)。
type ProcInfo struct {
	ProcID
	// PPID は 親の番号、PGID は process group の番号。
	PPID, PGID int
	// UID は 権限の確かめに使われる user の番号 (実効 uid)。
	UID int
	// Exited は 終わったが 親がまだ待ち終えていない (zombie)。
	Exited bool
	// SID は session の番号 (getsid)。
	SID Reading[int]
	// CPU は この process が使った user と system の時間の和 (子の分は 含まない)。他の user の process は 権限が要る。
	CPU Reading[time.Duration]
	// Name は 実行 file の名 (dir を含まない)。script は 解釈する program の名。
	Name Reading[string]
}

// ProcTable は この機体で動いている process を読む。何も送らず 何も変えない。darwin だけで使える (他の OS は errors.ErrUnsupported)。
type ProcTable interface {
	// List は 今の process を 番号の昇順で返す (kernel 自身 = 0 は 入れない)。一覧を読めなければ 誤り (0 件で黙らない)。
	List() ([]ProcInfo, error)
	// Cwds は ids の process の今の作業 dir を 渡した順に 同じ数だけ返す。
	// 1 件ごとに 読めた / os.ErrProcessDone = 居ない・終わった・番号が別の process に渡った / fs.ErrPermission = 読む権限が無い / 他 = 測れない。
	// 消された dir は 消される前の path が返る事が在る。Start が zero か番号の誤りは fs.ErrInvalid で 1 件も読まない。
	Cwds(ids []ProcID) ([]Reading[string], error)
	// EnvOf は id の process が起きた時の環境変数のうち names の物だけを返す。無かった名は map に無い (空の値は 在る)。
	// 他の名と値は 戻り値にも誤りの文にも出さない。起きた後に その process が置いた値は 見えない。
	// 誤り: os.ErrProcessDone・fs.ErrPermission は Cwds と同じ / ErrEnvHidden = OS が見せない / 他 = 測れない。
	// names が空・空の名・= か NUL を含む名は fs.ErrInvalid。
	EnvOf(id ProcID, names ...string) (map[string]string, error)
}
