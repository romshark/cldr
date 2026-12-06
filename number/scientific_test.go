package number

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestScientific ensures that [Scientific] formats numbers as ICU does
// in testdata/scientific.txt, with operands of the same plural categories.
func TestScientific(t *testing.T) {
	file, err := os.Open("testdata/scientific.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var numbers []float64
	for _, s := range [...]string{
		"0", "-0", "1", "-1", "2.5", "0.012345", "-1234.5678", "999.95", "12345678.9",
		"0.30000000000000004", "5e-324", "1e21", "NaN", "-inf",
	} {
		x, err := strconv.ParseFloat(s, 64)
		test.RequireNoErr(t, err)
		numbers = append(numbers, x)
	}
	lines, deviations := 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale and the fraction digits as a stem such as .0##, then the format
		// and plural category of each number.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+2*len(numbers) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		// cldr-json lacks the data of en-US-u-va-posix.
		if tag.String() == "en-US-u-va-posix" {
			deviations++
			continue
		}
		f := Scientific(tag)
		if stem := fields[1]; stem != "" {
			f = f.WithFractionDigits(strings.Count(stem, "0"), len(stem)-1)
		}
		cardinal, _ := plural.LocaleFuncs(tag)
		for i, x := range numbers {
			// ICU writes U+FFFD for exponents of two or more digits
			// in numbering systems outside the BMP, such as adlm.
			if strings.ContainsRune(fields[2+2*i], '\uFFFD') {
				deviations++
				continue
			}
			s, o := f.FormatFloat(x)
			test.RequireEqual(t, fields[2+2*i], s, "%s %q %v", tag, fields[1], x)
			// The operands of NaN and infinity are those of 0. Above 2⁵³, ICU takes
			// the operand n from a float64 of the number and i from its last 18 digits.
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
	if lines < 300 || deviations > 10 {
		t.Fatalf("%d test lines, %d of deviations", lines, deviations)
	}
}

// TestScientificFormat ensures that formats by [Scientific] write all the digits
// of every type of number, and work with the methods of [Format] as its
// documentation says.
func TestScientificFormat(t *testing.T) {
	en := Scientific(locale.MustParse("en"))
	b, o := en.AppendInt(nil, math.MinInt64)
	test.RequireEqual(t, "-9.223372036854775808E18", string(b))
	test.RequireEqual(t, plural.Operands{I: 1e18 + 223372036854775808, C: 18}, o)
	b, _ = en.AppendUint(nil, math.MaxUint64)
	test.RequireEqual(t, "1.8446744073709551615E19", string(b))
	test.RequireEqual(t, "1E-1", str(en.Format(float32(0.1))))
	test.RequireEqual(t, "1.2E3", str(en.Format(int16(1200))))
	_, o = Scientific(locale.MustParse("fr")).FormatFloat(0.012345)
	test.RequireEqual(t, plural.Operands{V: 6, F: 12345, T: 12345, C: -2}, o)

	// Grouping doesn't apply, and fraction digits round the mantissa.
	test.RequireEqual(t,
		"1.2345678E7",
		str(en.WithGrouping(3, 0, 1).FormatFloat(12345678)))
	test.RequireEqual(t,
		"1.23E7",
		str(en.WithGrouping(0, 0, 0).WithFractionDigits(2, 2).FormatFloat(12345678)))
	test.RequireEqual(t,
		"1.2346E7",
		str(en.WithFractionDigits(2, 4).WithGrouping(3, 2, 1).FormatFloat(12345678)))
	test.RequireEqual(t, "1E2", str(en.WithFractionDigits(0, 0).FormatFloat(99.5)))
	test.RequireEqual(t, "1.00E2", str(en.WithFractionDigits(2, 2).FormatFloat(99.999)))

	// Symbols, digits and patterns come from the locale.
	test.RequireEqual(t,
		"一E二一",
		str(Scientific(locale.MustParse("zh-u-nu-hanidec")).FormatFloat(1e21)))
	hi := Scientific(locale.MustParse("hi"))
	test.RequireEqual(t, "-[∞]", str(hi.FormatFloat(math.Inf(-1))))
	test.RequireEqual(t, "[NaN]", str(hi.FormatFloat(math.NaN())))
	test.RequireEqual(t,
		"-૧.૨૩૪૫E-૨",
		str(Scientific(locale.MustParse("gu-u-nu-gujr")).FormatFloat(-0.012345)))
	// The pattern of lo has no exponent.
	lo := Scientific(locale.MustParse("lo"))
	test.RequireEqual(t, "1234", str(lo.FormatFloat(1234.5)))
	test.RequireEqual(t, "1234,50", str(lo.WithFractionDigits(2, 2).FormatFloat(1234.5)))
}

// TestScientificConcurrent ensures that concurrent first calls of [Scientific]
// for a locale make equal formats.
func TestScientificConcurrent(t *testing.T) {
	tag := locale.MustParse("sv")
	i, _ := lookup(tag)
	scientificFormats[skeletonsByID[i]].Store(nil) // Undo the calls of other tests.
	var wg sync.WaitGroup
	results := make([]string, 8)
	for i := range results {
		wg.Go(func() { results[i] = str(Scientific(tag).FormatFloat(-1234.5)) })
	}
	wg.Wait()
	for _, s := range results {
		test.RequireEqual(t, "\u22121,2345\u00d710^3", s)
	}
}

// BenchmarkScientific measures [Format.AppendFloat] for formats by [Scientific].
func BenchmarkScientific(b *testing.B) {
	for _, s := range [...]string{"en", "ar-EG"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			var buf [64]byte
			for b.Loop() {
				_, _ = Scientific(tag).AppendFloat(buf[:0], 1234567.891)
			}
		})
	}
}
