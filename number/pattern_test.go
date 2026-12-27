package number

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestPatterns ensures that [Pattern] formats numbers as ICU's MessageFormat does,
// by the data of testdata/patterns.cpp, and fails where ICU does.
func TestPatterns(t *testing.T) {
	file, err := os.Open("testdata/patterns.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var numbers []float64
	for _, s := range [...]string{
		"0", "-0", "1", "-1", "2.5", "0.125", "0.012345", "-1234.5678", "999.95",
		"12345678.9", "1e21", "NaN", "-inf",
	} {
		x, err := strconv.ParseFloat(s, 64)
		test.RequireNoErr(t, err)
		numbers = append(numbers, x)
	}
	lines, invalid, deviations := 0, 0, 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale and a pattern, then the format and plural category of each number,
		// or the error. cldr-json lacks the data of en-US-u-va-posix, and ICU takes
		// the currency names of sr-Cyrl-ME from sr-Latn.
		fields := strings.Split(line, "\t")
		tag := locale.MustParse(fields[0])
		if tag.String() == "en-US-u-va-posix" ||
			tag.String() == "sr-Cyrl-ME" && strings.Contains(fields[1], "¤¤¤") {
			deviations++
			continue
		}
		f, err := Pattern(tag, fields[1])
		if len(fields) == 3 && strings.HasPrefix(fields[2], "ERROR ") {
			invalid++
			test.RequireErrIs(t, ErrSyntax, err, "%s %q", tag, fields[1])
			continue
		}
		if len(fields) != 2+2*len(numbers) {
			t.Fatalf("line %q", line)
		}
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		cardinal, _ := plural.LocaleFuncs(tag)
		for i, x := range numbers {
			s, o := f.FormatFloat(x)
			// Above 2⁵³, ICU picks the name of ¤¤¤ by n as a float64 and i cut
			// to 18 digits.
			if o.I >= 1<<53 && strings.Contains(fields[1], "¤¤¤") {
				continue
			}
			test.RequireEqual(t, fields[2+2*i], s, "%s %q %v", tag, fields[1], x)
			// The operands of NaN and infinity are those of 0. Above 2⁵³, ICU takes
			// the operand n from a float64 of the number, whose last digits differ.
			if !math.IsNaN(x) && !math.IsInf(x, 0) && o.I < 1<<53 {
				test.RequireEqual(t,
					fields[3+2*i],
					cardinal(o),
					"%s %q %v: %+v", tag, fields[1], x, o)
			}
			if x == math.Trunc(x) && math.Abs(x) < 1<<53 && !(x == 0 && math.Signbit(x)) {
				s, o2 := f.FormatInt(int64(x))
				test.RequireEqual(t,
					fields[2+2*i],
					s,
					"%s %q %d", tag, fields[1], int64(x))
				test.RequireEqual(t, o, o2, "%s %q %d", tag, fields[1], int64(x))
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1800 || invalid < 25 || deviations > 10 {
		t.Fatalf("%d test lines, %d invalid, %d deviations", lines, invalid, deviations)
	}
}

// TestPattern ensures that formats by [Pattern] take their currencies, currency names
// and numbering systems as ICU does, and work with the methods of [Format] as its
// documentation says.
func TestPattern(t *testing.T) {
	f := func(t *testing.T, tag, pattern string, x float64, expect string) {
		t.Helper()
		f, err := Pattern(locale.MustParse(tag), pattern)
		test.RequireNoErr(t, err, "%s %q", tag, pattern)
		test.RequireEqual(t, expect, str(f.FormatFloat(x)), "%s %q %v", tag, pattern, x)
	}

	// The example of the documentation.
	f(t, "de", "#,##0.00 'kg'", 1234.5, "1.234,50 kg")
	// The currency of the keyword cu, else of the region, else XXX.
	f(t, "de-u-cu-chf", "#,##0.00 ¤", 5, "5,00 CHF")
	f(t, "de-CH", "¤ #,##0.00", 5, "CHF 5.00")
	f(t, "en-GB-u-rg-uszzzz", "¤#,##0.00", 5, "US$5.00")
	f(t, "en", "¤¤ #,##0.00", 5, "XXX 5.00")
	f(t, "en-u-cu-zzz", "¤#,##0.00", 5, "¤5.00")
	f(t, "en-u-rg-zzzzzz", "¤#,##0.00", 5, "¤5.00")
	f(t, "en-u-nu-arab", "#,##0.00", 1234.5, "١٬٢٣٤٫٥٠")
	f(t, "en-u-nu-roman", "#,##0.00", 1234.5, "1,234.50")
	// Exponents of more digits than an int64 has.
	f(t, "en", "0E"+strings.Repeat("0", 22), 1234, "1E"+strings.Repeat("0", 21)+"3")

	// The example of the documentation; 1.4 takes the name of 1.
	f(t, "en-US", "#,##0 ¤¤¤", 1, "1 US dollar")
	f(t, "en-US", "#,##0 ¤¤¤", 5, "5 US dollars")
	f(t, "en-US", "#,##0 ¤¤¤", 1.4, "1 US dollar")
	f(t, "en-US", "#,##0.00 ¤¤¤", 1, "1.00 US dollars")
	f(t, "ru-RU", "#,##0 ¤¤¤", 22, "22 российских рубля")
	f(t, "ru-RU", "#,##0 ¤¤¤", math.Inf(1), "∞ российского рубля")
	// The name of XXX in a locale without a region.
	f(t, "en", "#,##0 ¤¤¤", 1, "1 (unknown unit of currency)")

	p, err := Pattern(locale.MustParse("en-US"), "¤#,##0.00")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "€5.00", str(p.WithSymbol("€").FormatFloat(5)))
	p, err = Pattern(locale.MustParse("en-US"), "#,##0 ¤¤¤")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "5 US dollars", str(p.WithSymbol("€").FormatFloat(5)))
	p, err = Pattern(locale.MustParse("en-US"), "¤#,##0.00")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "$5.00", str(p.WithFractionDigits(0, 0).FormatFloat(5)))
	test.RequireEqual(t, "$1,234.00", str(p.WithGrouping(0, 0, 0).FormatFloat(1234)))
	s, o := p.Format(float32(0.1))
	test.RequireEqual(t, "$0.10", s)
	test.RequireEqual(t, plural.Operands{I: 0, V: 2, F: 10, T: 1}, o)
}

