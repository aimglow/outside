package sshcert_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aimglow/outside/go/outsidemock"
	"github.com/aimglow/outside/go/sshcert"
)

var regen = flag.Bool("regen", false, "testdata の証明書を ssh-keygen で作り直す (TC-OUT-SSHCERT-OPENSSH)")

// test の鍵は 固定の seed から作る (乱数を使わない。秘密ではない)。
func testKey(name string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("outside sshcert test " + name))
	return ed25519.NewKeyFromSeed(seed[:])
}

var (
	caKey   = testKey("ca")
	userKey = testKey("user")
	userPub = append(sshcert.PublicKeyLine(userKey.Public().(ed25519.PublicKey)), " test-user\n"...)
)

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

var defaultExtensions = map[string]string{
	"permit-X11-forwarding": "", "permit-agent-forwarding": "", "permit-port-forwarding": "", "permit-pty": "", "permit-user-rc": "",
}

// goldenCases は ssh-keygen に渡した引数と 同じ意味の Options。opt が nil の case は 読むだけ (SignUserCert は 無期限を作らない)。
var goldenCases = []struct {
	name string
	args []string
	opt  *sshcert.Options
	want sshcert.Cert
}{
	{
		name: "force",
		args: []string{"-O", "clear", "-O", "force-command=/usr/bin/true", "-O", "source-address=100.64.0.0/10,192.168.1.5",
			"-I", "seat-a", "-n", "alice,bob", "-V", "20261201000000Z:20261201010000Z", "-z", "42"},
		opt: &sshcert.Options{
			KeyID: "seat-a", Principals: []string{"alice", "bob"},
			ValidAfter: utc("2026-12-01T00:00:00Z"), ValidBefore: utc("2026-12-01T01:00:00Z"), Serial: 42,
			CriticalOptions: map[string]string{"force-command": "/usr/bin/true", "source-address": "100.64.0.0/10,192.168.1.5"},
		},
		want: sshcert.Cert{
			KeyID: "seat-a", Principals: []string{"alice", "bob"},
			ValidAfter: utc("2026-12-01T00:00:00Z"), ValidBefore: utc("2026-12-01T01:00:00Z"), Serial: 42,
			CriticalOptions: map[string]string{"force-command": "/usr/bin/true", "source-address": "100.64.0.0/10,192.168.1.5"},
			Extensions:      map[string]string{},
		},
	},
	{
		name: "default",
		args: []string{"-O", "verify-required", "-I", "seat-b", "-n", "carol", "-V", "20261202030405Z:20261202040405Z", "-z", "7"},
		opt: &sshcert.Options{
			KeyID: "seat-b", Principals: []string{"carol"},
			ValidAfter: utc("2026-12-02T03:04:05Z"), ValidBefore: utc("2026-12-02T04:04:05Z"), Serial: 7,
			CriticalOptions: map[string]string{"verify-required": ""}, Extensions: defaultExtensions,
		},
		want: sshcert.Cert{
			KeyID: "seat-b", Principals: []string{"carol"},
			ValidAfter: utc("2026-12-02T03:04:05Z"), ValidBefore: utc("2026-12-02T04:04:05Z"), Serial: 7,
			CriticalOptions: map[string]string{"verify-required": ""}, Extensions: defaultExtensions,
		},
	},
	{
		name: "forever",
		args: []string{"-I", "seat-c", "-n", "dave", "-z", "1"},
		want: sshcert.Cert{
			KeyID: "seat-c", Principals: []string{"dave"}, ValidAfter: time.Unix(0, 0).UTC(), ValidForever: true, Serial: 1,
			CriticalOptions: map[string]string{}, Extensions: defaultExtensions,
		},
	},
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("testdata/%s が読めない (go test -run TestSSHCertGolden -args -regen で作る): %v", name, err)
	}
	return b
}

