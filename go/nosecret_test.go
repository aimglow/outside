package outside_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TC-OUT-NO-SECRET-LOOKALIKE (go 分): 写る file (*_test.go と testdata/ を除く) に 秘密の検出が鍵と読む形を置かない。
// 正規表現は gitleaks の既定の設定の private-key 規則を写した物。
var privateKeyRule = regexp.MustCompile(`(?i)-----BEGIN[ A-Z0-9_-]{0,100}PRIVATE KEY(?: BLOCK)?-----[\s\S-]{64,}?KEY(?: BLOCK)?-----`)

func TestNoSecretLookalike_TC_OUT_NO_SECRET_LOOKALIKE(t *testing.T) {
	dashes := strings.Repeat("-", 5)
	sample := dashes + "BEGIN OPENSSH PRIVATE KEY" + dashes + "\n" + strings.Repeat("A", 70) + "\n" + dashes + "END OPENSSH PRIVATE KEY" + dashes + "\n"
	if !privateKeyRule.MatchString(sample) {
		t.Fatal("陽性対照: 見出しを literal で持つ値に 規則が当たらない (規則の写しが壊れている)")
	}
	n := 0
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n++
		if privateKeyRule.Match(b) {
			t.Errorf("%s に 秘密の検出が鍵と読む形 (PEM の秘密鍵の見出し) がある。見出しは 繋いで組む", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("写る file を 1 つも読めていない (判定不能)")
	}
}
