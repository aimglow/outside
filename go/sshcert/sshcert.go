// Package sshcert は SSH の user 証明書 (OpenSSH の PROTOCOL.certkeys の ssh-ed25519-cert-v01@openssh.com) を
// 標準の crypto/ed25519 だけで 署名し 読み、証明書と組んで ssh -i に渡す秘密鍵の file の形 (PROTOCOL.key) を書く。
//
// 外を触らない値の関数: 時刻と serial は 呼び手が渡し nonce と checkint は 呼び手が渡す読み手 (口の Random) から読む。
// mock の Random を渡せば 出力の byte が決まる。誤りの文に 鍵・証明書・principal・key id・option の値を載せない。
package sshcert

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/netip"
	"sort"
	"strings"
	"time"
)

const (
	keyType  = "ssh-ed25519"
	certType = "ssh-ed25519-cert-v01@openssh.com"
	userCert = 1
	nonceLen = 32
	// privKeyMagic・privKeyBlock・privKeyWrap は PROTOCOL.key の 暗号化しない形 (ssh-keygen の書く形)。
	privKeyMagic = "openssh-key-v1\x00"
	privKeyBlock = 8
	privKeyWrap  = 70
	// privKeyLabel は PEM の label。見出しは 繋いで組む (写しが 取り込む project の秘密の検出に 鍵と読まれない、REQ-OUT-NO-SECRET-LOOKALIKE)。
	privKeyLabel = "OPENSSH " + "PRIVATE KEY"
	pemDashes    = "-----"
	forever      = math.MaxUint64
)

var (
	// ErrInvalidOptions は Options の誤り。
	ErrInvalidOptions = errors.New("sshcert: 署名の指定が誤り")
	// ErrMalformed は 鍵か証明書の行の形が読めない。
	ErrMalformed = errors.New("sshcert: 形が読めない")
	// ErrUnsupportedKeyType は ssh-ed25519 でない鍵か証明書。
	ErrUnsupportedKeyType = errors.New("sshcert: 対応しない鍵の種類 (ssh-ed25519 だけ)")
	// ErrNotUserCert は user 証明書でない (host の証明書)。
	ErrNotUserCert = errors.New("sshcert: user 証明書でない")
	// ErrBadSignature は 証明書の CA の署名が合わない。
	ErrBadSignature = errors.New("sshcert: CA の署名が合わない")
	// ErrInvalidCAKey は CA の秘密鍵が ed25519 の形でない。
	ErrInvalidCAKey = errors.New("sshcert: CA の秘密鍵が ed25519 の形でない")
	// ErrInvalidPrivateKey は MarshalPrivateKey に渡した秘密鍵が ed25519 の形でない。
	ErrInvalidPrivateKey = errors.New("sshcert: 秘密鍵が ed25519 の形でない")
	// ErrRandom は nonce か checkint を読み手から読めない。
	ErrRandom = errors.New("sshcert: 乱数 (nonce・checkint) を読めない")
)

// Options は SignUserCert が証明書に書く値。時刻と serial は 呼び手が決める (この package は 時計を読まない)。
type Options struct {
	// KeyID は 証明書の key id (sshd の log に出る)。空は誤り。
	KeyID string
	// Principals は ログインしてよい user の名前。1 つ以上 (無い証明書は 全ての user に効くので作らない)。空の文字と重複は誤り。
	Principals []string
	// ValidAfter・ValidBefore は 有効な期間。両方 必須。秒で記録する (秒未満は切り捨て)。
	ValidAfter, ValidBefore time.Time
	// Serial は 証明書の通し番号。
	Serial uint64
	// CriticalOptions は force-command (値は空でない)・source-address (CIDR か address の , 区切り)・verify-required (値は空) だけ。
	CriticalOptions map[string]string
	// Extensions は 書いた物だけを入れる (permit-pty 等は 値が空)。nil = 何も許さない。
	Extensions map[string]string
}

// Cert は ParseCert が読んだ証明書の中身。時刻は UTC。
type Cert struct {
	// Key は 証明された公開鍵。
	Key        ed25519.PublicKey
	KeyID      string
	Principals []string
	ValidAfter time.Time
	// ValidBefore は ValidForever のとき zero。
	ValidBefore time.Time
	// ValidForever は valid_before が 2^64-1 (無期限) の証明書。
	ValidForever    bool
	Serial          uint64
	CriticalOptions map[string]string
	Extensions      map[string]string
	// CAKey は 署名した CA の公開鍵。信じてよいかは 呼び手が 自分の CA の公開鍵と比べる。
	CAKey ed25519.PublicKey
}