// blobOf は 鍵か証明書の行の base64 の field を decode する。
func blobOf(t *testing.T, line []byte) []byte {
	t.Helper()
	f := strings.Fields(string(line))
	if len(f) < 2 {
		t.Fatalf("行に base64 の field が無い")
	}
	b, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// nonceOf は 証明書の blob の 2 つ目の string (nonce) を返す。
func nonceOf(blob []byte) []byte {
	n := binary.BigEndian.Uint32(blob)
	rest := blob[4+n:]
	m := binary.BigEndian.Uint32(rest)
	return rest[4 : 4+m]
}

func TestSSHCertGolden_TC_OUT_SSHCERT_OPENSSH(t *testing.T) {
	if *regen {
		regenerate(t)
	}
	caPub := caKey.Public().(ed25519.PublicKey)
	if got, want := strings.Fields(string(sshcert.PublicKeyLine(caPub))), strings.Fields(string(readTestdata(t, "ca.pub")))[:2]; !reflect.DeepEqual(got, want) {
		t.Errorf("PublicKeyLine = %v (ssh-keygen -y = %v)", got, want)
	}
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			golden := readTestdata(t, c.name+"-cert.pub")
			got, err := sshcert.ParseCert(golden)
			if err != nil {
				t.Fatalf("ssh-keygen の証明書を読めない: %v", err)
			}
			want := c.want
			want.Key = userKey.Public().(ed25519.PublicKey)
			want.CAKey = caPub
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ParseCert = %+v\nwant %+v", got, want)
			}
			if c.opt == nil {
				return
			}
			blob := blobOf(t, golden)
			signed, err := sshcert.SignUserCert(caKey, userPub, *c.opt, bytes.NewReader(nonceOf(blob)))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(blobOf(t, signed), blob) {
				t.Errorf("SignUserCert の証明書が ssh-keygen の証明書と byte で違う")
			}
			if f := strings.Fields(string(signed)); len(f) != 2 || f[0] != "ssh-ed25519-cert-v01@openssh.com" || bytes.HasSuffix(signed, []byte("\n")) {
				t.Errorf("SignUserCert の行の形が違う (種類 base64 の 2 つ・改行なし)")
			}
		})
	}
}

func validOptions() sshcert.Options {
	return sshcert.Options{
		KeyID: "secret-keyid-x9", Principals: []string{"secret-principal-x9"},
		ValidAfter: utc("2026-12-01T00:00:00Z"), ValidBefore: utc("2026-12-01T00:05:00Z"), Serial: 9,
		CriticalOptions: map[string]string{"force-command": "secret-command-x9", "source-address": "10.9.9.9/32"},
	}
}

func TestSSHCertDeterministic_TC_OUT_SSHCERT_DETERMINISTIC(t *testing.T) {
	sign := func(r *outsidemock.Random) []byte {
		t.Helper()
		c, err := sshcert.SignUserCert(caKey, userPub, validOptions(), r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sshcert.ParseCert(c); err != nil {
			t.Fatalf("出した証明書を読めない: %v", err)
		}
		return c
	}
	r := outsidemock.NewRandom([]byte("s1"))
	a, b := sign(r), sign(outsidemock.NewRandom([]byte("s1")))
	if !bytes.Equal(a, b) {
		t.Errorf("同じ種で 証明書が違う")
	}
	if bytes.Equal(a, sign(outsidemock.NewRandom([]byte("s2")))) {
		t.Errorf("違う種で 証明書が同じ")
	}
	if calls := r.Calls(); !reflect.DeepEqual(calls, []outsidemock.Call{{Method: "Read", Args: []string{"32"}}}) {
		t.Errorf("Random の記録 = %v (want Read 32 の 1 回)", calls)
	}
	boom := errors.New("boom")
	_, err := sshcert.SignUserCert(caKey, userPub, validOptions(), outsidemock.NewRandom([]byte("s1")).WithErr(boom))
	if !errors.Is(err, sshcert.ErrRandom) || !errors.Is(err, boom) {
		t.Errorf("Random の誤り = %v (want ErrRandom と boom)", err)
	}
}

// secrets は 誤りの文に現れてはならない値。
func assertNoValues(t *testing.T, err error, values ...string) {
	t.Helper()
	for _, v := range values {
		if v != "" && strings.Contains(err.Error(), v) {
			t.Errorf("誤りの文 %q に 値が現れる", err.Error())
		}
	}
}

func TestSSHCertOptions_TC_OUT_SSHCERT_OPTIONS(t *testing.T) {
	values := []string{"secret-keyid-x9", "secret-principal-x9", "secret-command-x9", "10.9.9.9", "not-an-addr-x9",
		strings.Fields(string(userPub))[1]}
	cases := []struct {
		name string
		mod  func(*sshcert.Options)
	}{
		{"key id が空", func(o *sshcert.Options) { o.KeyID = "" }},
		{"principals が無い", func(o *sshcert.Options) { o.Principals = nil }},
		{"principal が空", func(o *sshcert.Options) { o.Principals = []string{"secret-principal-x9", ""} }},
		{"principal が重複", func(o *sshcert.Options) { o.Principals = []string{"secret-principal-x9", "secret-principal-x9"} }},
		{"valid after が zero", func(o *sshcert.Options) { o.ValidAfter = time.Time{} }},
		{"valid before が zero", func(o *sshcert.Options) { o.ValidBefore = time.Time{} }},
		{"valid before が valid after 以前", func(o *sshcert.Options) { o.ValidBefore = o.ValidAfter }},
		{"秒未満だけ後", func(o *sshcert.Options) { o.ValidBefore = o.ValidAfter.Add(500 * time.Millisecond) }},
		{"valid after の Unix 秒が負", func(o *sshcert.Options) { o.ValidAfter = utc("1969-12-31T23:59:59Z") }},
		{"知らない critical option", func(o *sshcert.Options) { o.CriticalOptions["permit-pty"] = "" }},
		{"空の force-command", func(o *sshcert.Options) { o.CriticalOptions["force-command"] = "" }},
		{"読めない source-address", func(o *sshcert.Options) { o.CriticalOptions["source-address"] = "10.9.9.9/32,not-an-addr-x9" }},
		{"値の在る verify-required", func(o *sshcert.Options) { o.CriticalOptions["verify-required"] = "secret-command-x9" }},
		{"空の extension の名前", func(o *sshcert.Options) { o.Extensions = map[string]string{"": ""} }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := validOptions()
			c.mod(&o)
			_, err := sshcert.SignUserCert(caKey, userPub, o, outsidemock.NewRandom(nil))
			if !errors.Is(err, sshcert.ErrInvalidOptions) {
				t.Fatalf("誤り = %v (want ErrInvalidOptions)", err)
			}
			assertNoValues(t, err, values...)
		})
	}
	// 陽性対照: 元の指定は通る (上の誤りは 書き換えた 1 か所で起きている)。
	if _, err := sshcert.SignUserCert(caKey, userPub, validOptions(), outsidemock.NewRandom(nil)); err != nil {
		t.Fatalf("元の指定が通らない: %v", err)
	}

	bad := append(ed25519.PrivateKey(nil), caKey...)
	bad[40] ^= 1
	keyCases := []struct {
		name string
		ca   ed25519.PrivateKey
		pub  []byte
		want error
	}{
		{"ecdsa の鍵", caKey, readTestdata(t, "ecdsa.pub"), sshcert.ErrUnsupportedKeyType},
		{"壊れた鍵の行", caKey, []byte("ssh-ed25519 !!!!"), sshcert.ErrMalformed},
		{"短い鍵", caKey, []byte("ssh-ed25519 " + base64.StdEncoding.EncodeToString([]byte{0, 0, 0, 11, 's', 's', 'h', '-', 'e', 'd', '2', '5', '5', '1', '9', 0, 0, 0, 1, 7})), sshcert.ErrMalformed},
		{"種類だけの行", caKey, []byte("ssh-ed25519"), sshcert.ErrMalformed},
		{"長さの違う CA の鍵", caKey[:32], userPub, sshcert.ErrInvalidCAKey},
		{"公開鍵の部分が違う CA の鍵", bad, userPub, sshcert.ErrInvalidCAKey},
	}
	for _, c := range keyCases {
		t.Run(c.name, func(t *testing.T) {
			_, err := sshcert.SignUserCert(c.ca, c.pub, validOptions(), outsidemock.NewRandom(nil))
			if !errors.Is(err, c.want) {
				t.Fatalf("誤り = %v (want %v)", err, c.want)
			}
			assertNoValues(t, err, append(values, strings.Fields(string(c.pub))[len(strings.Fields(string(c.pub)))-1])...)
		})
	}
}

