package rule

import (
	"slices"
	"testing"
)

// TC-OUT-ENV-SET (Names): 重なり・= の無い物・使えない名前・値の中の =。
func TestEnvNames_TC_OUT_ENV_SET(t *testing.T) {
	got := EnvNames([]string{"B=2", "A=1=x", "B=3", "bare", "=C:=C:\\x", "EMPTY="})
	if want := []string{"A", "B", "EMPTY"}; !slices.Equal(got, want) {
		t.Errorf("EnvNames = %v (want %v)", got, want)
	}
}
