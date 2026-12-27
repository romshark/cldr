package gen

import (
	"slices"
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

// TestLikelyTags ensures that [LikelyTags] adds likely regions and the tags whose
// data is in their likely script.
func TestLikelyTags(t *testing.T) {
	likely := LikelyTags(slices.Values([]string{
		"und", "az", "az-Cyrl", "en", "en-001", "sr", "sr-Cyrl", "sr-Cyrl-BA",
		"sr-Latn", "sr-Latn-BA", "sr-XK", "zh", "zh-Hant", "zh-Hant-HK",
	}))
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		actual, ok := likely[tag]
		test.RequireEqual(t, expect != "", ok, "%s", tag)
		if ok {
			test.RequireEqual(t, expect, actual.String(), "%s", tag)
		}
	}
	// Likely regions.
	f(t, "en-US", "en-US")
	f(t, "sr-Latn-RS", "sr-Latn-RS")
	f(t, "zh-Hant-TW", "zh-Hant-TW")
	// Likely scripts.
	f(t, "sr-ME", "sr-Latn-ME")
	f(t, "zh-TW", "zh-Hant-TW")
	f(t, "zh-HK", "zh-Hant-HK")
	// The likely script is that of sr, but sr-Cyrl-BA has data of its own.
	f(t, "sr-BA", "sr-Cyrl-BA")
	// Tags that inherit from their parent.
	f(t, "sr-AT", "")
	f(t, "zh-SG", "")
	f(t, "en-GB", "")
	// The locales lack the likely script.
	f(t, "az-IR", "")
	// Locales of the table and the root locale.
	f(t, "sr-XK", "")
	f(t, "en", "")
	f(t, "und-TW", "")
}
