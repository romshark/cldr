package gen

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestLikelyRegion ensures that [LikelyRegion] only extends language and script tags.
func TestLikelyRegion(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		actual, ok := LikelyRegion(locale.MustParse(tag))
		test.RequireEqual(t, expect != "", ok, "%s", tag)
		if ok {
			test.RequireEqual(t, expect, actual.String())
		}
	}
	f(t, "en", "en-US")
	f(t, "zh-Hant", "zh-Hant-TW")
	f(t, "und", "")
	f(t, "en-GB", "")
	f(t, "de-1901", "")
	f(t, "en-u-ca-gregory", "")
}
