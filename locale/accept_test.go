package locale

import (
	"fmt"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestParseAcceptLanguage ensures that ParseAcceptLanguage returns the tags
// of the well-formed entries by descending weight.
func TestParseAcceptLanguage(t *testing.T) {
	f := func(t *testing.T, header string, expect ...string) {
		t.Helper()
		test.RequireEqual(t,
			strings.Join(expect, " "),
			joinTags(ParseAcceptLanguage(header)),
			"%q", header)
	}

	f(t, "")
	f(t, "en", "en")
	f(t, "fr-CH, fr;q=0.9, en;q=0.8, de;q=0.7, *;q=0.5", "fr-CH", "fr", "en", "de")
	// The example of RFC 9110.
	f(t, "da, en-gb;q=0.8, en;q=0.7", "da", "en-GB", "en")
	f(t, "en;q=0.5, de, fr;q=0.8", "de", "fr", "en")
	// Entries of the same weight keep their order.
	f(t, "de;q=0.5, fr;q=0.5, en, it;q=0.5", "en", "de", "fr", "it")
	f(t, "en;q=1, de;q=1., fr;q=1.000, it;q=0.001, es;q=0, pt;q=0.000",
		"en", "de", "fr", "it")
	f(t, "en;q=0.1, de;q=0.01, fr;q=0.11, it;q=0.", "fr", "en", "de")
	f(t, "en;Q=0.5, de", "de", "en")
	f(t, " en-US \t;\tq=0.5 ,\tde ", "de", "en-US")
	f(t, ",, en ,,", "en")
	f(t, "*", "")
	f(t, "*;q=0.5, en;q=0.1", "en")
	// Tags are canonical.
	f(t, "iw-il, en_us, zh-hant-tw", "he-IL", "en-US", "zh-Hant-TW")
	// Ill-formed entries are skipped.
	f(t, "en;q=2, de;q=1.001, fr;q=0.5555, it;q=.5, es;q=a, pt;q=0.5x, ru;q=-1, zh", "zh")
	f(t, "en;level=1, de;q=0.5;x=1, fr;q, it;q=, es;=0.5, pt; q = 0.5, zh;q=0.5", "zh")
	f(t, "en US, e, -, en-*, ;q=0.5, zh", "zh")
	f(t, "en"+manyVariants(33)+", zh", "zh")
}

// TestParseAcceptLanguageMany ensures that ParseAcceptLanguage sorts more
// entries than AppendAcceptLanguage has room for without allocating.
func TestParseAcceptLanguageMany(t *testing.T) {
	var header, expect []string
	for i := range 100 {
		// Weights repeat: the entries i and i+50 have the same weight.
		header = append(header, fmt.Sprintf("x-%03d;q=0.%03d", i, 999-i%50))
		if i < 50 {
			expect = append(expect, fmt.Sprintf("und-x-%03d und-x-%03d", i, i+50))
		}
	}
	test.RequireEqual(t,
		strings.Join(expect, " "),
		joinTags(ParseAcceptLanguage(strings.Join(header, ","))))
}

// TestAppendAcceptLanguage ensures that AppendAcceptLanguage appends to tags.
func TestAppendAcceptLanguage(t *testing.T) {
	tags := AppendAcceptLanguage([]Tag{Root}, "de;q=0.5, en")
	test.RequireEqual(t, "und en de", joinTags(tags))
}

// joinTags returns tags joined by " ".
func joinTags(tags []Tag) string {
	s := make([]string, len(tags))
	for i, t := range tags {
		s[i] = t.String()
	}
	return strings.Join(s, " ")
}

// TestAcceptLanguageAllocs ensures that AppendAcceptLanguage doesn't allocate
// if tags has room and the header has at most 16 entries,
// and that ParseAcceptLanguage allocates only the tags.
func TestAcceptLanguageAllocs(t *testing.T) {
	for _, header := range [...]string{
		"",
		"en-US,en;q=0.9",
		"fr-CH, fr;q=0.9, en;q=0.8, de;q=0.7, *;q=0.5",
		"a1, b2;q=0.1, en, de-DE, fr, it, es, pt, ru, ja, zh, ko, ar, hi, nl, sv",
	} {
		var buf [16]Tag
		allocs := testing.AllocsPerRun(100, func() {
			_ = AppendAcceptLanguage(buf[:0], header)
		})
		test.RequireEqual(t, 0.0, allocs, "%q", header)
		expect := 1.0
		if header == "" {
			expect = 0
		}
		allocs = testing.AllocsPerRun(100, func() { _ = ParseAcceptLanguage(header) })
		test.RequireEqual(t, expect, allocs, "%q", header)
	}
}

// FuzzParseAcceptLanguage ensures that ParseAcceptLanguage returns tags
// of the entries of any header in canonical form.
func FuzzParseAcceptLanguage(f *testing.F) {
	for _, s := range [...]string{
		"", "en", "fr-CH, fr;q=0.9, en;q=0.8, de;q=0.7, *;q=0.5",
		"en;q=2, de;q=1.001, fr;q=0.5555", " en-US \t;\tq=0.5 ,\tde ",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		tags := ParseAcceptLanguage(s)
		test.RequireTrue(t, len(tags) <= strings.Count(s, ",")+1, "%q", s)
		for _, tag := range tags {
			again, err := Parse(tag.String())
			test.RequireNoErr(t, err, "%q: %s", s, tag)
			test.RequireEqual(t, tag, again, "%q", s)
		}
	})
}

// BenchmarkAppendAcceptLanguage measures AppendAcceptLanguage.
func BenchmarkAppendAcceptLanguage(b *testing.B) {
	for _, header := range [...]string{
		"en",
		"en-US,en;q=0.9",
		"fr-CH, fr;q=0.9, en;q=0.8, de;q=0.7, *;q=0.5",
	} {
		b.Run(header, func(b *testing.B) {
			var buf [16]Tag
			for b.Loop() {
				_ = AppendAcceptLanguage(buf[:0], header)
			}
		})
	}
}
