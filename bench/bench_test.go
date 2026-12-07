package bench_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/locales"
	"github.com/go-playground/locales/ar"
	gpcurrency "github.com/go-playground/locales/currency"
	"github.com/go-playground/locales/cy"
	"github.com/go-playground/locales/de"
	"github.com/go-playground/locales/en"
	"github.com/go-playground/locales/en_IN"
	"github.com/go-playground/locales/fr"
	"github.com/go-playground/locales/it"
	"github.com/go-playground/locales/ja"
	"github.com/go-playground/locales/pl"
	"github.com/go-playground/locales/ru"
	xcollate "golang.org/x/text/collate"
	xcurrency "golang.org/x/text/currency"
	xplural "golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	xdisplay "golang.org/x/text/language/display"
	"golang.org/x/text/message"
	xnumber "golang.org/x/text/number"

	"github.com/romshark/cldr/bench/size"
	"github.com/romshark/cldr/collate"
	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

// Run the benchmarks and write README.md with their results, in the root
// of the module, with:
//
//	go run ./internal/cmd/genbench -bench
//
// Compare the libraries with:
//
//	go test -run=^$ -bench=. -benchmem -count=10 > bench.txt
//	benchstat -col /lib bench.txt
//
// Compare one case with:
//
//	go test -run=^$ -bench=Parse/tag=zh-Hant-TW -benchmem -count=10 > bench.txt
//	benchstat -col /lib bench.txt

// tags are common inputs of [locale.Parse].
var tags = [...]string{
	"en",
	"en-US",
	"pt-BR",
	"es-419",
	"zh-Hant-TW",
	// Lowercase, as some HTTP clients send them.
	"en-us",
	// Underscores, as in POSIX locales.
	"en_US",
}

// headers are common inputs of [locale.ParseAcceptLanguage].
var headers = [...]string{
	"en",
	"en-US,en;q=0.9",
	"de-DE,de;q=0.9,en-US;q=0.8,en;q=0.7,fr;q=0.6",
}

// desired are preferred locales, as in Accept-Language headers, that
// [locale.Matcher] and [language.Matcher] match alike to [size.Locales].
var desired = [...][]string{
	{"de"},
	{"de-CH"},
	{"es-419", "es"},
	// No supported locale is close to Swedish.
	{"sv-SE", "sv", "en-US", "en"},
}

// numbers are integers with locales, from English with two cardinal categories
// to Arabic with six.
var numbers = [...]struct {
	locale     string
	n          uint64
	translator locales.Translator
}{
	{"en", 1, en.New()},
	{"fr", 0, fr.New()},
	{"ru", 22, ru.New()},
	{"pl", 25, pl.New()},
	{"ar", 11, ar.New()},
}

// ordinals are integers with locales, from French with two ordinal categories
// to Welsh with six.
var ordinals = [...]struct {
	locale     string
	n          uint64
	translator locales.Translator
}{
	{"fr", 1, fr.New()},
	{"it", 11, it.New()},
	{"en", 22, en.New()},
	{"cy", 3, cy.New()},
}

// ranges are integer ranges with locales, from English, where every range is other,
// to Arabic, where 0–1 is zero.
var ranges = [...]struct {
	locale     string
	start, end uint64
	translator locales.Translator
}{
	{"en", 0, 1, en.New()},
	{"fr", 0, 1, fr.New()},
	{"ru", 2, 5, ru.New()},
	{"ar", 0, 1, ar.New()},
}

// forms are the categories of the forms of [xplural.Rules.MatchPlural].
var forms = [...]string{
	xplural.Other: plural.Other,
	xplural.Zero:  plural.Zero,
	xplural.One:   plural.One,
	xplural.Two:   plural.Two,
	xplural.Few:   plural.Few,
	xplural.Many:  plural.Many,
}

// decimals are locales whose decimal formats all three libraries agree on.
var decimals = [...]struct {
	locale     string
	translator locales.Translator
}{
	{"en", en.New()},
	{"de", de.New()},
	{"en-IN", en_IN.New()},
}

