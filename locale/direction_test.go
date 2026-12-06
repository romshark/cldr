package locale

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestDirection ensures that Direction uses the script of the tag or its likely script.
func TestDirection(t *testing.T) {
	f := func(t *testing.T, tag string, expect Direction) {
		t.Helper()
		test.RequireEqual(t, expect, MustParse(tag).Direction(), "%s", tag)
	}

	f(t, "en", LeftToRight)
	f(t, "ar", RightToLeft)
	f(t, "he", RightToLeft)
	f(t, "fa-AF", RightToLeft)
	f(t, "dv", RightToLeft)
	f(t, "yi", RightToLeft)
	f(t, "ug", RightToLeft)
	f(t, "zh-TW", LeftToRight)
	f(t, "und", LeftToRight)
	f(t, "und-IL", RightToLeft)
	// The script wins over the language and region.
	f(t, "pa", LeftToRight)
	f(t, "pa-PK", RightToLeft)
	f(t, "pa-Guru-PK", LeftToRight)
	f(t, "az-Arab", RightToLeft)
	f(t, "ks-Deva", LeftToRight)
	f(t, "ff-Adlm", RightToLeft)
	f(t, "mn-Mong", LeftToRight)
	f(t, "en-Hebr", RightToLeft)
	// Canonicalization comes first.
	f(t, "iw", RightToLeft)
	// Variants of right-to-left scripts that scriptMetadata.json lacks.
	f(t, "ur-Aran", RightToLeft)
	f(t, "syr-Syre", RightToLeft)
	// Zzzz means unknown.
	f(t, "ar-Zzzz", RightToLeft)
	f(t, "en-Zzzz", LeftToRight)
	// Tags without a likely script.
	f(t, "qaa", LeftToRight)
	f(t, "qaa-Zzzz", LeftToRight)
	f(t, "und-Zyyy", LeftToRight)

	w, codes := rightToLeftScripts.width, rightToLeftScripts.codes
	for i := 0; i < len(codes); i += w {
		s := codes[i : i+w]
		test.RequireTrue(t, scripts.contains(s), "%s", s)
		f(t, "und-"+s, RightToLeft)
	}
}

// TestDirectionString ensures that String returns the values of the HTML attribute dir.
func TestDirectionString(t *testing.T) {
	test.RequireEqual(t, "ltr", LeftToRight.String())
	test.RequireEqual(t, "rtl", RightToLeft.String())
	test.RequireEqual(t, "Direction(2)", Direction(2).String())
}

// TestDirectionAllocs ensures that Direction doesn't allocate.
func TestDirectionAllocs(t *testing.T) {
	for _, s := range [...]string{"en", "ar-EG", "pa-PK", "az-Arab", "und", "qaa"} {
		tag := MustParse(s)
		allocs := testing.AllocsPerRun(100, func() { _ = tag.Direction() })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkDirection measures Tag.Direction.
func BenchmarkDirection(b *testing.B) {
	for _, s := range [...]string{"en", "ar-EG", "pa-PK", "az-Arab"} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.Direction()
			}
		})
	}
}
