package reltime

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
)

// requireFormat ensures that [Format.Format] and [Format.Append] write x as expect.
func requireFormat[T number.Value](
	t *testing.T, f Format, x T, expect string, msg ...any,
) {
	t.Helper()
	test.RequireEqual(t, expect, f.Format(x), msg...)
	test.RequireEqual(t, "x"+expect, string(f.Append([]byte("x"), x)), msg...)
}

// widths holds the constructors of the widths in testdata/reltime.txt by name.
var widths = map[string]func(locale.Tag, Unit) Format{
	"long": Long, "short": Short, "narrow": Narrow,
}

// units holds the units in testdata/reltime.txt by name.
var units = map[string]Unit{
	"year": Year, "quarter": Quarter, "month": Month, "week": Week,
	"day": Day, "hour": Hour, "minute": Minute, "second": Second,
}

// requireNumeric ensures that f writes x as expect with
// [Format.FormatNumeric] and [Format.AppendNumeric], as a float64 and,
// if x is an integer, as an int64.
func requireNumeric(t *testing.T, f Format, x float64, expect string, msg ...any) {
	t.Helper()
	test.RequireEqual(t, expect, f.FormatNumeric(x), msg...)
	test.RequireEqual(t, "x"+expect, string(f.AppendNumeric([]byte("x"), x)), msg...)
	// An int has no -0 and no infinities.
	if x == math.Trunc(x) && (x != 0 || !math.Signbit(x)) && !math.IsInf(x, 0) {
		test.RequireEqual(t, expect, f.FormatNumeric(int64(x)), msg...)
	}
}