// currencies are currencies with locales that go-playground and cldr format alike.
// x/text puts the symbol first in every locale, as in € 1.234.567,89.
var currencies = [...]struct {
	locale     string
	code       string
	translator locales.Translator
	gp         gpcurrency.Type
}{
	{"en", "USD", en.New(), gpcurrency.USD},
	{"de", "EUR", de.New(), gpcurrency.EUR},
}

// dates are locales whose date and time formats go-playground and cldr agree on,
// except for zones. In English, go-playground writes pm. x/text has no date formats.
var dates = [...]struct {
	locale     string
	translator locales.Translator
}{
	{"de", de.New()},
	{"ja", ja.New()},
}

// formats are the date and time formats that the tests and benchmarks write,
// with their methods in [locales.Translator].
var formats = [...]struct {
	name   string
	format func(locale.Tag, datetime.Length) datetime.Format
	length datetime.Length
	gp     func(locales.Translator, time.Time) string
	// zone reports whether the format writes the zone, which go-playground writes
	// as Go's abbreviation, such as UTC, in every locale.
	zone bool
}{
	{"date=full", datetime.Date, datetime.Full, locales.Translator.FmtDateFull, false},
	{"date=short", datetime.Date, datetime.Short, locales.Translator.FmtDateShort, false},
	{"time=full", datetime.Time, datetime.Full, locales.Translator.FmtTimeFull, true},
	{"time=short", datetime.Time, datetime.Short, locales.Translator.FmtTimeShort, false},
}

// names are tags that x/text and cldr name alike in English. x/text names sr-Latn
// Serbo-Croatian, the name of sh, and writes English (Myanmar (Burma)) for en-MM.
var names = [...]string{"de", "de-CH", "fr-BE"}

// selfNames are tags that x/text and cldr name alike in themselves. x/text names
// only the language, such as français for fr-BE.
var selfNames = [...]string{"de", "de-CH"}

// comparisons are strings that x/text and cldr order alike in locales: by case,
// by accents, by script, and by their last letters after a long common prefix.
var comparisons = [...]struct{ locale, a, b string }{
	{"en", "apple", "Apple"},
	{"de", "Müller", "Mueller"},
	{"ja", "がっこう", "カタカナ"},
	{"zh", "中文", "漢字"},
	{"en", "The quick brown fox jumps", "The quick brown fox jumped"},
}

// instant is the time that the date and time tests and benchmarks write.
var instant = time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)

// sink keeps the compiler from dropping the strings that the benchmarks format.
var sink string

// amount is the number that the formatting tests and benchmarks write
// with 2 fraction digits.
const amount = 1234567.891

// TestParse ensures that [locale.Parse] and [language.Parse] return the same tags.
func TestParse(t *testing.T) {
	for _, s := range tags {
		x, err := language.Parse(s)
		test.RequireNoErr(t, err, "%q", s)
		l, err := locale.Parse(s)
		test.RequireNoErr(t, err, "%q", s)
		test.RequireEqual(t, x.String(), l.String(), "%q", s)
	}
}

// TestParseAcceptLanguage ensures that [locale.ParseAcceptLanguage]
// and [language.ParseAcceptLanguage] return the same tags.
func TestParseAcceptLanguage(t *testing.T) {
	for _, header := range headers {
		x, _, err := language.ParseAcceptLanguage(header)
		test.RequireNoErr(t, err, "%q", header)
		l := locale.ParseAcceptLanguage(header)
		test.RequireEqual(t, join(x), join(l), "%q", header)
	}
}

// TestMatch ensures that [locale.Matcher.Match] and [language.Matcher.Match]
// pick the same locale. Their confidence can differ: for es-419, es, cldr reports
// High for es-419, as ICU does, and x/text Exact for es.
func TestMatch(t *testing.T) {
	m := locale.NewMatcher(parse(size.Locales[:], locale.MustParse)...)
	xm := language.NewMatcher(parse(size.Locales[:], language.MustParse))
	for _, d := range desired {
		i, _, _ := m.Match(parse(d, locale.MustParse)...)
		_, xi, _ := xm.Match(parse(d, language.MustParse)...)
		test.RequireEqual(t, size.Locales[xi], size.Locales[i], "%q", d)
	}
}