// TestPatternXXX ensures that ¤ of [Pattern] stands for the unknown currency XXX
// in locales without a region, as ICU's ucurr_forLocale has it, and that an invalid
// cu or rg doesn't change the currency.
func TestPatternXXX(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, localeCurrency(locale.MustParse(tag)).String(), tag)
	}

	f(t, "de", "XXX")
	f(t, "es-419", "XXX")
	f(t, "de-DE", "EUR")
	f(t, "en-u-cu-eur", "EUR")
	f(t, "en-GB-u-rg-uszzzz", "USD")
	f(t, "en-u-rg-gbzzzz", "GBP")
	f(t, "en-u-rg-aqzzzz", "XXX")
	f(t, "en-u-sd-gbsct", "XXX")

	f(t, "en-u-cu-zzz", "XXX")
	f(t, "en-u-cu", "XXX")
	f(t, "en-u-rg-zzzzzz", "XXX")
	f(t, "de-u-rg-euzzzz", "XXX")
	f(t, "en-u-rg", "XXX")
	f(t, "en-u-cu-zzz-sd-gbsct", "XXX")
	f(t, "en-US-u-cu-zzz", "USD")
	f(t, "en-US-u-rg-zzzzzz", "USD")
	f(t, "en-u-cu-zzz-rg-gbzzzz", "GBP")
	f(t, "en-u-cu-eur-rg-zzzzzz", "EUR")
}

