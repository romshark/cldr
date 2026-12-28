package datetime

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// icuTimes are the times of testdata/skeletons.txt and testdata/patterns.txt.
var icuTimes = [...]time.Time{
	time.Date(2026, time.December, 5, 15, 4, 5, 678e6,
		time.FixedZone("Custom", -(3*3600+30*60))),
	time.Date(2027, time.January, 4, 0, 8, 7, 9e6, time.FixedZone("Custom", 3600)),
	time.Date(2026, time.June, 7, 12, 0, 0, 0, time.FixedZone("Custom", 5*3600+45*60)),
	time.Date(2027, time.January, 1, 0, 0, 0, 0, time.FixedZone("Custom", 0)),
}

// TestSkeletons ensures that [Skeleton] finds the patterns in testdata/skeletons.txt
// and formats times with them as ICU does.
func TestSkeletons(t *testing.T) {
	file, err := os.Open("testdata/skeletons.txt")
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
		// A locale, a skeleton, its pattern, and the times in it.
		fields := strings.Split(line, "\t")
		if len(fields) != 3+len(icuTimes) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		test.RequireNoErr(t, err, "%s %s", tag, fields[1])
		test.RequireEqual(t, canonical(fields[2]), f.pattern, "%s %s", tag, fields[1])
		for i, tm := range icuTimes {
			test.RequireEqual(t,
				fields[3+i],
				f.Format(tm),
				"%s %s at %v", tag, fields[1], tm)
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestSkeletonNames ensures that the formats of [Skeleton] write the quarters
// and noon of each locale that ICU has as ICU does in testdata/names.txt.
func TestSkeletonNames(t *testing.T) {
	file, err := os.Open("testdata/names.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var times [4]time.Time
	for i := range times {
		times[i] = time.Date(2026, time.Month(2+3*i), 15, 12, 0, 0, 0, time.UTC)
	}
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale, a pattern, and the times in it.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+len(times) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, "QQQ")
		test.RequireNoErr(t, err, "%s", tag)
		f.pattern = fields[1]
		for i, tm := range times {
			test.RequireEqual(t,
				fields[2+i],
				f.Format(tm),
				"%s %q at %v", tag, fields[1], tm)
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestSkeleton ensures that [Skeleton] finds the patterns of ICU for fields
// in any order and the hours that regions prefer.
func TestSkeleton(t *testing.T) {
	f := func(t *testing.T, tag, skeleton, expect string) {
		t.Helper()
		actual, err := Skeleton(locale.MustParse(tag), skeleton)
		test.RequireNoErr(t, err, "%s %s", tag, skeleton)
		test.RequireEqual(t, expect, actual.pattern, "%s %s", tag, skeleton)
	}

	f(t, "en", "yMMMd", "MMM d, y")
	f(t, "en", "dMMMy", "MMM d, y")
	f(t, "en", "Ehm", "EEE h:mm\u202fa")
	f(t, "de", "yMMMdjm", "d. MMM y, HH:mm")
	f(t, "de", "yMMMMEEEEdjm", "EEEE, d. MMMM y 'um' HH:mm")
	// j takes the hours of the region, and J those without AM and PM.
	f(t, "en", "jm", "h:mm\u202fa")
	f(t, "en-GB", "jm", "HH:mm")
	f(t, "en-GB", "hm", "h:mm\u202fa")
	f(t, "en", "Jm", "hh:mm")
	f(t, "en", "Hm", "HH:mm")
	f(t, "und", "jm", "h:mm a")
	f(t, "en-001", "jm", "h:mm\u202fa")
	f(t, "fr", "jm", "HH:mm")
	f(t, "fr-CA", "jm", "HH 'h' mm")
	f(t, "en-CA", "jm", "h:mm\u202fa")
	f(t, "en", "jjjjm", "h:mm\u202faaaa")
	// k and K stand for H and h where the region prefers those, and else take
	// the hours of the pattern.
	f(t, "en", "km", "HH:mm")
	f(t, "en-GB", "Km", "h:mm\u202fa")
	// ICU appends the fields that the nearest pattern lacks.
	f(t, "en", "mSSS", "mm:ss.SSS")
	f(t, "en", "GyMMMEdhmsSSSvvvv", "EEE, MMM d, y G, h:mm:ss.SSS\u202fa vvvv")
	f(t, "en", "yMEdBhm", "EEE, M/d/y, h:mm B")
	f(t, "en", "EEEEEEd", "d EEEEEE")
	// The day ddd is a name, so ICU keeps the length of the numeric day.
	f(t, "en", "ddd", "d")
	// ICU skips patterns with yy unless the skeleton has yy.
	f(t, "en", "yyyyMd", "M/d/yyyy")
	f(t, "en", "yyMd", "M/d/yy")
	// haw writes Roman numerals for months only in [Date] formats.
	f(t, "haw", "yMd", "d/M/y")
}

// TestSkeletonWeeks ensures that the formats of [Skeleton] number weeks
// by the week data and keywords of the locale as ICU does, with its signed
// week years before year 1.
func TestSkeletonWeeks(t *testing.T) {
	f := func(t *testing.T, tag string, y int, m time.Month, d int, expect string) {
		t.Helper()
		format, err := Skeleton(locale.MustParse(tag), "w")
		test.RequireNoErr(t, err)
		format.pattern = "Y YY YYYY w ww W"
		tm := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		test.RequireEqual(t, expect, format.Format(tm), "%s %v", tag, tm)
	}

	f(t, "en", 2027, time.January, 1, "2027 27 2027 1 01 1")
	f(t, "en", 2026, time.December, 31, "2027 27 2027 1 01 5")
	f(t, "en", 2026, time.March, 31, "2026 26 2026 14 14 5")
	// Before week 1 of a month come the days of week 0.
	f(t, "de", 2027, time.January, 1, "2026 26 2026 53 53 0")
	f(t, "de", 2026, time.March, 1, "2026 26 2026 9 09 0")
	f(t, "en-u-fw-mon", 2027, time.January, 3, "2027 27 2027 1 01 1")
	f(t, "en-US-u-fw-sat-rg-dezzzz", 2027, time.January, 1, "2026 26 2026 52 52 0")
	f(t, "en-US-u-fw-sat-rg-dezzzz", 2026, time.March, 31, "2026 26 2026 13 13 5")
	// Year 0 is 1 BC.
	f(t, "en", 0, time.January, 3, "0 00 0000 2 02 2")
	f(t, "de", -1, time.January, 3, "-2 -02 -0002 53 53 0")
	f(t, "en", -123, time.January, 3, "-123 -23 -0123 1 01 1")
}

// TestSkeletonDays ensures that the formats of [Skeleton] write the day of the year
// and the weekday of the month as ICU does.
func TestSkeletonDays(t *testing.T) {
	f := func(t *testing.T, tag string, y int, m time.Month, d int, expect string) {
		t.Helper()
		format, err := Skeleton(locale.MustParse(tag), "D")
		test.RequireNoErr(t, err)
		format.pattern = "D DD DDD F"
		tm := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		test.RequireEqual(t, expect, format.Format(tm), "%s %v", tag, tm)
	}

	f(t, "en", 2027, time.January, 4, "4 04 004 1")
	f(t, "en", 2026, time.February, 8, "39 39 039 2")
	f(t, "en", 2026, time.March, 28, "87 87 087 4")
	f(t, "en", 2026, time.March, 29, "88 88 088 5")
	f(t, "en", 2026, time.December, 31, "365 365 365 5")
	f(t, "en", 2028, time.December, 31, "366 366 366 5")
	f(t, "ar-EG", 2026, time.March, 28, "٨٧ ٨٧ ٠٨٧ ٤")
}

// TestSkeletonMonthNumerals ensures that [Skeleton] formats write numeric months
// in digits where [Date] formats of haw write Roman numerals.
func TestSkeletonMonthNumerals(t *testing.T) {
	tag := locale.MustParse("haw")
	tm := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
	f, err := Skeleton(tag, "yMd")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "5/12/2026", f.Format(tm))
	test.RequireEqual(t, "5/xii/26", Date(tag, Short).Format(tm))
}

// skeletonErrs are skeletons that [Skeleton] rejects in a locale.
var skeletonErrs = [...]struct {
	tag, skeleton string
	err           error
	msg           string
}{
	{"en", "", ErrSyntax, `datetime: skeleton "": invalid skeleton: no fields`},
	{"en", "y-M", ErrSyntax, `datetime: skeleton "y-M": invalid skeleton: '-'`},
	{"en", "y'M'", ErrSyntax, `datetime: skeleton "y'M'": invalid skeleton: '\''`},
	{"en", "Md e", ErrSyntax, `datetime: skeleton "Md e": invalid skeleton: ' '`},
	{
		"en", "y\u00e9", ErrSyntax,
		"datetime: skeleton \"y\u00e9\": invalid skeleton: '\u00e9'",
	},
	{
		"en", "yMMMi", ErrSyntax,
		`datetime: skeleton "yMMMi": invalid skeleton: unknown field i`,
	},
	{"en", "Cm", ErrUnsupported, `datetime: skeleton "Cm": unsupported field C`},
	// A field of the pattern of the locale, which [ValidateSkeleton] accepts.
	{
		"en", "hmVVVVV", ErrUnsupported,
		"datetime: skeleton \"hmVVVVV\": unsupported field VVVVV " +
			"in pattern \"h:mm\\u202fa VVVVV\"",
	},
	{
		"en", "yMMMddd", ErrUnsupported,
		`datetime: skeleton "yMMMddd": unsupported field ddd in pattern "MMM ddd, y"`,
	},
}

// TestSkeletonErr ensures that [Skeleton] rejects [skeletonErrs] with a [SkeletonError]
// and the zero [Format].
func TestSkeletonErr(t *testing.T) {
	for _, c := range skeletonErrs {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireErrIs(t, c.err, err, "%s %q", c.tag, c.skeleton)
		test.RequireTrue(t,
			errors.As(err, new(SkeletonError)),
			"%s %q", c.tag, c.skeleton)
		test.RequireEqual(t, c.msg, err.Error())
		test.RequireEqual(t, Format{}, f, "%s %q", c.tag, c.skeleton)
	}
}

// testSkeletons returns the distinct skeletons of testdata/skeletons.txt
// and [skeletonErrs].
func testSkeletons(tb testing.TB) []string {
	tb.Helper()
	data, err := os.ReadFile("testdata/skeletons.txt")
	test.RequireNoErr(tb, err)
	var skeletons []string
	for line := range strings.Lines(string(data)) {
		if fields := strings.Split(line, "\t"); len(fields) > 1 && line[0] != '#' {
			skeletons = append(skeletons, fields[1])
		}
	}
	for _, c := range skeletonErrs {
		skeletons = append(skeletons, c.skeleton)
	}
	slices.Sort(skeletons)
	return slices.Compact(skeletons)
}

// patternErr returns err, or nil if it is about a field of the pattern of the locale.
func patternErr(err error) error {
	var e SkeletonError
	if errors.As(err, &e) && e.pattern != "" {
		return nil
	}
	return err
}

// TestValidateSkeleton ensures that [ValidateSkeleton] returns the [patternErr]
// of [Skeleton] in every locale for [testSkeletons].
func TestValidateSkeleton(t *testing.T) {
	skeletons := testSkeletons(t)
	for i := range localeIDs.Len() {
		tag := locale.MustParse(localeIDs.Key(i))
		for _, s := range skeletons {
			_, err := Skeleton(tag, s)
			test.RequireEqual(t,
				fmt.Sprint(patternErr(err)),
				fmt.Sprint(ValidateSkeleton(s)),
				"%s %q", tag, s)
		}
	}
}

// TestSkeletonValidityError ensures that [SkeletonValidityError] returns
// the zero [SkeletonError] for a valid skeleton.
func TestSkeletonValidityError(t *testing.T) {
	err := SkeletonValidityError("yMMMd")
	test.RequireTrue(t, err.IsZero())
	test.RequireEqual(t, SkeletonError{}, err)
	test.RequireEqual(t, "datetime: valid skeleton", err.Error())
	test.RequireNoErr(t, err.Unwrap())
}

// TestSkeletonValidityErrorAllocs ensures that [SkeletonValidityError]
// doesn't allocate, whether the skeleton is valid or not.
func TestSkeletonValidityErrorAllocs(t *testing.T) {
	for _, s := range testSkeletons(t) {
		allocs := testing.AllocsPerRun(10, func() { _ = SkeletonValidityError(s) })
		test.RequireEqual(t, 0.0, allocs, "%q", s)
	}
}

// FuzzSkeletonValidityError ensures that [SkeletonValidityError] doesn't
// allocate, and that it and [ValidateSkeleton] return the [patternErr] of [Skeleton].
func FuzzSkeletonValidityError(f *testing.F) {
	for _, s := range testSkeletons(f) {
		f.Add(s)
	}
	en := locale.MustParse("en")
	f.Fuzz(func(t *testing.T, s string) {
		_, err := Skeleton(en, s)
		err = patternErr(err)
		checkErr := SkeletonValidityError(s)
		validateErr := ValidateSkeleton(s)
		test.RequireEqual(t, err == nil, checkErr.IsZero(), "%q", s)
		test.RequireEqual(t, err == nil, validateErr == nil, "%q", s)
		if err != nil {
			test.RequireEqual(t, err.Error(), checkErr.Error(), "%q", s)
			test.RequireEqual(t, err.Error(), validateErr.Error(), "%q", s)
		}
		allocs := testing.AllocsPerRun(10, func() { _ = SkeletonValidityError(s) })
		test.RequireEqual(t, 0.0, allocs, "%q", s)
	})
}

// TestHourLetter ensures that [hourLetter] returns the hour field that
// the region of a tag prefers, or the language in the region.
func TestHourLetter(t *testing.T) {
	f := func(t *testing.T, tag string, expect byte) {
		t.Helper()
		test.RequireEqual(t,
			string(expect),
			string(hourLetter(locale.MustParse(tag))),
			tag)
	}

	f(t, "en", 'h')
	f(t, "en-US", 'h')
	f(t, "en-GB", 'H')
	f(t, "en-150", 'H')
	f(t, "en-001", 'h')
	f(t, "und", 'h')
	f(t, "und-FR", 'H')
	f(t, "fr", 'H')
	f(t, "fr-CA", 'H')
	f(t, "en-CA", 'h')
	f(t, "ku-SY", 'H')
	f(t, "ar-SY", 'h')
	f(t, "ar", 'h')
	f(t, "ar-001", 'h')
	f(t, "ja", 'H')
	f(t, "ko", 'h')
	f(t, "zh-Hant", 'h')
	f(t, "es-419", 'h')
	f(t, "es-ES", 'H')
	// The region of the keyword rg replaces that of the tag, but not its language.
	f(t, "en-US-u-rg-gbzzzz", 'H')
	f(t, "de-u-rg-uszzzz", 'h')
	f(t, "en-GB-u-rg-cazzzz", 'h')
	f(t, "fr-FR-u-rg-cazzzz", 'H')
	// EZ isn't a regular region, and the keywords rg and gb have no values.
	f(t, "en-US-u-rg-ezzzzz", 'h')
	f(t, "en-US-u-rg-gb", 'h')
	// ICU ignores sd, and rg without a language.
	f(t, "en-u-sd-gbsct", 'h')
	f(t, "und-u-rg-gbzzzz", 'h')
	// The keyword hc overrides the region, and invalid values are ignored.
	f(t, "en-GB-u-hc-h23-rg-uszzzz", 'H')
	f(t, "en-u-hc-h23", 'H')
	f(t, "en-GB-u-hc-h12", 'h')
	f(t, "ja-u-hc-h11", 'K')
	f(t, "en-u-hc-h24", 'k')
	f(t, "en-GB-u-hc-h25", 'H')
}

// TestSkeletonAllocs ensures that the formats of [Skeleton] don't allocate
// to append times.
func TestSkeletonAllocs(t *testing.T) {
	tm := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.FixedZone("Custom", 3600))
	for _, c := range [...]struct{ tag, skeleton, expect string }{
		{"zh-Hant", "GyMMMEdBhmsSSSz", "西元2026年12月5日 週六 中午12:00:00.000 [GMT+1]"},
		{"en", "yQQQwhmbx", "Q4 2026 (week: 49), 12:00\u202fnoon +01"},
	} {
		f, err := Skeleton(locale.MustParse(c.tag), c.skeleton)
		test.RequireNoErr(t, err)
		var buf [128]byte
		allocs := testing.AllocsPerRun(100, func() { _ = f.Append(buf[:0], tm) })
		test.RequireEqual(t, 0.0, allocs, "%s %s", c.tag, c.skeleton)
		test.RequireEqual(t, c.expect, string(f.Append(buf[:0], tm)))
	}
}

// TestSkeletonNewAllocs ensures that [Skeleton] allocates only the patterns
// and locale data that it changes.
func TestSkeletonNewAllocs(t *testing.T) {
	for _, c := range [...]struct {
		tag, skeleton string
		allocs        float64
	}{
		{"en", "yMMMd", 0},
		{"en", "jm", 0},
		// E, MMM d, y with EEE.
		{"en", "yMMMEd", 1},
		// The date and time joined.
		{"de", "yMMMdjm", 1},
		// h:mm:ss a with the fraction of seconds.
		{"en", "hmsSSS", 1},
		// EEE, the fraction of seconds, the zone appended, and the date and time joined.
		{"en", "GyMMMEdhmsSSSvvvv", 4},
		// The locale data without Roman numerals.
		{"haw", "yMd", 1},
	} {
		tag := locale.MustParse(c.tag)
		allocs := testing.AllocsPerRun(100, func() { _, _ = Skeleton(tag, c.skeleton) })
		test.RequireEqual(t, c.allocs, allocs, "%s %q", c.tag, c.skeleton)
	}
}

// BenchmarkSkeleton measures [Skeleton] for skeletons that a pattern matches,
// and for those that take several.
func BenchmarkSkeleton(b *testing.B) {
	tag := locale.MustParse("en")
	for _, s := range [...]string{"yMMMd", "jm", "yMMMMEEEEdjmz", "GyMMMEdhmsSSSvvvv"} {
		b.Run("skeleton="+s, func(b *testing.B) {
			for b.Loop() {
				_, _ = Skeleton(tag, s)
			}
		})
	}
}

// BenchmarkSkeletonValidityError measures [SkeletonValidityError].
func BenchmarkSkeletonValidityError(b *testing.B) {
	for _, s := range [...]string{"yMMMd", "GyMMMEdhmsSSSvvvv", "yMMMi", "Cm"} {
		b.Run("skeleton="+s, func(b *testing.B) {
			for b.Loop() {
				_ = SkeletonValidityError(s)
			}
		})
	}
}

// TestErrors ensures that the errors have the text and wrap the errors
// that [fmt.Errorf] would give them.
func TestErrors(t *testing.T) {
	test.RequireEqual(t, "invalid skeleton", ErrSyntax.Error())
	test.RequireSameErr(t, fmt.Errorf("%w: no fields", ErrSyntax), errNoFields)
	test.RequireSameErr(t, fmt.Errorf("%w: unknown field", ErrSyntax), errUnknownField)
	test.RequireEqual(t, "invalid pattern: unknown field", errPatternField.Error())
	test.RequireErrIs(t, ErrSyntax, errPatternField)
}