// TestCardinal ensures that [plural.LocaleFuncs], [xplural.Rules.MatchPlural]
// and [locales.Translator.CardinalPluralRule] select the same categories.
func TestCardinal(t *testing.T) {
	for _, c := range numbers {
		cardinal, _ := plural.LocaleFuncs(locale.MustParse(c.locale))
		expect := cardinal(plural.Operands{I: c.n})
		tag := language.MustParse(c.locale)
		form := xplural.Cardinal.MatchPlural(tag, int(c.n), 0, 0, 0, 0)
		test.RequireEqual(t, expect, forms[form], "%s %d", c.locale, c.n)
		rule := c.translator.CardinalPluralRule(float64(c.n), 0)
		test.RequireEqual(t,
			expect,
			strings.ToLower(rule.String()),
			"%s %d", c.locale, c.n)
	}
}

// TestOrdinal ensures that [plural.LocaleFuncs], [xplural.Rules.MatchPlural]
// and [locales.Translator.OrdinalPluralRule] select the same categories.
func TestOrdinal(t *testing.T) {
	for _, c := range ordinals {
		_, ordinal := plural.LocaleFuncs(locale.MustParse(c.locale))
		expect := ordinal(plural.Operands{I: c.n})
		tag := language.MustParse(c.locale)
		form := xplural.Ordinal.MatchPlural(tag, int(c.n), 0, 0, 0, 0)
		test.RequireEqual(t, expect, forms[form], "%s %d", c.locale, c.n)
		rule := c.translator.OrdinalPluralRule(float64(c.n), 0)
		test.RequireEqual(t,
			expect,
			strings.ToLower(rule.String()),
			"%s %d", c.locale, c.n)
	}
}

// TestRange ensures that [plural.LocaleRangeFunc]
// and [locales.Translator.RangePluralRule] select the same categories.
func TestRange(t *testing.T) {
	for _, c := range ranges {
		tag := locale.MustParse(c.locale)
		cardinal, _ := plural.LocaleFuncs(tag)
		expect := plural.LocaleRangeFunc(tag)(
			cardinal(plural.Operands{I: c.start}),
			cardinal(plural.Operands{I: c.end}))
		rule := c.translator.RangePluralRule(float64(c.start), 0, float64(c.end), 0)
		test.RequireEqual(t,
			expect,
			strings.ToLower(rule.String()),
			"%s %d–%d", c.locale, c.start, c.end)
	}
}

// TestDecimal ensures that [number.Format.FormatFloat], [locales.Translator.FmtNumber]
// and [message.Printer.Sprint] of [xnumber.Decimal] write the same number.
func TestDecimal(t *testing.T) {
	for _, c := range decimals {
		expect := c.translator.FmtNumber(amount, 2)
		p := message.NewPrinter(language.MustParse(c.locale))
		test.RequireEqual(t, expect, p.Sprint(xnumber.Decimal(amount, xnumber.Scale(2))))
		f := number.Decimal(locale.MustParse(c.locale)).WithFractionDigits(2, 2)
		s, _ := f.FormatFloat(amount)
		test.RequireEqual(t, expect, s, c.locale)
	}
}

// TestCurrency ensures that [number.Currency] and [locales.Translator.FmtCurrency]
// write the same amount.
func TestCurrency(t *testing.T) {
	for _, c := range currencies {
		expect := c.translator.FmtCurrency(amount, 2, c.gp)
		f := number.Currency(locale.MustParse(c.locale), currency.MustParse(c.code))
		s, _ := f.FormatFloat(amount)
		test.RequireEqual(t, expect, s, c.locale)
	}
}

