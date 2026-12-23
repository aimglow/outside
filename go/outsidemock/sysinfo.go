package outsidemock

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/aimglow/outside/go/internal/rule"
)

// SysInfoValues は mock の SysInfo が返す値。test が値として宣言する。
type SysInfoValues struct {
	// Hostname が空なら Hostname は 誤り。
	Hostname string
	// HomeDir が空なら HomeDir は 誤り。
	HomeDir string
	// ConfigDir・CacheDir・Getwd・Executable が空なら それぞれ 誤り。
	ConfigDir  string
	CacheDir   string
	Getwd      string
	Executable string
	Pid        int
	Ppid       int
	// Uid は 渡さなければ 0 = root。root かで分かれる code の test は 必ず渡す。
	Uid   int
	IsTTY bool
	// IsStdoutTTY・IsStderrTTY は 標準出力・標準誤りが端末か。
	IsStdoutTTY bool
	IsStderrTTY bool
	// Links は EvalSymlinks が解く symlink の表 (link の絶対 path → target。相対の target は link の dir から)。
	// 表に無い path は 在る物として そのまま返す。nil なら 渡していない = EvalSymlinks は 誤り (link が 1 つも無い は 空の map)。
	// key は 途中に 他の link を含まない 整えた path で書く (違えば EvalSymlinks が 誤りを返す)。
	Links map[string]string
	// MissingPaths は 無い path (その下も無い)。EvalSymlinks が fs.ErrNotExist を返す。先の無い symlink は target を ここに書く。
	MissingPaths []string
	// UserNames・GroupNames は 番号 → 名前。表に無い番号は 無い (ok = false)。nil なら 渡していない = UserNameOf・GroupNameOf は 誤り
	// (名前が 1 つも無い は 空の map)。
	UserNames  map[int]string
	GroupNames map[int]string
	// AlivePids は 居る process の番号。渡した組に無い番号は 居ない。nil なら 渡していない = PidAlive は 誤り (誰も居ない は 空の slice)。
	// 自分の Pid は 入れなくても 居る。
	AlivePids []int
	// UnknownPids は 居るかを測れない process の番号 (PidAlive が 誤りを返す)。
	UnknownPids []int
}

// SysInfo は 渡した値を返す mock。機体と process の値を読まない。
type SysInfo struct {
	recorder
	v SysInfoValues

	mu sync.Mutex
	// pids は 番号 → 居るか (AlivePids と SetPidAlive)。nil なら 渡していない。unknown は 測れない番号。
	pids    map[int]bool
	unknown map[int]bool
}

// NewSysInfo は v を返す SysInfo を作る。
func NewSysInfo(v SysInfoValues) *SysInfo {
	s := &SysInfo{v: v, unknown: map[int]bool{}}
	if v.AlivePids != nil {
		s.pids = map[int]bool{}
	}
	for _, pid := range v.AlivePids {
		s.pids[pid] = true
	}
	for _, pid := range v.UnknownPids {
		s.unknown[pid] = true
	}
	return s
}

// SetPidAlive は 番号 pid の process が居るかを 途中から変える (起きた・止まった)。UnknownPids の番号は 測れる物になる。
func (s *SysInfo) SetPidAlive(pid int, alive bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pids == nil {
		s.pids = map[int]bool{}
	}
	s.pids[pid] = alive
	delete(s.unknown, pid)
}

// PidAlive は 渡した組で答える (process を見ない)。番号の誤りは real と同じ。
func (s *SysInfo) PidAlive(pid int) (bool, error) {
	s.record("PidAlive", strconv.Itoa(pid))
	if err := rule.CheckPid(pid); err != nil {
		return false, err
	}
	if pid == s.v.Pid {
		return true, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unknown[pid] {
		return false, fmt.Errorf("outsidemock: process %d が居るかを測れない (UnknownPids)", pid)
	}
	if s.pids == nil {
		return false, fmt.Errorf("outsidemock: 居る process の番号 (AlivePids) が宣言されていない")
	}
	return s.pids[pid], nil
}

func (s *SysInfo) Hostname() (string, error) {
	s.record("Hostname")
	if s.v.Hostname == "" {
		return "", fmt.Errorf("outsidemock: host の名前が宣言されていない")
	}
	return s.v.Hostname, nil
}

func (s *SysInfo) HomeDir() (string, error) {
	s.record("HomeDir")
	if s.v.HomeDir == "" {
		return "", fmt.Errorf("outsidemock: home の dir が宣言されていない")
	}
	return s.v.HomeDir, nil
}

func (s *SysInfo) ConfigDir() (string, error) {
	s.record("ConfigDir")
	if s.v.ConfigDir == "" {
		return "", fmt.Errorf("outsidemock: user の設定の置き場が宣言されていない")
	}
	return s.v.ConfigDir, nil
}

func (s *SysInfo) CacheDir() (string, error) {
	s.record("CacheDir")
	if s.v.CacheDir == "" {
		return "", fmt.Errorf("outsidemock: user の cache の置き場が宣言されていない")
	}
	return s.v.CacheDir, nil
}

func (s *SysInfo) Getwd() (string, error) {
	s.record("Getwd")
	if s.v.Getwd == "" {
		return "", fmt.Errorf("outsidemock: 作業 dir が宣言されていない")
	}
	return s.v.Getwd, nil
}

func (s *SysInfo) Executable() (string, error) {
	s.record("Executable")
	if s.v.Executable == "" {
		return "", fmt.Errorf("outsidemock: この process の実行 file が宣言されていない")
	}
	return s.v.Executable, nil
}

func (s *SysInfo) Ppid() int {
	s.record("Ppid")
	return s.v.Ppid
}

func (s *SysInfo) Pid() int {
	s.record("Pid")
	return s.v.Pid
}

func (s *SysInfo) Uid() int {
	s.record("Uid")
	return s.v.Uid
}

func (s *SysInfo) IsTTY() bool {
	s.record("IsTTY")
	return s.v.IsTTY
}

func (s *SysInfo) IsStdoutTTY() bool {
	s.record("IsStdoutTTY")
	return s.v.IsStdoutTTY
}

func (s *SysInfo) IsStderrTTY() bool {
	s.record("IsStderrTTY")
	return s.v.IsStderrTTY
}

// UserNameOf は UserNames で答える (機体の user を見ない)。番号の誤りは real と同じ。
func (s *SysInfo) UserNameOf(uid int) (string, bool, error) {
	s.record("UserNameOf", strconv.Itoa(uid))
	return nameOf(s.v.UserNames, "UserNames", uid)
}

// GroupNameOf は GroupNames で答える (機体の group を見ない)。番号の誤りは real と同じ。
func (s *SysInfo) GroupNameOf(gid int) (string, bool, error) {
	s.record("GroupNameOf", strconv.Itoa(gid))
	return nameOf(s.v.GroupNames, "GroupNames", gid)
}

func nameOf(names map[int]string, field string, id int) (string, bool, error) {
	if err := rule.CheckAccountID(id); err != nil {
		return "", false, err
	}
	if names == nil {
		return "", false, fmt.Errorf("outsidemock: 番号 %d の名前を引く表 (%s) が宣言されていない", id, field)
	}
	name, ok := names[id]
	return name, ok, nil
}