// wire の組み立て (証明書を test の側で書き換えて 署名し直すため)。
func str(b []byte, s []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

// resign は 証明書の blob の 署名の前までの部分 (body) を f で書き換え CA の鍵で署名し直した行を返す。
func resign(t *testing.T, cert []byte, f func(fields [][]byte) [][]byte) []byte {
	t.Helper()
	blob := blobOf(t, cert)
	// 証明書の field: 0 type 1 nonce 2 pk 3 serial(8) 4 type(4) 5 keyid 6 principals 7 va(8) 8 vb(8) 9 crit 10 ext 11 reserved 12 sigkey 13 sig
	sizes := []int{-1, -1, -1, 8, 4, -1, -1, 8, 8, -1, -1, -1, -1, -1}
	var fields [][]byte
	rest := blob
	for _, n := range sizes {
		if n < 0 {
			n = 4 + int(binary.BigEndian.Uint32(rest))
		}
		fields = append(fields, rest[:n])
		rest = rest[n:]
	}
	fields = f(fields[:13])
	body := bytes.Join(fields, nil)
	sig := str(str(nil, []byte("ssh-ed25519")), ed25519.Sign(caKey, body))
	return []byte("ssh-ed25519-cert-v01@openssh.com " + base64.StdEncoding.EncodeToString(str(body, sig)))
}

func TestSSHCertParseReject_TC_OUT_SSHCERT_PARSE_REJECT(t *testing.T) {
	good, err := sshcert.SignUserCert(caKey, userPub, validOptions(), outsidemock.NewRandom([]byte("p")))
	if err != nil {
		t.Fatal(err)
	}
	b64 := strings.Fields(string(good))[1]
	enc := func(blob []byte) []byte {
		return []byte("ssh-ed25519-cert-v01@openssh.com " + base64.StdEncoding.EncodeToString(blob))
	}

	tampered := blobOf(t, good)
	tampered[60] ^= 1
	trailing := append(blobOf(t, good), 0)
	unordered := resign(t, good, func(f [][]byte) [][]byte {
		f[10] = str(nil, str(str(str(str(nil, []byte("permit-pty")), nil), []byte("permit-X11-forwarding")), nil))
		return f
	})
	// 陽性対照: 同じ組み立てで 順に並べた物は 読める (上の誤りは 順だけで起きている)。
	ordered := resign(t, good, func(f [][]byte) [][]byte {
		f[10] = str(nil, str(str(str(str(nil, []byte("permit-X11-forwarding")), nil), []byte("permit-pty")), nil))
		return f
	})
	if c, err := sshcert.ParseCert(ordered); err != nil || len(c.Extensions) != 2 {
		t.Fatalf("順に並べた証明書 = %v, %v (want 読める)", c.Extensions, err)
	}

	cases := []struct {
		name string
		line []byte
		want error
	}{
		{"署名の対象を書き換えた", enc(tampered), sshcert.ErrBadSignature},
		{"署名の後ろに余り", enc(trailing), sshcert.ErrMalformed},
		{"extensions の順の乱れ", unordered, sshcert.ErrMalformed},
		{"host の証明書", readTestdata(t, "host-cert.pub"), sshcert.ErrNotUserCert},
		{"鍵の行", userPub, sshcert.ErrMalformed},
		{"ecdsa の鍵の行", readTestdata(t, "ecdsa.pub"), sshcert.ErrMalformed},
		{"base64 でない", []byte("ssh-ed25519-cert-v01@openssh.com !!!"), sshcert.ErrMalformed},
		{"空の行", nil, sshcert.ErrMalformed},
		{"途中で切れた", enc(blobOf(t, good)[:100]), sshcert.ErrMalformed},
		{"ecdsa の証明書の種類", []byte("ecdsa-sha2-nistp256-cert-v01@openssh.com " + b64), sshcert.ErrUnsupportedKeyType},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := sshcert.ParseCert(c.line)
			if !errors.Is(err, c.want) {
				t.Fatalf("誤り = %v (want %v)", err, c.want)
			}
			assertNoValues(t, err, b64, base64.StdEncoding.EncodeToString(tampered))
		})
	}
}