// TestDate ensures that [datetime.Format.Format] writes the same dates and times
// as [locales.Translator.FmtDateFull] and its siblings.
func TestDate(t *testing.T) {
	for _, c := range dates {
		for _, f := range formats {
			if f.zone {
				continue
			}
			expect := f.gp(c.translator, instant)
			s := f.format(locale.MustParse(c.locale), f.length).Format(instant)
			test.RequireEqual(t, expect, s, "%s %s", c.locale, f.name)
		}
	}
}

// TestName ensures that [display.Namer.Name] and [display.Self] name tags
// as [xdisplay.Tags] and [xdisplay.Self] do.
func TestName(t *testing.T) {
	en := display.In(locale.MustParse("en"))
	xen := xdisplay.Tags(language.English)
	for _, s := range names {
		test.RequireEqual(t,
			xen.Name(language.MustParse(s)),
			en.Name(locale.MustParse(s)),
			s)
	}
	for _, s := range selfNames {
		test.RequireEqual(t,
			xdisplay.Self.Name(language.MustParse(s)),
			display.Self(locale.MustParse(s)),
			s)
	}
}

// TestCompare ensures that [collate.Collator.Compare] and
// [xcollate.Collator.CompareString] order the comparisons alike.
func TestCompare(t *testing.T) {
	for _, c := range comparisons {
		x := xcollate.New(language.MustParse(c.locale))
		l := collate.New(locale.MustParse(c.locale))
		test.RequireEqual(t, x.CompareString(c.a, c.b), l.Compare(c.a, c.b),
			"%s: %q, %q", c.locale, c.a, c.b)
	}
}

// join returns tags joined by " ".
func join[T interface{ String() string }](tags []T) string {
	s := make([]string, len(tags))
	for i, t := range tags {
		s[i] = t.String()
	}
	return strings.Join(s, " ")
}

// parse returns the tags that mustParse parses from s.
func parse[T any](s []string, mustParse func(string) T) []T {
	tags := make([]T, len(s))
	for i, s := range s {
		tags[i] = mustParse(s)
	}
	return tags
}

// BenchmarkParse compares [locale.Parse] with [language.Parse].
func BenchmarkParse(b *testing.B) {
	for _, s := range tags {
		b.Run("tag="+s, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				for b.Loop() {
					_, _ = language.Parse(s)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				for b.Loop() {
					_, _ = locale.Parse(s)
				}
			})
		})
	}
}

// BenchmarkParseAcceptLanguage compares [locale.AppendAcceptLanguage]
// with [language.ParseAcceptLanguage].
func BenchmarkParseAcceptLanguage(b *testing.B) {
	for _, header := range headers {
		entries := strings.Count(header, ",") + 1
		b.Run("entries="+strconv.Itoa(entries), func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				for b.Loop() {
					_, _, _ = language.ParseAcceptLanguage(header)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				tags := make([]locale.Tag, 0, entries)
				for b.Loop() {
					tags = locale.AppendAcceptLanguage(tags[:0], header)
				}
			})
		})
	}
}

// BenchmarkMatch compares [locale.Matcher.Match] with [language.Matcher.Match]
// in [size.Locales].
func BenchmarkMatch(b *testing.B) {
	for _, d := range desired {
		b.Run("desired="+strings.Join(d, ","), func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				m := language.NewMatcher(parse(size.Locales[:], language.MustParse))
				tags := parse(d, language.MustParse)
				for b.Loop() {
					_, _, _ = m.Match(tags...)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				m := locale.NewMatcher(parse(size.Locales[:], locale.MustParse)...)
				tags := parse(d, locale.MustParse)
				for b.Loop() {
					_, _, _ = m.Match(tags...)
				}
			})
		})
	}
}

// BenchmarkNewMatcher compares [locale.NewMatcher] with [language.NewMatcher]
// of [size.Locales], which [BenchmarkMatch] calls before the timing.
func BenchmarkNewMatcher(b *testing.B) {
	b.Run("lib=x-text", func(b *testing.B) {
		tags := parse(size.Locales[:], language.MustParse)
		for b.Loop() {
			_ = language.NewMatcher(tags)
		}
	})
	b.Run("lib=cldr", func(b *testing.B) {
		tags := parse(size.Locales[:], locale.MustParse)
		for b.Loop() {
			_ = locale.NewMatcher(tags...)
		}
	})
}