// patternErrs are invalid and unsupported patterns with their errors.
var patternErrs = []struct {
	pattern string
	is      error
	msg     string
}{
	{"0#", ErrSyntax, `number: pattern "0#": invalid pattern: misplaced #, 0 or @`},
	{"0.#0", ErrSyntax, `number: pattern "0.#0": invalid pattern: misplaced #, 0 or @`},
	{"@0", ErrSyntax, `number: pattern "@0": invalid pattern: misplaced #, 0 or @`},
	{
		"#,##0,", ErrSyntax,
		`number: pattern "#,##0,": invalid pattern: misplaced grouping separator`,
	},
	{
		"#,##0E0", ErrSyntax,
		`number: pattern "#,##0E0": invalid pattern: misplaced grouping separator`,
	},
	{"0'a", ErrSyntax, `number: pattern "0'a": invalid pattern: unterminated quote`},
	{"0*", ErrSyntax, `number: pattern "0*": invalid pattern: * without a pad character`},
	{"*x*y0", ErrSyntax, `number: pattern "*x*y0": invalid pattern: more than one *`},
	{
		"0;0;0", ErrSyntax,
		`number: pattern "0;0;0": invalid pattern: unquoted special character`,
	},
	{
		"¤ 0 ¤¤", ErrUnsupported,
		`number: pattern "¤ 0 ¤¤": unsupported: mixed currency signs`,
	},
	{
		"¤¤0;¤0", ErrUnsupported,
		`number: pattern "¤¤0;¤0": unsupported: mixed currency signs`,
	},
	{
		"¤¤0;'¤'0", ErrUnsupported,
		`number: pattern "¤¤0;'¤'0": unsupported: mixed currency signs`,
	},
	{
		"¤ ¤0", ErrUnsupported,
		`number: pattern "¤ ¤0": unsupported: mixed currency signs`,
	},
}

// TestPatternErr ensures that [Pattern], [ValidatePattern] and [PatternValidityError]
// reject [patternErrs] with a [PatternError].
func TestPatternErr(t *testing.T) {
	for _, c := range patternErrs {
		f, err := Pattern(locale.MustParse("en"), c.pattern)
		test.RequireEqual(t, Format{}, f, "%q", c.pattern)
		test.RequireErrIs(t, c.is, err, "%q", c.pattern)
		test.RequireEqual(t, c.msg, err.Error(), "%q", c.pattern)
		var pe PatternError
		test.RequireTrue(t, errors.As(err, &pe), "%q", c.pattern)
		test.RequireErrIs(t, c.is, pe.Unwrap(), "%q", c.pattern)
		test.RequireEqual(t,
			PatternError{c.pattern, pe.err},
			PatternValidityError(c.pattern),
			"%q", c.pattern)
		test.RequireEqual(t, err, ValidatePattern(c.pattern), "%q", c.pattern)
	}
	test.RequireEqual(t, "number: valid pattern", PatternError{}.Error())
}

// TestPatternValid ensures that [ValidatePattern] and [PatternValidityError]
// accept valid patterns, also those with quoted ¤ and without a currency.
func TestPatternValid(t *testing.T) {
	for _, p := range [...]string{
		"", "#,##0.00", "'¤'0", "¤¤¤0;¤¤¤0", "¤¤¤¤0;¤¤¤¤¤0", "0¤00", "'¤'0¤00", "*¤0",
		"0 'o''clock'",
	} {
		test.RequireNoErr(t, ValidatePattern(p), "%q", p)
		test.RequireTrue(t, PatternValidityError(p).IsZero(), "%q", p)
	}
}

// TestPatternErrors ensures that the errors of [Pattern] have their text and wrap
// [ErrSyntax] or [ErrUnsupported].
func TestPatternErrors(t *testing.T) {
	for _, err := range [...]error{
		errPatternSpecial, errPatternQuote, errPatternPad, errPatternPads,
		errPatternDigit, errPatternGrouping,
	} {
		test.RequireTrue(t, strings.HasPrefix(err.Error(), "invalid pattern: "), err)
		test.RequireErrIs(t, ErrSyntax, err)
	}
	test.RequireSameErr(t,
		fmt.Errorf("%w: mixed currency signs", ErrUnsupported),
		errPatternSigns)
}

