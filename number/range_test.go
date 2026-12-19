package number

import (
	"bufio"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestRanges ensures that [Format.FormatRange] writes ranges as ICU does
// in testdata/ranges.txt, for formats by [Skeleton] and the others, with operands
// of ICU's plural categories.
func TestRanges(t *testing.T) {
	file, err := os.Open("testdata/ranges.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	ranges := parseRanges(t, "3~5 -5~-3 -5~3 5~-3 0~1 1~2 5~5 -5~-5 "+
		"4.9999999~5.0000001 0~-0 1000~2000000 1234.5~1234.5 NaN~NaN -inf~inf")
	lines, others, deviations := 0, 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale and a skeleton, then each range
		// and the plural categories of its start and end.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+3*len(ranges) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		// cldr-json lacks the data of en-US-u-va-posix.
		if tag.String() == "en-US-u-va-posix" || rootSystem(tag, fields[1]) {
			deviations++
			continue
		}
		var formats []Format
		switch fields[1] {
		case "(percent)":
			formats = append(formats, Percent(tag))
		case "(scientific)":
			formats = append(formats, Scientific(tag))
		default:
			f, err := Skeleton(tag, fields[1])
			test.RequireNoErr(t, err, "%s %q", tag, fields[1])
			formats = append(formats, f)
		}
		switch fields[1] {
		case "":
			formats = append(formats, Decimal(tag))
		case "currency/EUR":
			formats = append(formats, Currency(tag, currency.EUR))
		case "currency/EUR sign-accounting":
			formats = append(formats, Accounting(tag, currency.EUR))
		case "currency/CHF":
			formats = append(formats, Currency(tag, currency.CHF))
		case "currency/USD":
			formats = append(formats, Currency(tag, currency.USD))
		}
		others += len(formats) - 1
		cardinal, _ := plural.LocaleFuncs(tag)
		for _, f := range formats {
			for i, r := range ranges {
				s, o1, o2 := f.FormatRange(r[0], r[1])
				test.RequireEqual(t, fields[2+3*i], s, "%s %q %v", tag, fields[1], r)
				for j, o := range [...]plural.Operands{o1, o2} {
					_, single := f.FormatFloat(r[j])
					test.RequireEqual(t, single, o, "%s %q %v", tag, fields[1], r)
					// ICU puts NaN and the infinities in other,
					// but their operands here are those of 0.
					if !math.IsNaN(r[j]) && !math.IsInf(r[j], 0) {
						test.RequireEqual(t,
							fields[3+3*i+j],
							cardinal(o),
							"%s %q %v: %+v", tag, fields[1], r, o)
					}
				}
				if exactInt(r[0]) && exactInt(r[1]) {
					s, _, _ := f.FormatRange(int64(r[0]), int64(r[1]))
					test.RequireEqual(t,
						fields[2+3*i],
						s,
						"%s %q %d", tag, fields[1], [2]int64{int64(r[0]), int64(r[1])})
				}
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 2000 || others < 500 || deviations > 50 {
		t.Fatalf("%d test lines, %d other formats, %d of deviations",
			lines, others, deviations)
	}
}

// TestFormatRange ensures that [Format.FormatRange] writes ranges
// as its documentation and ICU do.
func TestFormatRange(t *testing.T) {
	f := func(t *testing.T, f Format, start, end float64, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, str3(f.FormatRange(start, end)), "%v–%v", start, end)
	}
	en, de := locale.MustParse("en"), locale.MustParse("de")
	f(t, Decimal(en), 3, 5, "3–5")
	f(t, Currency(en, currency.USD), 3, 5, "$3.00 – $5.00")
	f(t, Currency(en, currency.CHF), 3, 5, "CHF 3.00–5.00")
	f(t, Decimal(en), 5, 5, "~5")
	f(t, Decimal(en).WithFractionDigits(0, 0), 4.9, 5.1, "~5")
	f(t, Decimal(de).WithFractionDigits(0, 0), 4.9, 5.1, "≈5")
	f(t, Currency(de, currency.EUR), 3, 5, "3,00–5,00 €")
	f(t, Percent(en), 0.03, 0.05, "3% – 5%")
	// The zero Format is the decimal format of the root locale.
	f(t, Format{}, -5, -3, "-5 – -3")
	f(t, Format{}.WithGrouping(3, 0, 1), 1000, 1000, "~1,000")
	// In nl the approximately sign takes the place of the minus sign. Negative
	// accounting amounts, whose affixes have no minus sign, go without it.
	f(t, Currency(locale.MustParse("nl"), currency.EUR), 5, 5, "€ ~5,00")
	f(t, Accounting(en, currency.USD), -5, -5, "($5.00)")
	f(t, Accounting(en, currency.USD), -5, -3, "($5.00–3.00)")
	// The minus sign of ar-EG has two code points, so it's written once.
	f(t, Decimal(locale.MustParse("ar-EG")), -5, -3, "\u061c-٥–٣")
	f(t, Decimal(locale.MustParse("ja")), 1, 5, "1～5")
	f(t, Decimal(locale.MustParse("ja")), 5, 5, "約5")
	f(t, Decimal(locale.MustParse("ar-EG-u-nu-latn")), -5, -3, "\u200e-5–3")

	sk, err := Skeleton(en, "compact-long")
	test.RequireNoErr(t, err)
	f(t, sk, 3000, 5000, "3–5 thousand")
	sk, err = Skeleton(en, "scientific")
	test.RequireNoErr(t, err)
	f(t, sk, 3000, 3000, "~3E3")

	// Both ends need the same name of ¤¤¤ to share it.
	pattern := func(tag, pattern string) Format {
		f, err := Pattern(locale.MustParse(tag), pattern)
		test.RequireNoErr(t, err)
		return f
	}
	names := pattern("en-US", "#,##0 ¤¤¤")
	f(t, names, 1, 2, "1 US dollar – 2 US dollars")
	f(t, names, 0, 1, "0 US dollars – 1 US dollar")
	f(t, names, 1, 1, "~1 US dollar")
	f(t, names, 2, 5, "2–5 US dollars")
	f(t, names, -1, 1, "-1 US dollar – 1 US dollar")
	f(t, pattern("en-US", "¤¤¤ #,##0"), 1, 5, "US dollar 1 – US dollars 5")
	accounting := pattern("en-US", "#,##0 ¤¤¤;(#,##0 ¤¤¤)")
	f(t, accounting, -1, -5, "(1 US dollar) – (5 US dollars)")
	ru := pattern("ru-RU", "#,##0 ¤¤¤")
	f(t, ru, 1, 2, "1 российский рубль – 2 российских рубля")
	f(t, ru, 2, 5, "2 российских рубля – 5 российских рублей")
	f(t, ru, 5, 1, "5 российских рублей – 1 российский рубль")

	test.RequireEqual(t, "{0}–{1}", Decimal(en).RangePattern())
	test.RequireEqual(t, "{0} – {1}", Decimal(locale.MustParse("hr")).RangePattern())
	test.RequireEqual(t, "{0}–{1}", Format{}.RangePattern())
	test.RequireEqual(t, "{0}～{1}", Scientific(locale.MustParse("ja")).RangePattern())
	sk, err = Skeleton(locale.MustParse("pt-PT"), "percent")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "{0} - {1}", sk.RangePattern())
}

// TestFormatRangeValues ensures that [Format.FormatRange] takes every kind of
// [Value], with the operands of start and end.
func TestFormatRangeValues(t *testing.T) {
	f := Decimal(locale.MustParse("en"))
	s, o1, o2 := f.FormatRange(uint8(1), uint8(255))
	test.RequireEqual(t, "1–255", s)
	test.RequireEqual(t, plural.Operands{I: 1}, o1)
	test.RequireEqual(t, plural.Operands{I: 255}, o2)
	s, _, _ = f.FormatRange(int64(math.MinInt64), int64(math.MaxInt64))
	test.RequireEqual(t,
		"-9,223,372,036,854,775,808 – 9,223,372,036,854,775,807",
		s)
	s, o1, o2 = f.FormatRange(float32(0.1), float32(1.5))
	test.RequireEqual(t, "0.1–1.5", s)
	test.RequireEqual(t, plural.Operands{V: 1, F: 1, T: 1}, o1)
	test.RequireEqual(t, plural.Operands{I: 1, V: 1, F: 5, T: 5}, o2)
	// With sign-never, -5 and 5 look the same but differ in sign; 0 and -0 are equal.
	sk, err := Skeleton(locale.MustParse("en"), "sign-never")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "5–5", str3(sk.FormatRange(-5, 5)))
	test.RequireEqual(t, "~0", str3(sk.FormatRange(0, math.Copysign(0, -1))))
}