// BenchmarkCardinal compares the cardinal functions of [plural.LocaleFuncs]
// with [xplural.Rules.MatchPlural] and [locales.Translator.CardinalPluralRule].
func BenchmarkCardinal(b *testing.B) {
	for _, c := range numbers {
		name := "locale=" + c.locale + "/n=" + strconv.FormatUint(c.n, 10)
		b.Run(name, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				tag := language.MustParse(c.locale)
				for b.Loop() {
					_ = xplural.Cardinal.MatchPlural(tag, int(c.n), 0, 0, 0, 0)
				}
			})
			b.Run("lib=go-playground", func(b *testing.B) {
				for b.Loop() {
					_ = c.translator.CardinalPluralRule(float64(c.n), 0)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				cardinal, _ := plural.LocaleFuncs(locale.MustParse(c.locale))
				for b.Loop() {
					_ = cardinal(plural.Operands{I: c.n})
				}
			})
		})
	}
}

// BenchmarkOrdinal compares the ordinal functions of [plural.LocaleFuncs]
// with [xplural.Rules.MatchPlural] and [locales.Translator.OrdinalPluralRule].
func BenchmarkOrdinal(b *testing.B) {
	for _, c := range ordinals {
		name := "locale=" + c.locale + "/n=" + strconv.FormatUint(c.n, 10)
		b.Run(name, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				tag := language.MustParse(c.locale)
				for b.Loop() {
					_ = xplural.Ordinal.MatchPlural(tag, int(c.n), 0, 0, 0, 0)
				}
			})
			b.Run("lib=go-playground", func(b *testing.B) {
				for b.Loop() {
					_ = c.translator.OrdinalPluralRule(float64(c.n), 0)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				_, ordinal := plural.LocaleFuncs(locale.MustParse(c.locale))
				for b.Loop() {
					_ = ordinal(plural.Operands{I: c.n})
				}
			})
		})
	}
}

// BenchmarkRange compares [plural.LocaleRangeFunc], including the cardinal categories
// of the start and end, with [locales.Translator.RangePluralRule].
func BenchmarkRange(b *testing.B) {
	for _, c := range ranges {
		name := "locale=" + c.locale + "/range=" +
			strconv.FormatUint(c.start, 10) + "-" + strconv.FormatUint(c.end, 10)
		b.Run(name, func(b *testing.B) {
			b.Run("lib=go-playground", func(b *testing.B) {
				start, end := float64(c.start), float64(c.end)
				for b.Loop() {
					_ = c.translator.RangePluralRule(start, 0, end, 0)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				tag := locale.MustParse(c.locale)
				cardinal, _ := plural.LocaleFuncs(tag)
				selectRange := plural.LocaleRangeFunc(tag)
				for b.Loop() {
					_ = selectRange(
						cardinal(plural.Operands{I: c.start}),
						cardinal(plural.Operands{I: c.end}))
				}
			})
		})
	}
}

// BenchmarkDecimal compares [number.Format.FormatFloat]
// with [locales.Translator.FmtNumber] and [message.Printer.Sprint] of [xnumber.Decimal].
func BenchmarkDecimal(b *testing.B) {
	for _, c := range decimals {
		b.Run("locale="+c.locale, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				p := message.NewPrinter(language.MustParse(c.locale))
				for b.Loop() {
					sink = p.Sprint(xnumber.Decimal(amount, xnumber.Scale(2)))
				}
			})
			b.Run("lib=go-playground", func(b *testing.B) {
				for b.Loop() {
					sink = c.translator.FmtNumber(amount, 2)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				f := number.Decimal(locale.MustParse(c.locale)).WithFractionDigits(2, 2)
				for b.Loop() {
					sink, _ = f.FormatFloat(amount)
				}
			})
		})
	}
}

