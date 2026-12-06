package locale

import (
	"bufio"
	"cmp"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestMaximize ensures that Maximize adds the likely subtags of CLDR.
func TestMaximize(t *testing.T) {
	// f checks that tag maximizes to expect.
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, MustParse(tag).Maximize().String(), "%s", tag)
	}

	f(t, "en", "en-Latn-US")
	f(t, "zh-TW", "zh-Hant-TW")
	f(t, "zh-Hant", "zh-Hant-TW")
	f(t, "zh-HK", "zh-Hant-HK")
	f(t, "sr-ME", "sr-Latn-ME")
	f(t, "und-AF", "fa-Arab-AF")
	f(t, "und-Cyrl", "ru-Cyrl-RU")
	f(t, "und", "en-Latn-US")
	f(t, "und-419", "es-Latn-419")
	// Existing subtags stay.
	f(t, "en-Cyrl", "en-Cyrl-US")
	f(t, "en-AQ", "en-Latn-AQ")
	f(t, "sr-Latn-ME", "sr-Latn-ME")
	// Zzzz and ZZ mean unknown.
	f(t, "und-Zzzz-ZZ", "en-Latn-US")
	f(t, "zh-Zzzz-TW", "zh-Hant-TW")
	// Canonicalization comes first.
	f(t, "iw", "he-Hebr-IL")
	f(t, "sh", "sr-Latn-RS")
	// Variants and extensions stay.
	f(t, "de-CH-1996-u-co-phonebk", "de-Latn-CH-1996-u-co-phonebk")
	f(t, "x-abc", "en-Latn-US-x-abc")
	// Tags without likely subtags stay.
	f(t, "qaa", "qaa")
	f(t, "qaa-Zzzz-ZZ", "qaa-Zzzz-ZZ")
	f(t, "afa-Latn", "afa-Latn")
	f(t, "abcde", "abcde")
}

// TestMinimize ensures that Minimize removes the likely subtags of CLDR.
func TestMinimize(t *testing.T) {
	// f checks that tag minimizes to expect.
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, MustParse(tag).Minimize().String(), "%s", tag)
	}

	f(t, "en-Latn-US", "en")
	f(t, "en-US", "en")
	f(t, "en", "en")
	f(t, "zh-Hans-CN", "zh")
	f(t, "sr-Latn-RS", "sr-Latn")
	f(t, "sr-Latn-ME", "sr-ME")
	f(t, "und-AF", "fa-AF")
	f(t, "und", "en")
	// The region wins over the script.
	f(t, "zh-Hant-TW", "zh-TW")
	f(t, "zh-Hant", "zh-TW")
	// Subtags that aren't likely stay.
	f(t, "en-Cyrl-US", "en-Cyrl")
	f(t, "en-AQ", "en-AQ")
	f(t, "en-Cyrl-AQ", "en-Cyrl-AQ")
	// und-Cpmn-CY (undeciphered Cypro-Minoan in Cyprus) has no language.
	f(t, "und-Cpmn-CY", "und-Cpmn")
	// Zzzz and ZZ mean unknown.
	f(t, "en-Zzzz-ZZ", "en")
	// Variants and extensions stay.
	f(t, "de-Latn-CH-1996-u-co-phonebk", "de-CH-1996-u-co-phonebk")
	f(t, "x-abc", "en-x-abc")
	// Tags without likely subtags stay.
	f(t, "qaa", "qaa")
	f(t, "qaa-Latn-US", "qaa-Latn-US")
	f(t, "qaa-Zzzz-ZZ", "qaa-Zzzz-ZZ")
}

