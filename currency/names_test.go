package currency

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestNames ensures that [Code.Name] and [Code.PluralName] return the names
// of currencies as ICU does in testdata/names.txt.
func TestNames(t *testing.T) {
	file, err := os.Open("testdata/names.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	categories := [...]string{"zero", "one", "two", "few", "many", "other"}
	lines, unknown := 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale and a currency, then its display name and its names
		// in the plural categories.
		fields := strings.Split(line, "\t")
		if len(fields) != 3+len(categories) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		// ICU knows a few codes that the validity data of CLDR lacks, such as CNX.
		c, err := Parse(fields[1])
		if err != nil {
			unknown++
			continue
		}
		test.RequireEqual(t, fields[2], c.Name(tag), "%s %s", tag, c)
		for i, category := range categories {
			test.RequireEqual(t,
				fields[3+i],
				c.PluralName(tag, category),
				"%s %s %s", tag, c, category)
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 5000 || unknown > 100 {
		t.Fatalf("%d test lines, %d of unknown codes", lines, unknown)
	}
}

// TestName ensures that [Code.Name] and [Code.PluralName] fall back
// as ICU does, for any tag and category.
func TestName(t *testing.T) {
	f := func(t *testing.T, c Code, tag, category, name, pluralName string) {
		t.Helper()
		l := locale.MustParse(tag)
		test.RequireEqual(t, name, c.Name(l), tag, c)
		test.RequireEqual(t, pluralName, c.PluralName(l, category), tag, c, category)
	}

	f(t, USD, "en", plural.One, "US Dollar", "US dollar")
	f(t, USD, "en", plural.Other, "US Dollar", "US dollars")
	f(t, XXX, "en", plural.One, "Unknown Currency", "(unknown unit of currency)")
	// A category without a name falls back to other.
	f(t, USD, "en", plural.Few, "US Dollar", "US dollars")
	f(t, USD, "en", "", "US Dollar", "US dollars")
	f(t, USD, "ru", plural.Many, "доллар США", "долларов США")
	f(t, USD, "ru", plural.Zero, "доллар США", "доллара США")
	// en-IN inherits from its parent en-001, not from en.
	f(t, RUB, "en", plural.One, "Russian Ruble", "Russian ruble")
	f(t, RUB, "en-IN", plural.One, "Russian Rouble", "Russian rouble")
	// The likely script of sr-ME is Latn.
	f(t, EUR, "sr-ME", plural.One, "evro", "evro")
	f(t, EUR, "sr-RS", plural.One, "евро", "евро")
	f(t, EUR, "zh-TW", plural.Other, "歐元", "歐元")
	// The root and unknown locales give the code.
	f(t, USD, "und", plural.One, "USD", "USD")
	f(t, USD, "qaa", plural.One, "USD", "USD")
	// Variants and extensions don't matter.
	f(t, USD, "de-CH-1901-u-ca-buddhist", plural.One, "US-Dollar", "US-Dollar")
}

// TestNameAllocs ensures that the names of a code don't allocate.
func TestNameAllocs(t *testing.T) {
	tag := locale.MustParse("en-CA-u-ca-buddhist")
	allocs := testing.AllocsPerRun(100, func() {
		_ = USD.Name(tag)
		_ = USD.PluralName(tag, plural.One)
		_ = USD.PluralName(tag, plural.Few)
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkName measures [Code.Name] and [Code.PluralName] for a locale
// with the names and a tag that finds them through its parents.
func BenchmarkName(b *testing.B) {
	for _, s := range [...]string{"en", "en-CA-1901"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = USD.Name(tag)
				_ = USD.PluralName(tag, plural.Other)
			}
		})
	}
}