// BenchmarkCurrency compares [number.Currency] with [locales.Translator.FmtCurrency]
// and [message.Printer.Sprint] of [xcurrency.Symbol].
func BenchmarkCurrency(b *testing.B) {
	for _, c := range currencies {
		b.Run("locale="+c.locale, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				p := message.NewPrinter(language.MustParse(c.locale))
				unit := xcurrency.MustParseISO(c.code)
				for b.Loop() {
					sink = p.Sprint(xcurrency.Symbol(unit.Amount(amount)))
				}
			})
			b.Run("lib=go-playground", func(b *testing.B) {
				for b.Loop() {
					sink = c.translator.FmtCurrency(amount, 2, c.gp)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				tag, code := locale.MustParse(c.locale), currency.MustParse(c.code)
				f := number.Currency(tag, code)
				for b.Loop() {
					sink, _ = f.FormatFloat(amount)
				}
			})
		})
	}
}

// BenchmarkLookUp measures [number.Currency], [datetime.Date] and [datetime.Time]
// in German, which [BenchmarkCurrency] and [BenchmarkDate] call before the timing.
func BenchmarkLookUp(b *testing.B) {
	tag := locale.MustParse("de")
	b.Run("func=number.Currency/lib=cldr", func(b *testing.B) {
		code := currency.MustParse("EUR")
		for b.Loop() {
			_ = number.Currency(tag, code)
		}
	})
	b.Run("func=datetime.Date/lib=cldr", func(b *testing.B) {
		for b.Loop() {
			_ = datetime.Date(tag, datetime.Full)
		}
	})
	b.Run("func=datetime.Time/lib=cldr", func(b *testing.B) {
		for b.Loop() {
			_ = datetime.Time(tag, datetime.Full)
		}
	})
}

// BenchmarkDate compares [datetime.Format.Format] with
// [locales.Translator.FmtDateFull] and its siblings.
func BenchmarkDate(b *testing.B) {
	for _, c := range dates {
		for _, f := range formats {
			b.Run("locale="+c.locale+"/"+f.name, func(b *testing.B) {
				b.Run("lib=go-playground", func(b *testing.B) {
					for b.Loop() {
						sink = f.gp(c.translator, instant)
					}
				})
				b.Run("lib=cldr", func(b *testing.B) {
					d := f.format(locale.MustParse(c.locale), f.length)
					for b.Loop() {
						sink = d.Format(instant)
					}
				})
			})
		}
	}
}

// BenchmarkName compares [display.Namer.Name] with [xdisplay.Tags].
func BenchmarkName(b *testing.B) {
	for _, s := range names {
		b.Run("tag="+s, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				n, tag := xdisplay.Tags(language.English), language.MustParse(s)
				for b.Loop() {
					sink = n.Name(tag)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				n, tag := display.In(locale.MustParse("en")), locale.MustParse(s)
				for b.Loop() {
					sink = n.Name(tag)
				}
			})
		})
	}
}

// BenchmarkSelf compares [display.Self] with [xdisplay.Self].
func BenchmarkSelf(b *testing.B) {
	for _, s := range selfNames {
		b.Run("tag="+s, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				tag := language.MustParse(s)
				for b.Loop() {
					sink = xdisplay.Self.Name(tag)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				tag := locale.MustParse(s)
				for b.Loop() {
					sink = display.Self(tag)
				}
			})
		})
	}
}

// BenchmarkNewCollator compares [collate.New] with [xcollate.New] in German,
// which [BenchmarkCompare] and [BenchmarkKey] call before the timing.
func BenchmarkNewCollator(b *testing.B) {
	b.Run("lib=x-text", func(b *testing.B) {
		tag := language.MustParse("de")
		for b.Loop() {
			_ = xcollate.New(tag)
		}
	})
	b.Run("lib=cldr", func(b *testing.B) {
		tag := locale.MustParse("de")
		for b.Loop() {
			_ = collate.New(tag)
		}
	})
}

