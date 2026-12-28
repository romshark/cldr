package unit

import (
	"bufio"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

// TestRanges ensures that [Format.FormatRange] writes ranges as ICU does
// in testdata/ranges.txt, but for the plural categories of ranges
// where CLDR has none.
func TestRanges(t *testing.T) {
	file, err := os.Open("testdata/ranges.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	ranges := parseRanges(t, "0~1 1~2 1~3 2~5 3~11 1~1 -5~-3 -1~1 1.5~2.5 "+
		"4.9999999~5.0000001 1000~2000000 NaN~NaN -inf~inf")
	lines, others := 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A locale and a skeleton, then the format of each range.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+len(ranges) {
			t.Fatalf("line %q", line)
		}
		lines++
		// Deviations as in TestSkeletons.
		if fields[0] == "sr-Cyrl-ME" || fields[0] == "en-US-u-va-posix" ||
			fields[0] == "my" && strings.HasPrefix(fields[1], "currency/") {
			continue
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		for i, r := range ranges {
			s, o1, o2 := f.FormatRange(r[0], r[1])
			if s != fields[2+i] {
				s, o1, o2 = icu(f).FormatRange(r[0], r[1])
				others++
			}
			test.RequireEqual(t, fields[2+i], s, "%s %q %v", tag, fields[1], r)
			for j, o := range [...]plural.Operands{o1, o2} {
				_, single := f.FormatFloat(r[j])
				test.RequireEqual(t, single, o, "%s %q %v", tag, fields[1], r)
			}
			if exactInt(r[0]) && exactInt(r[1]) {
				s, _, _ := f.FormatRange(int64(r[0]), int64(r[1]))
				test.RequireEqual(t,
					str3(f.FormatRange(r[0], r[1])),
					s,
					"%s %q %v", tag, fields[1], r)
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 500 || others > 250 {
		t.Fatalf("%d test lines, %d ranges in the category of ICU", lines, others)
	}
}

// parseRanges parses the ranges of s, such as 1~3, separated by spaces.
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

// icu returns f with ICU's plural categories for ranges without CLDR data: other
// instead of end. Since it can't tell them from ranges whose data gives end,
// TestRanges uses it only where f differs from ICU.
func icu(f Format) Format {
	f.selectRange = icuRange(f.selectRange)
	if f.usage != nil {
		u := *f.usage
		u.candidates = slices.Clone(u.candidates)
		for i := range u.candidates {
			c := &u.candidates[i].last
			c.selectRange = icuRange(c.selectRange)
		}
		f.usage = &u
	}
	return f
}

func icuRange(selectRange func(start, end string) string) func(start, end string) string {
	if selectRange == nil {
		return nil
	}
	return func(start, end string) string {
		if c := selectRange(start, end); c != end {
			return c
		}
		return plural.Other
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
	f(t, Long(en, Day), 1, 3, "1–3 days")
	f(t, Long(en, Day), 1, 1, "~1 day")
	f(t, Short(en, Celsius), -5, -3, "-5 – -3°C")
	f(t, Long(de, Day), 1, 3, "1–3 Tage")
	f(t, Short(en, Kilometer), 5, 7, "5–7 km")
	// 0–1 is other in English, although 1 is one.
	f(t, Long(en, Day), 0, 1, "0–1 days")
	// Without CLDR data for the categories, the unit takes that of end, where ICU
	// takes other: two in Breton, and one for -1 – 1 in English.
	br := locale.MustParse("br")
	f(t, Long(br, Day), 1, 2, "1–2 zeiz")
	f(t, icu(Long(br, Day)), 1, 2, "1–2 deiz")
	f(t, Long(en, Day), -1, 1, "-1 – 1 day")
	f(t, icu(Long(en, Day)), -1, 1, "-1 – 1 days")
	// But not if its pattern lacks the number, as one does in Arabic.
	f(t, Long(locale.MustParse("ar"), Day), -1, 1, "\u200e-1 – 1 يوم")
	// Slovenian puts one–one ranges in few, but ~1 is one.
	sl := locale.MustParse("sl")
	f(t, Long(sl, Day), 1, 1, "~1 dan")
	f(t, Long(sl, Day).WithFractionDigits(0, 0), 0.6, 1.4, "~1 dan")
	// Per units.
	f(t, Long(en, KilometerPerHour), 50, 80, "50–80 kilometers per hour")
	f(t, Long(en, MustParse("gigabyte-per-second")), 1, 2, "1–2 gigabytes per second")
	// A usage writes both amounts in full where they differ in units.
	enUS := locale.MustParse("en-US")
	road, err := Skeleton(enUS, "unit/meter usage/road")
	test.RequireNoErr(t, err)
	f(t, road, 100, 5000, "350 ft – 3.1 mi")
	f(t, road, 1000, 2000, "0.62–1.2 mi")
	// Amounts in one unit round by their own preferences: 6.6 ft to 7 ft
	// and 16.4 ft to 20 ft, and both 98.4 ft and 101.7 ft to 100 ft.
	f(t, road, 2, 5, "7–20 ft")
	f(t, road, 30, 31, "~100 ft")
	// With a precision of the skeleton, ranges have the digits of single amounts.
	for _, c := range [...]struct{ precision, expect string }{
		{"precision-unlimited", "4.685–29.207 ft"},
		{".00", "4.68–29.21 ft"},
		{"." + strings.Repeat("0", 16), "4.6850000000000000–29.2070000000000000 ft"},
		{
			"." + strings.Repeat("0", 20),
			"4.68500000000000000000–29.20700000000000000000 ft",
		},
	} {
		feet, err := Skeleton(enUS, "unit/foot usage/road "+c.precision)
		test.RequireNoErr(t, err)
		f(t, feet, 4.685, 29.207, c.expect)
	}
	height, err := Skeleton(enUS, "unit/meter usage/person-height")
	test.RequireNoErr(t, err)
	f(t, height, 1.78, 1.88, "5 ft, 10 in – 6 ft, 2 in")
}

// TestRangeAllocs ensures that appending ranges doesn't allocate.
func TestRangeAllocs(t *testing.T) {
	tag := locale.MustParse("ru")
	enUS := locale.MustParse("en-US")
	road, err := Skeleton(enUS, "unit/meter usage/road")
	test.RequireNoErr(t, err)
	height, err := Skeleton(enUS, "unit/meter usage/person-height")
	test.RequireNoErr(t, err)
	formats := [...]Format{Long(tag, Day), Short(tag, KilometerPerHour), road, height}
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		for _, f := range formats {
			_, _, _ = f.AppendRange(buf[:0], 1.5, 3)
			_, _, _ = f.AppendRange(buf[:0], 5, 5)
			_, _, _ = f.AppendRange(buf[:0], 100, 5000)
		}
	})
	test.RequireEqual(t, 0.0, allocs)
	// The string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() { s, _, _ = formats[0].FormatRange(1, 3) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "1–3 дня", s)
}

// BenchmarkAppendRange measures [Format.AppendRange].
func BenchmarkAppendRange(b *testing.B) {
	en := locale.MustParse("en")
	road, err := Skeleton(locale.MustParse("en-US"), "unit/meter usage/road")
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range [...]struct {
		name string
		f    Format
	}{
		{"day", Long(en, Day)},
		{"per", Long(en, KilometerPerHour)},
		{"road", road},
	} {
		var buf [128]byte
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				_, _, _ = c.f.AppendRange(buf[:0], 1000, 5000)
			}
		})
	}
}

func str3(s string, _, _ plural.Operands) string { return s }