var criticalOptions = map[string]func(string) error{
	"force-command": func(v string) error {
		if v == "" {
			return fmt.Errorf("%w: critical option force-command の値が空", ErrInvalidOptions)
		}
		return nil
	},
	"source-address": func(v string) error {
		for i, a := range strings.Split(v, ",") {
			if _, err := netip.ParsePrefix(a); err == nil {
				continue
			}
			if _, err := netip.ParseAddr(a); err == nil {
				continue
			}
			return fmt.Errorf("%w: critical option source-address の %d 番目が CIDR でも address でもない", ErrInvalidOptions, i+1)
		}
		return nil
	},
	"verify-required": func(v string) error {
		if v != "" {
			return fmt.Errorf("%w: critical option verify-required は値を持たない", ErrInvalidOptions)
		}
		return nil
	},
}

// SignUserCert は pub (authorized_keys の 1 行) の鍵に ca で user 証明書を署名し 証明書を authorized_keys の 1 行
// (comment と改行なし) で返す。nonce は rnd から 32 byte 読む (口の Random を渡す)。
func SignUserCert(ca ed25519.PrivateKey, pub []byte, opt Options, rnd io.Reader) ([]byte, error) {
	if len(ca) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: 長さが %d byte でない", ErrInvalidCAKey, ed25519.PrivateKeySize)
	}
	if !bytes.Equal(ed25519.NewKeyFromSeed(ca.Seed()), ca) {
		return nil, fmt.Errorf("%w: seed と公開鍵の部分が合わない", ErrInvalidCAKey)
	}
	subject, err := parsePublicKeyLine(pub)
	if err != nil {
		return nil, err
	}
	if err := opt.check(); err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(rnd, nonce); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRandom, err)
	}

	var principals []byte
	for _, p := range opt.Principals {
		principals = appendString(principals, []byte(p))
	}
	var b []byte
	b = appendString(b, []byte(certType))
	b = appendString(b, nonce)
	b = appendString(b, subject)
	b = binary.BigEndian.AppendUint64(b, opt.Serial)
	b = binary.BigEndian.AppendUint32(b, userCert)
	b = appendString(b, []byte(opt.KeyID))
	b = appendString(b, principals)
	b = binary.BigEndian.AppendUint64(b, uint64(opt.ValidAfter.Unix()))
	b = binary.BigEndian.AppendUint64(b, uint64(opt.ValidBefore.Unix()))
	b = appendString(b, tuples(opt.CriticalOptions))
	b = appendString(b, tuples(opt.Extensions))
	b = appendString(b, nil)
	b = appendString(b, publicKeyBlob(ca.Public().(ed25519.PublicKey)))
	var sig []byte
	sig = appendString(sig, []byte(keyType))
	sig = appendString(sig, ed25519.Sign(ca, b))
	b = appendString(b, sig)
	return line(certType, b), nil
}

// ParseCert は 証明書の 1 行を読み 中に在る CA の鍵で署名を確かめて 中身を返す。
// 時刻の範囲と CA を信じてよいかは 確かめない (呼び手が Clock の値・自分の CA の公開鍵と比べる)。
func ParseCert(certLine []byte) (Cert, error) {
	typ, blob, err := splitLine(certLine)
	if err != nil {
		return Cert{}, err
	}
	if typ != certType {
		if strings.HasSuffix(typ, "-cert-v01@openssh.com") {
			return Cert{}, fmt.Errorf("%w: 証明書の種類が %s でない", ErrUnsupportedKeyType, certType)
		}
		return Cert{}, fmt.Errorf("%w: 証明書の行でない", ErrMalformed)
	}
	r := &reader{b: blob}
	if string(r.str()) != certType {
		return Cert{}, fmt.Errorf("%w: 中の種類が 行の種類と違う", ErrMalformed)
	}
	r.str() // nonce
	key := r.str()
	var c Cert
	c.Serial = r.u64()
	ctype := r.u32()
	c.KeyID = string(r.str())
	principals := r.str()
	va, vb := r.u64(), r.u64()
	crit, ext := r.str(), r.str()
	r.str() // reserved
	caBlob := r.str()
	signed := blob[:len(blob)-len(r.b)]
	sigBlob := r.str()
	if r.short {
		return Cert{}, fmt.Errorf("%w: 証明書の field が足りない", ErrMalformed)
	}
	if len(r.b) != 0 {
		return Cert{}, fmt.Errorf("%w: 署名の後ろに余りの byte が在る", ErrMalformed)
	}
	if len(key) != ed25519.PublicKeySize {
		return Cert{}, fmt.Errorf("%w: 鍵の長さが違う", ErrMalformed)
	}
	c.Key = ed25519.PublicKey(key)
	if c.CAKey, err = parsePublicKeyBlob(caBlob); err != nil {
		return Cert{}, err
	}
	sr := &reader{b: sigBlob}
	alg, sig := sr.str(), sr.str()
	if sr.short || len(sr.b) != 0 || len(sig) != ed25519.SignatureSize {
		return Cert{}, fmt.Errorf("%w: 署名の形が違う", ErrMalformed)
	}
	if string(alg) != keyType {
		return Cert{}, fmt.Errorf("%w: 署名の種類が %s でない", ErrUnsupportedKeyType, keyType)
	}
	if !ed25519.Verify(c.CAKey, signed, sig) {
		return Cert{}, ErrBadSignature
	}

	if ctype != userCert {
		return Cert{}, ErrNotUserCert
	}
	pr := &reader{b: principals}
	for len(pr.b) > 0 {
		c.Principals = append(c.Principals, string(pr.str()))
	}
	if pr.short {
		return Cert{}, fmt.Errorf("%w: principals の形が違う", ErrMalformed)
	}
	if va > math.MaxInt64 || (vb > math.MaxInt64 && vb != forever) {
		return Cert{}, fmt.Errorf("%w: 有効な期間の値が範囲の外", ErrMalformed)
	}
	c.ValidAfter = time.Unix(int64(va), 0).UTC()
	if vb == forever {
		c.ValidForever = true
	} else {
		c.ValidBefore = time.Unix(int64(vb), 0).UTC()
	}
	if c.CriticalOptions, err = parseTuples(crit, "critical options"); err != nil {
		return Cert{}, err
	}
	if c.Extensions, err = parseTuples(ext, "extensions"); err != nil {
		return Cert{}, err
	}
	return c, nil
}

