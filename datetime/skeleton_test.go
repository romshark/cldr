package datetime

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestSkeletons ensures that [Skeleton] finds the patterns in testdata/skeletons.txt
// and formats times with them as ICU does, and fails where they have fields
// that package datetime doesn't support.
func TestSkeletons(t *testing.T) {
	file, err := os.Open("testdata/skeletons.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	times := [...]time.Time{
		time.Date(2026, time.December, 5, 15, 4, 5, 678e6,
			time.FixedZone("", -(3*3600+30*60))),
		time.Date(2027, time.January, 4, 0, 8, 7, 9e6, time.FixedZone("", 3600)),
		time.Date(2026, time.June, 7, 12, 0, 0, 0, time.FixedZone("", 5*3600+45*60)),
	}
	lines, failures := 0, 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines++
		// A locale, a skeleton, its pattern, and the times in it.
		fields := strings.Split(line, "\t")
		if len(fields) != 3+len(times) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		if field, ok := unsupportedField(fields[2]); ok {
			test.RequireErrIs(t, errUnsupported, err, "%s %s", tag, fields[1])
			test.RequireErrContains(t, err, field, "%s %s", tag, fields[1])
			failures++
			continue
		}
		test.RequireNoErr(t, err, "%s %s", tag, fields[1])
		test.RequireEqual(t, fields[2], f.pattern, "%s %s", tag, fields[1])
		for i, tm := range times {
			test.RequireEqual(t,
				fields[3+i],
				f.Format(tm),
				"%s %s at %v", tag, fields[1], tm)
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 || failures == 0 {
		t.Fatalf("%d test lines, %d of failures", lines, failures)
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

// TestSkeletonErr ensures that [Skeleton] fails on invalid skeletons,
// and on fields of skeletons or patterns that package datetime doesn't support.
func TestSkeletonErr(t *testing.T) {
	f := func(t *testing.T, tag, skeleton string, expect error, msg string) {
		t.Helper()
		_, err := Skeleton(locale.MustParse(tag), skeleton)
		test.RequireErrIs(t, expect, err, "%s %s", tag, skeleton)
		test.RequireEqual(t, msg, err.Error())
	}

	f(t, "en", "", errSyntax, `datetime: skeleton "": invalid skeleton: no fields`)
	f(t, "en", "y-M", errSyntax, `datetime: skeleton "y-M": invalid skeleton: '-'`)
	f(t, "en", "y'M'", errSyntax, `datetime: skeleton "y'M'": invalid skeleton: '\''`)
	f(t, "en", "yMMMi", errSyntax,
		`datetime: skeleton "yMMMi": invalid skeleton: unknown field i`)
	f(t, "en", "Cm", errUnsupported, `datetime: skeleton "Cm": unsupported field C`)
	f(t, "en", "yQQQ", errUnsupported, `datetime: skeleton "yQQQ": unsupported field Q`)
	f(t, "en", "yw", errUnsupported, `datetime: skeleton "yw": unsupported field w`)
	f(t, "en", "MMMMW", errUnsupported, `datetime: skeleton "MMMMW": unsupported field W`)
	f(t, "en", "yD", errUnsupported, `datetime: skeleton "yD": unsupported field D`)
	f(t, "en", "MEF", errUnsupported, `datetime: skeleton "MEF": unsupported field F`)
	f(t, "en", "Yw", errUnsupported, `datetime: skeleton "Yw": unsupported field w`)
	f(t, "en", "Y", errUnsupported,
		`datetime: skeleton "Y": unsupported field Y in pattern "Y"`)
	f(t, "en", "hmb", errUnsupported,
		`datetime: skeleton "hmb": unsupported field b in pattern "h:mm\u202fb"`)
	f(t, "en", "hmZ", errUnsupported,
		`datetime: skeleton "hmZ": unsupported field Z in pattern "h:mm\u202fa Z"`)
	f(t, "en", "Md e", errSyntax, `datetime: skeleton "Md e": invalid skeleton: ' '`)
	f(t, "en", "Mde", errUnsupported,
		`datetime: skeleton "Mde": unsupported field e in pattern "e, M/d"`)
	// gd has an available format with Y.
	f(t, "gd", "yMMM", errUnsupported,
		`datetime: skeleton "yMMM": unsupported field Y in pattern "LLL Y"`)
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
	// The keyword hc overrides the region, and invalid values are ignored.
	f(t, "en-u-hc-h23", 'H')
	f(t, "en-GB-u-hc-h12", 'h')
	f(t, "ja-u-hc-h11", 'K')
	f(t, "en-u-hc-h24", 'k')
	f(t, "en-GB-u-hc-h25", 'H')
}

// TestSkeletonAllocs ensures that the formats of [Skeleton] don't allocate
// to append times.
func TestSkeletonAllocs(t *testing.T) {
	f, err := Skeleton(locale.MustParse("zh-Hant"), "GyMMMEdBhmsSSSz")
	test.RequireNoErr(t, err)
	tm := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.FixedZone("", 3600))
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() { _ = f.Append(buf[:0], tm) })
	test.RequireEqual(t, 0.0, allocs)
	test.RequireEqual(t, "西元2026年12月5日 週六 中午12:00:00.000 [GMT+1]",
		string(f.Append(buf[:0], tm)))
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