// TestICU ensures that the formats write relative times as ICU does
// in testdata/reltime.txt.
func TestICU(t *testing.T) {
	file, err := os.Open("testdata/reltime.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale, a width, a unit, Format of -2 to 2,
		// and offsets with FormatNumeric of each.
		v := strings.Split(line, "\t")
		newFormat, ok := widths[v[1]]
		u, ok2 := units[v[2]]
		if !ok || !ok2 || len(v) < 8 || (len(v)-8)%2 != 0 {
			t.Fatalf("line %q", line)
		}
		f := newFormat(locale.MustParse(v[0]), u)
		for i, expect := range v[3:8] {
			x := i - 2
			test.RequireEqual(t, expect, f.Format(x), "%q %d", line, x)
			test.RequireEqual(t, expect, f.Format(float64(x)), "%q %d", line, x)
			test.RequireEqual(t,
				"x"+expect,
				string(f.Append([]byte("x"), x)),
				"%q %d", line, x)
		}
		for i := 8; i < len(v); i += 2 {
			x, err := strconv.ParseFloat(v[i], 64)
			test.RequireNoErr(t, err, "%q", line)
			requireNumeric(t, f, x, v[i+1], "%q %s", line, v[i])
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 9000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestFormat ensures that [Format.Format] writes phrases for x within 0.005 of
// -2 to 2 and that it and [Format.FormatNumeric] write other numbers as ICU does.
func TestFormat(t *testing.T) {
	f := func(t *testing.T, tag string, newFormat func(locale.Tag, Unit) Format,
		u Unit, x float64, expect string,
	) {
		t.Helper()
		requireFormat(t, newFormat(locale.MustParse(tag), u), x, expect, "%s %v", tag, x)
	}
	f(t, "en", Long, Day, 1.004, "tomorrow")
	f(t, "en", Long, Day, -0.996, "yesterday")
	f(t, "en", Long, Day, 1.006, "in 1.006 days")
	f(t, "en", Long, Day, math.Copysign(0, -1), "today")
	f(t, "de", Long, Day, 2.0049, "übermorgen")
	f(t, "de", Long, Day, 2.006, "in 2,006 Tagen")
	f(t, "en", Long, Hour, 0, "this hour")
	f(t, "en", Long, Hour, -1, "1 hour ago")
	f(t, "en", Long, Minute, 0, "this minute")
	f(t, "en", Long, Second, 1, "in 1 second")
	f(t, "en", Long, Year, math.NaN(), "in NaN years")
	// ICU ignores the phrase of 3 in gd.
	f(t, "gd", Long, Day, 3, "an ceann 3 làithean")
	f(t, "gd", Long, Day, -3, "3 làithean air ais")

	n := func(t *testing.T, tag string, u Unit, x float64, expect string) {
		t.Helper()
		requireNumeric(t, Long(locale.MustParse(tag), u), x, expect, "%s %v", tag, x)
	}
	n(t, "en", Day, math.Copysign(0, -1), "0 days ago")
	n(t, "en", Day, 0, "in 0 days")
	n(t, "en", Day, 0.1234, "in 0.123 days")
	n(t, "en", Day, 0.0005, "in 0 days")
	n(t, "en", Day, 1234.5678, "in 1,234.568 days")
	n(t, "en", Year, math.NaN(), "in NaN years")
	n(t, "en", Year, math.Inf(1), "in ∞ years")
	n(t, "en", Year, math.Inf(-1), "∞ years ago")
	n(t, "ar", Year, math.NaN(), "خلال ليس\u00a0رقمًا سنة")
	n(t, "ar", Year, math.Inf(-1), "قبل ∞ سنة")
	n(t, "en-IN", Day, 1234567, "in 12,34,567 days")
	n(t, "ar-EG", Day, 1234567, "خلال ١٬٢٣٤٬٥٦٧ يومًا")
	n(t, "ar-EG-u-nu-latn", Day, 12, "خلال 12 يومًا")
	n(t, "fr", Day, 1000000, "dans 1\u202f000\u202f000 jours")
	n(t, "pl", Day, 1.5, "za 1,5 dnia")
	n(t, "lv", Year, 0, "pēc 0 gadiem")
	// Some patterns lack {0}.
	n(t, "ar", Day, 1, "خلال يوم واحد")
	n(t, "cy", Day, 1, "ymhen diwrnod")
	n(t, "he", Day, 2, "בעוד יומיים (2)")
}

// TestFormatTypes ensures that the formats write each type of number in full,
// even where float64 can't hold it.
func TestFormatTypes(t *testing.T) {
	f := Long(locale.MustParse("en"), Day)
	test.RequireEqual(t,
		"9,223,372,036,854,775,808 days ago",
		f.Format(int64(math.MinInt64)))
	test.RequireEqual(t,
		"in 18,446,744,073,709,551,615 days",
		f.Format(uint64(math.MaxUint64)))
	test.RequireEqual(t, "128 days ago", f.Format(int8(math.MinInt8)))
	test.RequireEqual(t, "in 255 days", f.FormatNumeric(uint8(255)))
	test.RequireEqual(t, "in 1 day", f.FormatNumeric(uint(1)))
	requireFormat(t, f, uint8(1), "tomorrow")
	requireFormat(t, f, float32(-1), "yesterday")
	requireFormat(t, f, float32(-1.5), "1.5 days ago")
	test.RequireEqual(t, "1 day ago", f.FormatNumeric(float32(-1)))
}

// TestZero ensures that the zero [Format] formats years in [locale.Root].
func TestZero(t *testing.T) {
	var f Format
	requireFormat(t, f, int64(-1), "last year")
	requireNumeric(t, f, 5, "+5 y")
	requireNumeric(t, f, -1.5, "-1.5 y")
}

// TestLookup ensures that tags take the relative times of their nearest parent
// with relative times and that extensions and private use don't matter.
func TestLookup(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		l, _ := lookup(locale.MustParse(tag))
		expectL, _ := lookup(locale.MustParse(expect))
		test.RequireEqual(t, expectL, l, "%s", tag)
	}
	f(t, "en-US", "en")
	f(t, "es-JP", "es-419")
	f(t, "pt-FR", "pt-PT")
	f(t, "de-CH-1996", "de")
	f(t, "zh-HK", "zh-Hant-HK")
	f(t, "sr-ME", "sr-Latn-ME")
	f(t, "zh-Hant-HK-u-nu-hanidec", "zh-Hant-HK")
	f(t, "sr-Latn-RS", "sr-Latn")
	f(t, "xyz", "und")
	f(t, "de-XY", "de")
	// [locale.Parse] replaces iw with he.
	f(t, "iw", "he")
	f(t, "fr-CA-x-private", "fr-CA")
	f(t, "es-u-va-posix", "es")

	requireFormat(t, Long(locale.MustParse("sr-ME"), Day), int64(3), "za 3 dana")
	requireFormat(t, Long(locale.MustParse("zh-HK"), Day), int64(-3), "3 日前")
	requireFormat(t, Long(locale.MustParse("zh-Hant-HK"), Day), int64(-3), "3 日前")
	requireFormat(t, Long(locale.MustParse("pt-FR"), Day), int64(3), "dentro de 3 dias")
	requireFormat(t, Long(locale.MustParse("pt"), Day), int64(3), "em 3 dias")
}

// TestAllocs ensures that [Long], [Format.Append] and [Format.AppendNumeric]
// don't allocate and that [Format.Format] allocates once.
func TestAllocs(t *testing.T) {
	tags := []locale.Tag{
		locale.MustParse("en"), locale.MustParse("de-CH-1996"),
		locale.MustParse("ar-EG-u-nu-latn"), locale.MustParse("xyz"),
	}
	buf := make([]byte, 0, 64)
	allocs := testing.AllocsPerRun(100, func() {
		for _, tag := range tags {
			f := Long(tag, Day)
			buf = f.Append(buf[:0], -1)
			buf = f.Append(buf[:0], 1.5)
			buf = f.AppendNumeric(buf[:0], int64(-3))
			buf = f.For(casing.SentenceStart).Append(buf[:0], -1)
		}
	})
	test.RequireEqual(t, 0.0, allocs)
	f := Long(locale.MustParse("en"), Day)
	var s string
	allocs = testing.AllocsPerRun(100, func() { s = f.Format(-3) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "3 days ago", s)
}

// BenchmarkLong measures [Long] of en and of de-CH-1996, which takes the
// relative times of de.
func BenchmarkLong(b *testing.B) {
	for _, tag := range [...]string{"en", "de-CH-1996"} {
		b.Run(tag, func(b *testing.B) {
			l := locale.MustParse(tag)
			for b.Loop() {
				_ = Long(l, Day)
			}
		})
	}
}

// BenchmarkFormat measures [Format.Format] and [Format.Append] of a phrase,
// an int and a float in en.
func BenchmarkFormat(b *testing.B) {
	f := Long(locale.MustParse("en"), Day)
	for _, x := range [...]float64{-1, -3, 1.5} {
		b.Run(strconv.FormatFloat(x, 'g', -1, 64), func(b *testing.B) {
			b.Run("Format", func(b *testing.B) {
				for b.Loop() {
					_ = f.Format(x)
				}
			})
			b.Run("Append", func(b *testing.B) {
				buf := make([]byte, 0, 64)
				for b.Loop() {
					buf = f.Append(buf[:0], x)
				}
			})
		})
	}
}