// regenerate は 固定の seed の CA と user の鍵で ssh-keygen を起こし testdata を書き直す (test が作った dir の中だけを使う)。
func regenerate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca")
	if err := os.WriteFile(caPath, opensshPrivateKey(caKey), 0o600); err != nil {
		t.Fatal(err)
	}
	keygen := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("ssh-keygen", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
		}
		return out
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join("testdata", name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	write("ca.pub", keygen("-y", "-f", caPath))
	sign := func(name string, args ...string) {
		pub := filepath.Join(dir, name+".pub")
		if err := os.WriteFile(pub, userPub, 0o644); err != nil {
			t.Fatal(err)
		}
		keygen(append(append([]string{"-q", "-s", caPath}, args...), pub)...)
		b, err := os.ReadFile(filepath.Join(dir, name+"-cert.pub"))
		if err != nil {
			t.Fatal(err)
		}
		write(name+"-cert.pub", b)
	}
	for _, c := range goldenCases {
		sign(c.name, c.args...)
	}
	sign("host", "-h", "-I", "host-a", "-n", "host.example", "-V", "20261201000000Z:20261201010000Z", "-z", "3")
	keygen("-q", "-t", "ecdsa", "-b", "256", "-N", "", "-C", "test-ecdsa", "-f", filepath.Join(dir, "ecdsa"))
	b, err := os.ReadFile(filepath.Join(dir, "ecdsa.pub"))
	if err != nil {
		t.Fatal(err)
	}
	write("ecdsa.pub", b)
}

// opensshPrivateKey は 暗号化しない OpenSSH の秘密鍵の file (PROTOCOL.key) を組む (ssh-keygen -s に渡すため)。
func opensshPrivateKey(k ed25519.PrivateKey) []byte {
	pub := k.Public().(ed25519.PublicKey)
	pubBlob := str(str(nil, []byte("ssh-ed25519")), pub)
	var sec []byte
	sec = binary.BigEndian.AppendUint32(sec, 0x5eed5eed)
	sec = binary.BigEndian.AppendUint32(sec, 0x5eed5eed)
	sec = str(sec, []byte("ssh-ed25519"))
	sec = str(sec, pub)
	sec = str(sec, k)
	sec = str(sec, []byte("test-ca"))
	for i := byte(1); len(sec)%8 != 0; i++ {
		sec = append(sec, i)
	}
	b := []byte("openssh-key-v1\x00")
	b = str(b, []byte("none"))
	b = str(b, []byte("none"))
	b = str(b, nil)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = str(b, pubBlob)
	b = str(b, sec)
	return pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: b})
}