func str3(s string, _, _ plural.Operands) string { return s }

// parseRanges parses the ranges of s, such as 3~5, separated by spaces.
func parseRanges(t *testing.T, s string) [][2]float64 {
	t.Helper()
	var ranges [][2]float64
	for r := range strings.FieldsSeq(s) {
		start, end, _ := strings.Cut(r, "~")
		x1, err1 := strconv.ParseFloat(start, 64)
		x2, err2 := strconv.ParseFloat(end, 64)
		test.RequireNoErr(t, errors.Join(err1, err2), "%q", r)
		ranges = append(ranges, [2]float64{x1, x2})
	}
	return ranges
}

// exactInt reports whether x is an integer that an int64 holds exactly, but not -0.
func exactInt(x float64) bool {
	return x == math.Trunc(x) && math.Abs(x) < 1<<53 && !(x == 0 && math.Signbit(x))
}

// TestRangeAllocs ensures that [Format.AppendRange] doesn't allocate
// if dst has room.
func TestRangeAllocs(t *testing.T) {
	en, nl := locale.MustParse("en"), locale.MustParse("nl")
	sk, err := Skeleton(en, "currency/EUR compact-short")
	test.RequireNoErr(t, err)
	names, err := Pattern(locale.MustParse("en-US"), "#,##0 ¤¤¤")
	test.RequireNoErr(t, err)
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		_, _, _ = names.AppendRange(buf[:0], 1, 2)
		_, _, _ = names.AppendRange(buf[:0], 2, 5)
		_, _, _ = Decimal(en).AppendRange(buf[:0], -5, -3)
		_, _, _ = Decimal(en).AppendRange(buf[:0], 4.9999999, 5.0000001)
		_, _, _ = Currency(nl, currency.EUR).AppendRange(buf[:0], -5, -5)
		_, _, _ = Currency(nl, currency.EUR).AppendRange(buf[:0], 3, 5)
		_, _, _ = Accounting(en, currency.USD).AppendRange(buf[:0], -5, -3)
		_, _, _ = sk.AppendRange(buf[:0], 3000, 5000)
		_, _, _ = sk.AppendRange(buf[:0], 3000, 3000)
	})
	test.RequireEqual(t, 0.0, allocs)
	// The string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() {
		s, _, _ = Currency(nl, currency.EUR).FormatRange(5, 5)
	})
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "€ ~5,00", s)
}

// TestRangeErrUnit ensures that a range by a format of [Skeleton] that names
// a unit has the numbers alone.
func TestRangeErrUnit(t *testing.T) {
	f, err := Skeleton(locale.MustParse("en"), "measure-unit/length-meter")
	test.RequireTrue(t, errors.Is(err, ErrUnit))
	test.RequireEqual(t, "1–5", str3(f.FormatRange(1, 5)))
}

// BenchmarkAppendRange measures [Format.AppendRange] for a plain range, one with
// shared affixes and an approximate one.
func BenchmarkAppendRange(b *testing.B) {
	en := locale.MustParse("en")
	var buf [128]byte
	for _, c := range [...]struct {
		name       string
		f          Format
		start, end float64
	}{
		{"decimal", Decimal(en), 1234.5, 5678.9},
		{"currency", Currency(en, currency.CHF), 1234.5, 5678.9},
		{"approximately", Decimal(en), 1234.5, 1234.5},
	} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				_, _, _ = c.f.AppendRange(buf[:0], c.start, c.end)
			}
		})
	}
}