// TestLikelyConformance ensures that Maximize and Minimize conform to CLDR's
// test data of likely subtags.
func TestLikelyConformance(t *testing.T) {
	file, err := os.Open("testdata/likelySubtags.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) != 4 {
			t.Fatalf("line %q", line)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		// The fields are the input, the maximized tag, the minimized one when
		// the script wins and when the region wins. An empty field equals the one
		// before.
		input, maximized := fields[0], fields[1]
		minimized := cmp.Or(fields[3], fields[2], fields[1])
		tag, err := Parse(input)
		test.RequireNoErr(t, err, "%s", input)
		if maximized == "FAIL" {
			// Maximize and Minimize return the tag unchanged on failure.
			maximized, minimized = tag.String(), tag.String()
		}
		test.RequireEqual(t, maximized, tag.Maximize().String(), "%s", input)
		test.RequireEqual(t, minimized, tag.Minimize().String(), "%s", input)
		lines++
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestLikelyTables ensures that the tables of likely subtags are sorted
// and hold canonical language identifiers with a script and a region.
func TestLikelyTables(t *testing.T) {
	l := likelySubtags
	test.RequireEqual(t, 0, len(l.records)%l.width)
	prev := ""
	for i := 0; i < len(l.records); i += l.width {
		key := l.records[i : i+l.keyWidth]
		test.RequireTrue(t, prev < key, "%q after %q", key, prev)
		prev = key
	}
	for i := 1; i < len(likelyLanguages); i++ {
		test.RequireTrue(t, likelyLanguages[i-1].language < likelyLanguages[i].language,
			"%d", i)
	}
	// check checks that id is canonical and has a script and a region.
	// A few lack a language, such as und-Cpmn-CY (undeciphered Cypro-Minoan in Cyprus).
	check := func(t *testing.T, id languageID) {
		t.Helper()
		tag := Tag{id: id}
		test.RequireTrue(t, id.script != "" && id.region != "", "%s", tag)
		again, err := Parse(tag.String())
		test.RequireNoErr(t, err, "%s", tag)
		test.RequireEqual(t, tag, again)
	}
	w := likelySubtags.keyWidth - 4 - 3
	// more holds the languages that likelyLanguages marks as in likelySubtags.
	more := make(map[string]bool)
	for _, l := range likelyLanguages {
		// Unpack the 3 slots of 5 bits that packSlots fills.
		var b []byte
		for shift := 10; shift >= 0; shift -= 5 {
			if c := byte(l.language >> shift & 31); c != 0 {
				b = append(b, 'a'-1+c)
			}
		}
		language := string(b)
		test.RequireEqual(t, uint64(l.language), packSlots(0, language, 3))
		id, ok := likely(languageID{language: language})
		test.RequireTrue(t, ok, "%s", language)
		test.RequireEqual(t, language, id.language)
		check(t, id)
		if l.subtags>>15 != 0 {
			more[language] = true
		}
	}
	seen := make(map[string]bool)
	for i := 0; i < len(likelySubtags.records); i += likelySubtags.width {
		r := likelySubtags.records[i : i+likelySubtags.width]
		key := languageID{
			language: strings.TrimRight(r[:w], " "),
			script:   strings.TrimSpace(r[w : w+4]),
			region:   strings.TrimSpace(r[w+4 : w+7]),
		}
		id, ok := likely(key)
		test.RequireTrue(t, ok, "%s", Tag{id: key})
		check(t, id)
		if key.language != "" {
			test.RequireTrue(t, more[key.language], "%s", Tag{id: key})
			seen[key.language] = true
		}
	}
	test.RequireEqual(t, len(more), len(seen))
}

// TestMaximizeAllocs ensures that Maximize doesn't allocate.
func TestMaximizeAllocs(t *testing.T) {
	for _, s := range [...]string{
		"en", "zh-TW", "und-AF", "und", "en-Latn-US", "qaa", "de-CH-1996-u-co-phonebk",
	} {
		tag := MustParse(s)
		allocs := testing.AllocsPerRun(100, func() { _ = tag.Maximize() })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// TestMinimizeAllocs ensures that Minimize doesn't allocate.
func TestMinimizeAllocs(t *testing.T) {
	for _, s := range [...]string{
		"en-Latn-US", "zh-Hant-TW", "und-AF", "und", "en", "qaa", "en-Cyrl-AQ",
		"de-Latn-CH-1996-u-co-phonebk",
	} {
		tag := MustParse(s)
		allocs := testing.AllocsPerRun(100, func() { _ = tag.Minimize() })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkMinimize measures Tag.Minimize.
func BenchmarkMinimize(b *testing.B) {
	for _, s := range [...]string{
		"en-Latn-US", "zh-Hant-TW", "und-AF", "en", "en-Cyrl-AQ",
	} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.Minimize()
			}
		})
	}
}

// BenchmarkMaximize measures Tag.Maximize.
func BenchmarkMaximize(b *testing.B) {
	for _, s := range [...]string{"en", "zh-TW", "und-AF", "en-Latn-US", "qaa"} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.Maximize()
			}
		})
	}
}