// PublicKeyLine は 公開鍵を authorized_keys の 1 行 (comment と改行なし) で返す。CA の鍵なら sshd の TrustedUserCAKeys に置く行。
func PublicKeyLine(pub ed25519.PublicKey) []byte {
	return line(keyType, publicKeyBlob(pub))
}

// MarshalPrivateKey は priv を 暗号化しない OpenSSH の秘密鍵の file の中身 (PROTOCOL.key) で返す。ssh -i にそのまま渡せる。
// checkint は rnd から 4 byte 読む (口の Random を渡す)。file は書かない (置き場と権限は 呼び手が 秘密を置く FS で決める)。
func MarshalPrivateKey(priv ed25519.PrivateKey, comment string, rnd io.Reader) ([]byte, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: 長さが %d byte でない", ErrInvalidPrivateKey, ed25519.PrivateKeySize)
	}
	if !bytes.Equal(ed25519.NewKeyFromSeed(priv.Seed()), priv) {
		return nil, fmt.Errorf("%w: seed と公開鍵の部分が合わない", ErrInvalidPrivateKey)
	}
	check := make([]byte, 4)
	if _, err := io.ReadFull(rnd, check); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRandom, err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	sec := append(append([]byte(nil), check...), check...)
	sec = appendString(sec, []byte(keyType))
	sec = appendString(sec, pub)
	sec = appendString(sec, priv)
	sec = appendString(sec, []byte(comment))
	for i := byte(1); len(sec)%privKeyBlock != 0; i++ {
		sec = append(sec, i)
	}
	blob := []byte(privKeyMagic)
	blob = appendString(blob, []byte("none"))
	blob = appendString(blob, []byte("none"))
	blob = appendString(blob, nil)
	blob = binary.BigEndian.AppendUint32(blob, 1)
	blob = appendString(blob, publicKeyBlob(pub))
	blob = appendString(blob, sec)
	enc := base64.StdEncoding.EncodeToString(blob)
	out := []byte(pemDashes + "BEGIN " + privKeyLabel + pemDashes + "\n")
	for len(enc) > 0 {
		n := min(privKeyWrap, len(enc))
		out = append(append(out, enc[:n]...), '\n')
		enc = enc[n:]
	}
	return append(out, pemDashes+"END "+privKeyLabel+pemDashes+"\n"...), nil
}

func (o Options) check() error {
	if o.KeyID == "" {
		return fmt.Errorf("%w: key id が空", ErrInvalidOptions)
	}
	if len(o.Principals) == 0 {
		return fmt.Errorf("%w: principals が無い (無い証明書は 全ての user に効く)", ErrInvalidOptions)
	}
	seen := map[string]bool{}
	for i, p := range o.Principals {
		if p == "" {
			return fmt.Errorf("%w: principals の %d 番目が空", ErrInvalidOptions, i+1)
		}
		if seen[p] {
			return fmt.Errorf("%w: principals の %d 番目が 前の物と重複", ErrInvalidOptions, i+1)
		}
		seen[p] = true
	}
	if o.ValidAfter.IsZero() || o.ValidBefore.IsZero() {
		return fmt.Errorf("%w: valid after と valid before の両方が要る (無期限の証明書は作らない)", ErrInvalidOptions)
	}
	if o.ValidAfter.Unix() < 0 {
		return fmt.Errorf("%w: valid after の Unix 秒が負", ErrInvalidOptions)
	}
	if o.ValidBefore.Unix() <= o.ValidAfter.Unix() {
		return fmt.Errorf("%w: valid before が valid after 以前 (秒で比べる)", ErrInvalidOptions)
	}
	for _, name := range sortedNames(o.CriticalOptions) {
		check, ok := criticalOptions[name]
		if !ok {
			return fmt.Errorf("%w: critical option %q は対応しない (force-command・source-address・verify-required だけ)", ErrInvalidOptions, name)
		}
		if err := check(o.CriticalOptions[name]); err != nil {
			return err
		}
	}
	if _, ok := o.Extensions[""]; ok {
		return fmt.Errorf("%w: extension の名前が空", ErrInvalidOptions)
	}
	return nil
}

