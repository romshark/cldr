package quote

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestMarksICU ensures that [MarksOf] matches ICU on testdata/marks.txt.
func TestMarksICU(t *testing.T) {
	file, err := os.Open("testdata/marks.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			t.Fatalf("line %q", line)
		}
		test.RequireEqual(t,
			Marks{fields[1], fields[2], fields[3], fields[4]},
			MarksOf(locale.MustParse(fields[0])),
			"%s", fields[0])
		count++
	}
	test.RequireNoErr(t, s.Err())
	if count < 900 {
		t.Fatalf("only %d locales", count)
	}
}

// TestMarksOf ensures that [MarksOf] ignores extensions, and that tags missing
// from testdata/marks.txt inherit the marks of their parents.
func TestMarksOf(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		test.RequireEqual(t,
			MarksOf(locale.MustParse(expect)),
			MarksOf(locale.MustParse(tag)),
			"%s", tag)
	}
	f(t, "en-US", "und")
	f(t, "en-GB", "und")
	f(t, "de-AT", "de")
	f(t, "de-CH-1996", "de")
	f(t, "fr-BE", "fr")
	f(t, "pt-AO", "pt-PT")
	f(t, "es-MX", "es")
	// The parent of zh-TW is zh, and that of zh-Hant und.
	f(t, "zh-TW", "zh")
	f(t, "zh-Hant-TW", "zh-Hant")
	f(t, "zh-Hant-HK", "zh-Hant")
	f(t, "sr-Latn-BA", "sr-Latn")
	f(t, "xyz", "und")
	f(t, "de-XY", "de")
	// [locale.Parse] replaces iw with he.
	f(t, "iw", "he")
	f(t, "de-CH-u-co-phonebk", "de")
	f(t, "fr-CA-x-private", "fr-CA")
	f(t, "en-US-u-va-posix", "und")
}

// TestMarks ensures that [MarksOf] returns the marks of CLDR for a few locales.
func TestMarks(t *testing.T) {
	f := func(t *testing.T, tag string, expect Marks) {
		t.Helper()
		test.RequireEqual(t, expect, MarksOf(locale.MustParse(tag)), "%s", tag)
	}
	f(t, "und", Marks{"“", "”", "‘", "’"}) // “ ” ‘ ’
	f(t, "de", Marks{"„", "“", "‚", "‘"})  // „ “ ‚ ‘
	f(t, "fr", Marks{"«", "»", "«", "»"})
	f(t, "fr-CH", Marks{"«", "»", "‹", "›"}) // « » ‹ ›
	f(t, "ja", Marks{"「", "」", "『", "』"})
	f(t, "zh-Hant", Marks{"「", "」", "『", "』"})
}

// TestQuote ensures that [Marks.Quote] and [Marks.Append] add Start and End only.
func TestQuote(t *testing.T) {
	f := func(t *testing.T, m Marks, s, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, m.Quote(s))
		test.RequireEqual(t, "x"+expect, string(m.Append([]byte("x"), s)))
	}
	m := Marks{Start: "<", End: ">", AltStart: "[", AltEnd: "]"}
	f(t, m, "a", "<a>")
	f(t, m, "", "<>")
	f(t, m, "<a>", "<<a>>")
	f(t, m.Alternate(), "a", "[a]")
	f(t, Marks{}, "a", "a")
	f(t, MarksOf(locale.MustParse("ja")), "a", "「a」")
}

// TestAlternate ensures that [Marks.Alternate] swaps the main and alternate marks.
func TestAlternate(t *testing.T) {
	m := Marks{Start: "<", End: ">", AltStart: "[", AltEnd: "]"}
	test.RequireEqual(t,
		Marks{Start: "[", End: "]", AltStart: "<", AltEnd: ">"},
		m.Alternate())
	test.RequireEqual(t, m, m.Alternate().Alternate())
	test.RequireEqual(t,
		"<a [b <c>]>",
		m.Quote("a "+m.Alternate().Quote("b "+m.Alternate().Alternate().Quote("c"))))
}

// TestAllocs ensures that [MarksOf] and [Marks.Append] don't allocate.
func TestAllocs(t *testing.T) {
	tags := []locale.Tag{
		locale.MustParse("en"), locale.MustParse("de-CH"),
		locale.MustParse("fr-CA-u-nu-latn"), locale.MustParse("xyz"),
	}
	buf := make([]byte, 0, 64)
	allocs := testing.AllocsPerRun(100, func() {
		for _, tag := range tags {
			buf = MarksOf(tag).Append(buf[:0], "a")
		}
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkMarksOf measures [MarksOf] of tags in the table,
// and of de-CH-1996, which takes the marks of its parent de-CH.
func BenchmarkMarksOf(b *testing.B) {
	for _, tag := range [...]string{"en", "en-US", "de-CH-1996"} {
		b.Run(tag, func(b *testing.B) {
			l := locale.MustParse(tag)
			for b.Loop() {
				_ = MarksOf(l)
			}
		})
	}
}