// BenchmarkCompare compares [collate.Collator.Compare]
// with [xcollate.Collator.CompareString].
func BenchmarkCompare(b *testing.B) {
	var result int
	for _, c := range comparisons {
		b.Run("locale="+c.locale+"/a="+c.a, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				x := xcollate.New(language.MustParse(c.locale))
				for b.Loop() {
					result = x.CompareString(c.a, c.b)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				l := collate.New(locale.MustParse(c.locale))
				for b.Loop() {
					result = l.Compare(c.a, c.b)
				}
			})
		})
	}
	_ = result
}

// BenchmarkKey compares [collate.Collator.Key]
// with [xcollate.Collator.KeyFromString].
func BenchmarkKey(b *testing.B) {
	var key []byte
	for _, c := range comparisons {
		b.Run("locale="+c.locale+"/s="+c.a, func(b *testing.B) {
			b.Run("lib=x-text", func(b *testing.B) {
				x := xcollate.New(language.MustParse(c.locale))
				var buf xcollate.Buffer
				for b.Loop() {
					buf.Reset()
					key = x.KeyFromString(&buf, c.a)
				}
			})
			b.Run("lib=cldr", func(b *testing.B) {
				l := collate.New(locale.MustParse(c.locale))
				for b.Loop() {
					key = l.Key(key[:0], c.a)
				}
			})
		})
	}
}

// sizeTasks are the folders of package size, with the libraries that have
// a program there and the input that binarySize passes after each locale, if any.
// go-playground can't name or match locales, and x/text has no date formats.
var sizeTasks = [...]struct {
	name  string
	libs  []string
	input string
}{
	{"numbers", []string{"x-text", "go-playground", "cldr"}, "1234567.891"},
	{"dates", []string{"go-playground", "cldr"}, "2026-12-05T15:04:05Z"},
	{"names", []string{"x-text", "cldr"}, "fr-BE"},
	{"sort", []string{"x-text", "cldr"}, "zebra Müller Mueller Muller Zürich"},
	// The programs of match take the locale as the header.
	{"match", []string{"x-text", "cldr"}, ""},
}

// BenchmarkBinarySize compares the sizes of the programs of package size,
// which do the same with each library that can in 20 common locales.
// The sizes don't depend on b.N.
func BenchmarkBinarySize(b *testing.B) {
	for _, task := range sizeTasks {
		b.Run("task="+task.name, func(b *testing.B) {
			for _, lib := range task.libs {
				b.Run("lib="+lib, func(b *testing.B) {
					b.ReportMetric(0, "ns/op")
					n := binarySize(b, task.name+"/"+lib, task.input)
					b.ReportMetric(float64(n), "B")
				})
			}
		})
	}
}

// binarySizes holds the sizes that binarySize measured, since -count runs
// the benchmarks again and the programs wouldn't change.
var binarySizes = map[string]int64{}

// binarySize builds the program size/prog, checks that it supports [size.Locales]
// and only those, with input after the locale unless it's "", and returns
// its size in bytes.
func binarySize(b *testing.B, prog, input string) int64 {
	if n, ok := binarySizes[prog]; ok {
		return n
	}
	path := filepath.Join(b.TempDir(), "prog")
	out, err := exec.Command("go", "build", "-o", path, "./size/"+prog).CombinedOutput()
	test.RequireNoErr(b, err, "%s", out)
	run := func(l string) ([]byte, error) {
		args := []string{l}
		if input != "" {
			args = append(args, input)
		}
		return exec.Command(path, args...).CombinedOutput()
	}
	for _, l := range size.Locales {
		out, err := run(l)
		test.RequireNoErr(b, err, "%s %s: %s", prog, l, out)
	}
	_, err = run("sv")
	test.RequireErr(b, err, "%s sv", prog)
	info, err := os.Stat(path)
	test.RequireNoErr(b, err)
	binarySizes[prog] = info.Size()
	return info.Size()
}
