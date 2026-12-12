package translit

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestLikelyScript ensures that likelyScript finds the likely scripts of
// CLDR and fails on the languages that CLDR lacks.
func TestLikelyScript(t *testing.T) {
	for _, c := range [...]struct {
		lang, region, script string
		ok                   bool
	}{
		{"", "", "Latn", true},
		{"en", "", "Latn", true},
		{"el", "", "Grek", true},
		{"ja", "", "Jpan", true},
		{"zh", "", "Hans", true},
		{"zh", "TW", "Hant", true},
		{"zh", "SG", "Hans", true},
		{"sr", "", "Cyrl", true},
		{"sr", "ME", "Latn", true},
		{"pa", "PK", "Arab", true},
		{"uz", "CN", "Cyrl", true},
		{"es", "419", "Latn", true},
		{"qqq", "", "", false},
		{"EL", "", "", false},
		{"abcd", "", "", false},
	} {
		script, ok := likelyScript(c.lang, c.region)
		test.RequireEqual(t, c.ok, ok, "%s-%s", c.lang, c.region)
		test.RequireEqual(t, c.script, script, "%s-%s", c.lang, c.region)
	}
	test.RequireEqual(t,
		0.0,
		testing.AllocsPerRun(10, func() { _, _ = likelyScript("zh", "TW") }),
	)
}