// TestPatternIncrement ensures that [increment] takes the rounding increment
// of a pattern as ICU does.
func TestPatternIncrement(t *testing.T) {
	f := func(t *testing.T, p string, m uint64, mag int, ok bool) {
		t.Helper()
		info, _, err := parseNumberPattern(p)
		test.RequireNoErr(t, err, "%q", p)
		m2, mag2, ok2 := increment(&info.pos)
		test.RequireEqual(t, ok, ok2, "%q", p)
		test.RequireEqual(t, m, m2, "%q", p)
		test.RequireEqual(t, mag, mag2, "%q", p)
	}

	f(t, "#,##0.00", 0, 0, false)
	f(t, "0.05", 5, -2, true)
	f(t, "0.50", 5, -1, true)
	f(t, "#,#50", 5, 1, true)
	f(t, "1.5", 15, -1, true)
	f(t, "0."+strings.Repeat("0", 30)+"1", 1, -31, true)
	// ICU takes the increment as a float64.
	f(t, "12345678901234567890", 12345678901234567, 3, true)
}

// FuzzPattern ensures that [Pattern] and [PatternValidityError] agree, that the latter
// doesn't allocate, and that formats by [Pattern] don't panic.
func FuzzPattern(f *testing.F) {
	for _, s := range [...]string{
		"", "#,##0.00", "#,##0.00;(#,##0.00)", "¤#,##0.00", "0.###E0", "##0.##E0",
		"*x#,##0", "@@#", "0.05", "'a''b'0", "0¤00", "#,##,##0.###", ".00E0",
	} {
		f.Add(s)
	}
	for _, c := range patternErrs {
		f.Add(c.pattern)
	}
	en := locale.MustParse("en-US")
	f.Fuzz(func(t *testing.T, p string) {
		format, err := Pattern(en, p)
		checkErr := PatternValidityError(p)
		test.RequireEqual(t, err == nil, checkErr.IsZero(), "%.40q", p)
		if err != nil {
			test.RequireEqual(t, err.Error(), checkErr.Error(), "%.40q", p)
			return
		}
		allocs := testing.AllocsPerRun(10, func() { _ = PatternValidityError(p) })
		test.RequireEqual(t, 0.0, allocs, "%.40q", p)
		for _, x := range [...]float64{
			0, -1234.5678, 1e21, 5e-324, math.NaN(), math.Inf(-1),
		} {
			_, _ = format.FormatFloat(x)
		}
		_, _ = format.FormatInt(math.MinInt64)
	})
}

// TestPatternAllocs ensures that the Append methods of formats by [Pattern]
// don't allocate if dst has room, and that [PatternValidityError] doesn't allocate.
func TestPatternAllocs(t *testing.T) {
	tag := locale.MustParse("ar-EG")
	var formats []Format
	for _, p := range [...]string{
		"#,##0.00", "#,##0.00;(#,##0.00)", "¤#,##0.00", "##0.##E+00", "*x#,##0.00 ¤",
		"0.05", "@@#", "*x#,##0 ¤¤¤",
	} {
		f, err := Pattern(tag, p)
		test.RequireNoErr(t, err, "%q", p)
		formats = append(formats, f)
	}
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		for _, f := range formats {
			_, _ = f.AppendFloat(buf[:0], -1234567.891)
			_, _ = f.AppendFloat(buf[:0], math.NaN())
			_, _ = f.AppendInt(buf[:0], math.MinInt64)
			_, _ = f.Append(buf[:0], float32(0.1))
		}
	})
	test.RequireEqual(t, 0.0, allocs)
	allocs = testing.AllocsPerRun(100, func() {
		_ = PatternValidityError("#,##0.00 ¤;(#,##0.00 ¤)")
		_ = PatternValidityError("0#")
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkPattern measures [Pattern].
func BenchmarkPattern(b *testing.B) {
	tag := locale.MustParse("de-CH")
	for _, p := range [...]string{"#,##0.00", "¤ #,##0.00;(¤ #,##0.00)"} {
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				_, _ = Pattern(tag, p)
			}
		})
	}
}

// BenchmarkPatternAppend measures [Format.AppendFloat] for formats by [Pattern].
func BenchmarkPatternAppend(b *testing.B) {
	tag := locale.MustParse("de-CH")
	for _, p := range [...]string{"#,##0.00", "*x#,##0.00"} {
		f, err := Pattern(tag, p)
		test.RequireNoErr(b, err)
		var buf [64]byte
		b.Run(p, func(b *testing.B) {
			for b.Loop() {
				_, _ = f.AppendFloat(buf[:0], -1234.5678)
			}
		})
	}
}