// tuples は 名前の byte の順に 名前と data を並べる。値が空なら data は空、空でなければ data は 値を string で包んだ物。
func tuples(m map[string]string) []byte {
	var b []byte
	for _, name := range sortedNames(m) {
		b = appendString(b, []byte(name))
		var data []byte
		if v := m[name]; v != "" {
			data = appendString(nil, []byte(v))
		}
		b = appendString(b, data)
	}
	return b
}

func parseTuples(b []byte, what string) (map[string]string, error) {
	out := map[string]string{}
	r := &reader{b: b}
	prev := ""
	for len(r.b) > 0 {
		name, data := string(r.str()), r.str()
		if r.short {
			return nil, fmt.Errorf("%w: %s の形が違う", ErrMalformed, what)
		}
		if len(out) > 0 && name <= prev {
			return nil, fmt.Errorf("%w: %s の名前が順に並んでいないか重複", ErrMalformed, what)
		}
		prev = name
		v := ""
		if len(data) > 0 {
			dr := &reader{b: data}
			v = string(dr.str())
			if dr.short || len(dr.b) != 0 {
				return nil, fmt.Errorf("%w: %s の値の形が違う", ErrMalformed, what)
			}
		}
		out[name] = v
	}
	return out, nil
}

func sortedNames(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func publicKeyBlob(pub ed25519.PublicKey) []byte {
	b := appendString(nil, []byte(keyType))
	return appendString(b, pub)
}

func parsePublicKeyBlob(blob []byte) (ed25519.PublicKey, error) {
	r := &reader{b: blob}
	typ, key := r.str(), r.str()
	if r.short {
		return nil, fmt.Errorf("%w: 鍵の形が違う", ErrMalformed)
	}
	if string(typ) != keyType {
		return nil, ErrUnsupportedKeyType
	}
	if len(r.b) != 0 || len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: 鍵の形が違う", ErrMalformed)
	}
	return ed25519.PublicKey(key), nil
}

// parsePublicKeyLine は authorized_keys の 1 行の ed25519 の鍵を 証明書の pk の field の形 (32 byte) で返す。
func parsePublicKeyLine(l []byte) ([]byte, error) {
	typ, blob, err := splitLine(l)
	if err != nil {
		return nil, err
	}
	if typ != keyType {
		return nil, ErrUnsupportedKeyType
	}
	pub, err := parsePublicKeyBlob(blob)
	if err != nil {
		return nil, err
	}
	return pub, nil
}

// splitLine は authorized_keys の 1 行 (種類 base64 [comment]) を 種類と blob に分ける。
func splitLine(l []byte) (string, []byte, error) {
	f := strings.Fields(string(l))
	if len(f) < 2 {
		return "", nil, fmt.Errorf("%w: 種類と base64 の 2 つが無い", ErrMalformed)
	}
	blob, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil {
		return "", nil, fmt.Errorf("%w: base64 として読めない", ErrMalformed)
	}
	return f[0], blob, nil
}

func line(typ string, blob []byte) []byte {
	return []byte(typ + " " + base64.StdEncoding.EncodeToString(blob))
}

func appendString(b, s []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

// reader は SSH の wire の形 (RFC 4251 §5) を先頭から読む。足りなければ short を立て 以後は zero を返す。
type reader struct {
	b     []byte
	short bool
}

func (r *reader) take(n int) []byte {
	if r.short || n < 0 || len(r.b) < n {
		r.short = true
		return nil
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *reader) u32() uint32 {
	v := r.take(4)
	if v == nil {
		return 0
	}
	return binary.BigEndian.Uint32(v)
}

func (r *reader) u64() uint64 {
	v := r.take(8)
	if v == nil {
		return 0
	}
	return binary.BigEndian.Uint64(v)
}

func (r *reader) str() []byte {
	n := r.u32()
	if r.short || uint64(n) > uint64(len(r.b)) {
		r.short = true
		return nil
	}
	return r.take(int(n))
}
