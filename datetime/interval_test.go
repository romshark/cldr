package datetime

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// icuRanges are the ranges of testdata/intervals.txt.
var icuRanges = func() [][2]time.Time {
	z := time.FixedZone("Custom", -(3*3600 + 30*60))
	d := func(y int, m time.Month, day, h, min, s, ms int) time.Time {
		return time.Date(y, m, day, h, min, s, ms*1e6, z)
	}
	return [][2]time.Time{
		{d(2026, 12, 5, 15, 4, 5, 123), d(2026, 12, 5, 15, 4, 5, 678)},
		{d(2026, 12, 5, 15, 4, 5, 0), d(2026, 12, 5, 15, 4, 42, 0)},
		{d(2026, 12, 5, 15, 4, 5, 0), d(2026, 12, 5, 15, 47, 30, 0)},
		{d(2026, 12, 5, 13, 4, 5, 0), d(2026, 12, 5, 15, 47, 30, 0)},
		{d(2026, 12, 5, 9, 15, 0, 0), d(2026, 12, 5, 15, 4, 5, 0)},
		{d(2026, 12, 5, 11, 30, 0, 0), d(2026, 12, 5, 12, 0, 0, 0)},
		{d(2026, 12, 3, 9, 15, 0, 0), d(2026, 12, 5, 15, 4, 5, 0)},
		{d(2026, 11, 28, 15, 4, 5, 0), d(2026, 12, 5, 15, 4, 5, 0)},
		{d(2026, 12, 28, 22, 15, 0, 0), d(2027, 1, 3, 9, 30, 0, 0)},
		{d(-1, 6, 15, 12, 0, 0, 0), d(2, 6, 15, 12, 0, 0, 0)},
		{d(2026, 12, 5, 15, 47, 30, 0), d(2026, 12, 5, 15, 4, 5, 0)},
	}
}()

