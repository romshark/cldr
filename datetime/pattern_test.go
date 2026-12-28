package datetime

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestPatterns ensures that the formats of [Pattern] write times as ICU does
// in testdata/patterns.txt.
func TestPatterns(t *testing.T) {
	file, err := os.Open("testdata/patterns.txt")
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
		// A locale, a pattern, and the times in it.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+len(icuTimes) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Pattern(tag, fields[1])
		test.RequireNoErr(t, err, "%s %q", tag, fields[1])
		for i, tm := range icuTimes {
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

// TestPattern ensures that the formats of [Pattern] keep their hours with
// the keyword hc, take the digits of the keyword nu and write months in digits.
func TestPattern(t *testing.T) {
	f := func(t *testing.T, tag, p, expect string) {
		t.Helper()
		format, err := Pattern(locale.MustParse(tag), p)
		test.RequireNoErr(t, err, "%s %q", tag, p)
		tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
		test.RequireEqual(t, expect, format.Format(tm), "%s %q", tag, p)
	}

	f(t, "de", "EEEE, d. MMMM y, HH:mm", "Samstag, 5. Dezember 2026, 15:04")
	f(t, "en-u-hc-h23", "h:mm a, H:mm", "3:04 PM, 15:04")
	f(t, "en-u-nu-thai", "H:mm", "๑๕:๐๔")
	f(t, "ar-EG-u-nu-latn", "y-MM-dd", "2026-12-05")
	// haw writes Roman numerals for months only in [Date] formats.
	f(t, "haw", "d/M/y", "5/12/2026")
	f(t, "de-u-fw-sun", "e c", "7 7")
	f(t, "en", "", "")
}

// TestPatternZones ensures that without package zonenames, the fields V, VVV
// and VVVV write zones as ICU writes those it doesn't know, and that VV writes
// the names of locations, or else the IDs that ICU gives zones by offset.
func TestPatternZones(t *testing.T) {
	f := func(t *testing.T, tag string, loc *time.Location, expect string) {
		t.Helper()
		format, err := Pattern(locale.MustParse(tag), "V|VV|VVV|VVVV")
		test.RequireNoErr(t, err)
		tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
		test.RequireEqual(t, expect, format.Format(tm), "%s %q", tag, loc)
	}

	la := time.FixedZone("America/Los_Angeles", -8*3600)
	f(t, "en", la, "unk|America/Los_Angeles|Unknown Location|GMT-08:00")
	f(t, "de", time.UTC, "unk|UTC|Unbekannt|GMT+00:00")
	// The root locale has no exemplar city of Etc/Unknown.
	f(t, "und", time.FixedZone("", -(3*3600+30*60)), "unk|GMT-03:30|Unknown|GMT-03:30")
	f(t, "en", time.FixedZone("", 3630), "unk|GMT+01:00:30|Unknown Location|GMT+01:00:30")
	// ICU leaves out seconds without hours and minutes.
	f(t, "en", time.FixedZone("", -30), "unk|GMT|Unknown Location|GMT-00:00:30")
	f(t, "en", time.FixedZone("", 0), "unk|GMT|Unknown Location|GMT+00:00")
	berlin := time.FixedZone("/usr/share/zoneinfo/Europe/Berlin", 3600)
	f(t, "en", berlin, "unk|Europe/Berlin|Unknown Location|GMT+01:00")
	tz := time.FixedZone("/etc/tz", 3600)
	f(t, "en", tz, "unk|GMT+01:00|Unknown Location|GMT+01:00")
}

// TestPatternCanonical ensures that [Pattern] writes fields longer than those
// of package datetime as the fields that ICU writes the same.
func TestPatternCanonical(t *testing.T) {
	f := func(t *testing.T, p, expect string) {
		t.Helper()
		format, err := Pattern(locale.MustParse("en"), p)
		test.RequireNoErr(t, err, "%q", p)
		test.RequireEqual(t, expect, format.pattern, "%q", p)
	}

	f(t, "EEEEEEE, d MMM y", "E, d MMM y")
	f(t, "UU 'EEEEEEE' GGGGGG", "yy 'EEEEEEE' G")
	f(t, "HHHHHHHHHHHH:mm", "HHHHHHHHHH:mm")
	f(t, "SSSSSSSSSSSSSSSS aaaaaa bbbbbbb BBBBBBB", "SSSSSSSSSSSSS a bbbbbb BBBBBB")
	f(t, "zzzzz ZZZZZZ", "zzzz ZZZZ")
	f(t, "QQQQQQ eeeeeee ccccccc", "QQQQQ eee ccc")
	f(t, "'o''clock' h", "'o''clock' h")
}

// TestPatternYears ensures that the formats of [Pattern] write years BC
// and of more than 4 digits as ICU does.
func TestPatternYears(t *testing.T) {
	f := func(t *testing.T, tag string, year int, expect string) {
		t.Helper()
		format, err := Pattern(locale.MustParse(tag), "y yy yyyy u uu uuuu r rr U UU G")
		test.RequireNoErr(t, err)
		tm := time.Date(year, time.July, 1, 0, 0, 0, 0, time.UTC)
		test.RequireEqual(t, expect, format.Format(tm), "%s %d", tag, year)
	}

	f(t, "en", 0, "1 01 0001 0 00 0000 0 00 1 01 BC")
	f(t, "en", -1, "2 02 0002 -1 -01 -0001 -1 -01 2 02 BC")
	f(t, "en", -123, "124 24 0124 -123 -123 -0123 -123 -123 124 24 BC")
	f(t, "en", 10000, "10000 00 10000 10000 10000 10000 10000 10000 10000 00 AD")
	f(t, "ar-EG", 0, "١ ٠١ ٠٠٠١ ٠ ٠٠ ٠٠٠٠ ٠ ٠٠ ١ ٠١ ق.م")
}

// patternErrs are patterns that [Pattern] rejects.
var patternErrs = [...]struct {
	pattern string
	err     error
	msg     string
}{
	{"y-ii", ErrSyntax, `datetime: pattern "y-ii": invalid pattern: unknown field ii`},
	{"jj:mm", ErrSyntax, `datetime: pattern "jj:mm": invalid pattern: unknown field jj`},
	{"h:mm C", ErrSyntax, `datetime: pattern "h:mm C": invalid pattern: unknown field C`},
	// TR35 defines O, OOOO, v, vvvv and X to XXXXX only.
	{"OO", ErrSyntax, `datetime: pattern "OO": invalid pattern: unknown field OO`},
	{"vvv", ErrSyntax, `datetime: pattern "vvv": invalid pattern: unknown field vvv`},
	{
		"XXXXXX", ErrSyntax,
		`datetime: pattern "XXXXXX": invalid pattern: unknown field XXXXXX`,
	},
	{
		"VVVVV", ErrSyntax,
		`datetime: pattern "VVVVV": invalid pattern: unknown field VVVVV`,
	},
	// ICU writes ordinals, such as 5th.
	{"MMMM ddd", ErrUnsupported, `datetime: pattern "MMMM ddd": unsupported field ddd`},
	{
		"'a''b' i", ErrSyntax,
		`datetime: pattern "'a''b' i": invalid pattern: unknown field i`,
	},
}

// TestPatternErr ensures that [Pattern], [ValidatePattern] and
// [PatternValidityError] reject [patternErrs] with a [PatternError].
func TestPatternErr(t *testing.T) {
	for _, c := range patternErrs {
		f, err := Pattern(locale.MustParse("en"), c.pattern)
		test.RequireErrIs(t, c.err, err, "%q", c.pattern)
		test.RequireTrue(t, errors.As(err, new(PatternError)), "%q", c.pattern)
		test.RequireEqual(t, c.msg, err.Error())
		test.RequireEqual(t, Format{}, f)
		test.RequireEqual(t, c.msg, ValidatePattern(c.pattern).Error())
		perr := PatternValidityError(c.pattern)
		test.RequireErrIs(t, c.err, perr.Unwrap(), "%q", c.pattern)
		test.RequireEqual(t, c.msg, perr.Error())
	}
}

// TestPatternValid ensures that [ValidatePattern] and [PatternValidityError]
// accept quoted letters, l, which ICU ignores, and patterns without fields.
func TestPatternValid(t *testing.T) {
	for _, p := range [...]string{
		"", "'ii'", "'o''clock' h", "h 'ii", "'i'' i", "l", "y年M月d日",
	} {
		test.RequireNoErr(t, ValidatePattern(p), "%q", p)
		err := PatternValidityError(p)
		test.RequireTrue(t, err.IsZero(), "%q", p)
		test.RequireEqual(t, PatternError{}, err)
		test.RequireEqual(t, "datetime: valid pattern", err.Error())
		test.RequireNoErr(t, err.Unwrap())
	}
}

// TestPatternValidityErrorAllocs ensures that [PatternValidityError] doesn't
// allocate, whether the pattern is valid or not.
func TestPatternValidityErrorAllocs(t *testing.T) {
	patterns := []string{"yyyy-MM-dd'T'HH:mm:ss.SSSXXX", "EEEEEEE"}
	for _, c := range patternErrs {
		patterns = append(patterns, c.pattern)
	}
	for _, p := range patterns {
		allocs := testing.AllocsPerRun(10, func() { _ = PatternValidityError(p) })
		test.RequireEqual(t, 0.0, allocs, "%q", p)
	}
}

// FuzzPattern ensures that [ValidatePattern] returns the error of [Pattern],
// that [PatternValidityError] doesn't allocate, and that the formats of [Pattern]
// write times.
func FuzzPattern(f *testing.F) {
	for _, p := range [...]string{"yyyy-MM-dd'T'HH:mm:ss.SSSXXX", "EEEEEEE", "'a''b"} {
		f.Add(p)
	}
	for _, c := range patternErrs {
		f.Add(c.pattern)
	}
	en := locale.MustParse("en")
	f.Fuzz(func(t *testing.T, p string) {
		format, err := Pattern(en, p)
		test.RequireEqual(t, fmt.Sprint(err), fmt.Sprint(ValidatePattern(p)), "%q", p)
		allocs := testing.AllocsPerRun(10, func() { _ = PatternValidityError(p) })
		test.RequireEqual(t, 0.0, allocs, "%q", p)
		if err == nil {
			for _, tm := range icuTimes {
				_ = format.Format(tm)
			}
		}
	})
}

// TestPatternAllocs ensures that [Pattern] allocates only the patterns and locale
// data that it changes, and that its formats don't allocate to append times.
func TestPatternAllocs(t *testing.T) {
	for _, c := range [...]struct {
		tag, pattern string
		allocs       float64
	}{
		{"en", "yyyy-MM-dd'T'HH:mm:ss.SSSXXX", 0},
		{"en", "EEE, d MMM yyyy 'w' w", 0},
		{"en", "V VV VVV VVVV", 0},
		// The pattern with E for EEEEEEE.
		{"en", "EEEEEEE", 1},
		// The locale data without Roman numerals.
		{"haw", "d/M/y", 1},
	} {
		tag := locale.MustParse(c.tag)
		allocs := testing.AllocsPerRun(100, func() { _, _ = Pattern(tag, c.pattern) })
		test.RequireEqual(t, c.allocs, allocs, "%s %q", c.tag, c.pattern)
		f, err := Pattern(tag, c.pattern)
		test.RequireNoErr(t, err)
		var buf [128]byte
		allocs = testing.AllocsPerRun(100, func() { _ = f.Append(buf[:0], icuTimes[0]) })
		test.RequireEqual(t, 0.0, allocs, "%s %q", c.tag, c.pattern)
	}
}

// BenchmarkPattern measures [Pattern] for a pattern of fields that package datetime
// writes as they are, and one that it shortens.
func BenchmarkPattern(b *testing.B) {
	tag := locale.MustParse("en")
	for _, p := range [...]string{"yyyy-MM-dd'T'HH:mm:ss.SSSXXX", "EEEEEEE, d MMM y"} {
		b.Run("pattern="+p, func(b *testing.B) {
			for b.Loop() {
				_, _ = Pattern(tag, p)
			}
		})
	}
}