// TestIntervals ensures that the formats of [Interval] write the ranges
// in testdata/intervals.txt as ICU does.
func TestIntervals(t *testing.T) {
	file, err := os.Open("testdata/intervals.txt")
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
		// A locale, a skeleton, and the ranges in its format.
		fields := strings.Split(line, "\t")
		if len(fields) != 2+len(icuRanges) {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		f, err := Interval(tag, fields[1])
		test.RequireNoErr(t, err, "%s %s", tag, fields[1])
		for i, r := range icuRanges {
			test.RequireEqual(t,
				fields[2+i],
				f.Format(r[0], r[1]),
				"%s %s from %v to %v", tag, fields[1], r[0], r[1])
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestInterval ensures that the formats of [Interval] write the fields that
// differ between two times, once those that don't, and the end in the location
// of the start.
func TestInterval(t *testing.T) {
	start := time.Date(2026, time.December, 3, 15, 4, 0, 0, time.UTC)
	f := func(t *testing.T, tag, skeleton string, end time.Time, expect string) {
		t.Helper()
		format, err := Interval(locale.MustParse(tag), skeleton)
		test.RequireNoErr(t, err, "%s %s", tag, skeleton)
		test.RequireEqual(t, expect, format.Format(start, end), "%s %s", tag, skeleton)
	}

	f(t, "en", "yMMMd", start.AddDate(0, 0, 2), "Dec 3\u2009–\u20095, 2026")
	f(t, "en", "yMMMd", start.AddDate(0, 1, 0), "Dec 3, 2026\u2009–\u2009Jan 3, 2027")
	f(t, "en", "yMMMd", start.Add(time.Hour), "Dec 3, 2026")
	f(t, "en", "jm", start.Add(43*time.Minute), "3:04\u2009–\u20093:47\u202fPM")
	f(t, "en", "jm", start.Add(-6*time.Hour), "3:04\u202fPM\u2009–\u20099:04\u202fAM")
	f(t, "en", "yMMMdjm", start.Add(time.Hour),
		"Dec 3, 2026, 3:04\u2009–\u20094:04\u202fPM")
	f(t, "de", "yMMMd", start.AddDate(0, 0, 2), "3.–5. Dez. 2026")
	f(t, "ja", "yMMMd", start.AddDate(0, 0, 2), "2026年12月3日～5日")
	// The end is in the location of the start, a day later.
	later := start.Add(time.Hour).In(time.FixedZone("", 10*3600))
	f(t, "en", "yMMMd", later, "Dec 3, 2026")
	f(t, "en", "jm", later, "3:04\u2009–\u20094:04\u202fPM")
	// The fallback of kek has the later time first, and so do its interval formats.
	f(t, "kek", "y", start.AddDate(1, 0, 0), "2027–2026")
	f(t, "kek", "yMMMd", start.AddDate(0, 0, 2), "5\u2009–\u20093 Xkabʼlaj Po, 2026")
}

// TestIntervalZero ensures that the zero [IntervalFormat] writes a range
// of the zero [Format], or one time for a range within a day.
func TestIntervalZero(t *testing.T) {
	var f IntervalFormat
	start := time.Date(2026, time.December, 3, 15, 4, 0, 0, time.UTC)
	test.RequireEqual(t, "2026 M12 3, Thu", f.Format(start, start.Add(time.Hour)))
	test.RequireEqual(t,
		"2026 M12 3, Thu\u2009–\u20092026 M12 5, Sat",
		f.Format(start, start.AddDate(0, 0, 2)))
	root := &intervalLocales[localesByID[lookup(locale.Root)]]
	test.RequireEqual(t, intervalItems.item(root.fallback), noIntervals.fallback)
}

// TestIntervalErr ensures that [Interval] rejects [skeletonErrs] as [Skeleton]
// does, with the zero [IntervalFormat].
func TestIntervalErr(t *testing.T) {
	for _, c := range skeletonErrs {
		f, err := Interval(locale.MustParse(c.tag), c.skeleton)
		test.RequireErrIs(t, c.err, err, "%s %q", c.tag, c.skeleton)
		test.RequireEqual(t, c.msg, err.Error())
		test.RequireEqual(t, IntervalFormat{}, f, "%s %q", c.tag, c.skeleton)
	}
}

// FuzzInterval ensures that [Interval] fails on the skeletons that
// [SkeletonValidityError] rejects, and that its formats write the ranges
// of testdata/intervals.txt.
func FuzzInterval(f *testing.F) {
	for _, s := range testSkeletons(f) {
		f.Add(s)
	}
	en := locale.MustParse("en")
	f.Fuzz(func(t *testing.T, s string) {
		format, err := Interval(en, s)
		if checkErr := SkeletonValidityError(s); !checkErr.IsZero() {
			test.RequireEqual(t, checkErr.Error(), fmt.Sprint(err), "%q", s)
			return
		}
		if err != nil {
			return
		}
		for _, r := range icuRanges {
			_ = format.Format(r[0], r[1])
		}
	})
}

// TestIntervalAllocs ensures that the formats of [Interval] don't allocate
// to append ranges.
func TestIntervalAllocs(t *testing.T) {
	start := time.Date(2026, time.December, 3, 15, 4, 0, 0, time.UTC)
	for _, c := range [...]struct {
		skeleton string
		end      time.Time
		expect   string
	}{
		{"yMMMd", start.AddDate(0, 0, 2), "Dec 3\u2009–\u20095, 2026"},
		{
			"jm", start.AddDate(0, 0, 2),
			"12/3/2026, 3:04\u202fPM\u2009–\u200912/5/2026, 3:04\u202fPM",
		},
		{
			"yMMMdHms", start.Add(time.Second),
			"Dec 3, 2026, 15:04:00\u2009–\u200915:04:01",
		},
	} {
		f, err := Interval(locale.MustParse("en"), c.skeleton)
		test.RequireNoErr(t, err)
		var buf [128]byte
		allocs := testing.AllocsPerRun(100, func() {
			_ = f.Append(buf[:0], start, c.end)
		})
		test.RequireEqual(t, 0.0, allocs, c.skeleton)
		test.RequireEqual(t, c.expect, string(f.Append(buf[:0], start, c.end)))
	}
}

// BenchmarkInterval measures [Interval] for skeletons of a date, a time and both.
func BenchmarkInterval(b *testing.B) {
	tag := locale.MustParse("en")
	for _, s := range [...]string{"yMMMd", "jm", "yMMMEdjm"} {
		b.Run("skeleton="+s, func(b *testing.B) {
			for b.Loop() {
				_, _ = Interval(tag, s)
			}
		})
	}
}

// BenchmarkIntervalAppend measures [IntervalFormat.Append] for a range
// of days, one within a day, and one that the fallback writes.
func BenchmarkIntervalAppend(b *testing.B) {
	start := time.Date(2026, time.December, 3, 15, 4, 0, 0, time.UTC)
	for _, c := range [...]struct {
		name, skeleton string
		end            time.Time
	}{
		{"days", "yMMMd", start.AddDate(0, 0, 2)},
		{"hours", "yMMMdjm", start.Add(time.Hour)},
		{"fallback", "yMMMdHms", start.Add(time.Second)},
	} {
		f, err := Interval(locale.MustParse("en"), c.skeleton)
		test.RequireNoErr(b, err)
		var buf [128]byte
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				_ = f.Append(buf[:0], start, c.end)
			}
		})
	}
}
