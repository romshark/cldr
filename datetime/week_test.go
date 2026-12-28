package datetime

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// weekLines returns the fields after the kind of the lines of testdata/weeks.txt
// that start with kind.
func weekLines(t *testing.T, kind string) [][]string {
	t.Helper()
	file, err := os.Open("testdata/weeks.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var lines [][]string
	s := bufio.NewScanner(file)
	for s.Scan() {
		if rest, ok := strings.CutPrefix(s.Text(), kind+"\t"); ok {
			lines = append(lines, strings.Split(rest, "\t"))
		}
	}
	test.RequireNoErr(t, s.Err())
	return lines
}

// dayNames holds the day names of testdata/weeks.txt by [time.Weekday].
var dayNames = [...]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// TestWeeksICU ensures that [FirstDayOf], [MinDaysOf] and [IsWeekend] match ICU
// in testdata/weeks.txt.
func TestWeeksICU(t *testing.T) {
	lines := weekLines(t, "locale")
	for _, fields := range lines {
		if len(fields) != 4 {
			t.Fatalf("line %q", fields)
		}
		tag := locale.MustParse(fields[0])
		test.RequireEqual(t, fields[1], dayNames[FirstDayOf(tag)], "%s", tag)
		test.RequireEqual(t, fields[2], strconv.Itoa(MinDaysOf(tag)), "%s", tag)
		var weekend []string
		for d := time.Sunday; d <= time.Saturday; d++ {
			if IsWeekend(tag, d) {
				weekend = append(weekend, dayNames[d])
			}
		}
		test.RequireEqual(t, fields[3], strings.Join(weekend, " "), "%s", tag)
	}
	if len(lines) < 250 {
		t.Fatalf("only %d locales", len(lines))
	}
}

// TestWeekRegion ensures that [FirstDayOf] takes the region of the keywords rg and sd,
// unless they lack a value.
func TestWeekRegion(t *testing.T) {
	f := func(t *testing.T, tag string, expect time.Weekday) {
		t.Helper()
		test.RequireEqual(t, expect, FirstDayOf(locale.MustParse(tag)), "%s", tag)
	}

	f(t, "en-US-u-rg-gbzzzz", time.Monday)
	f(t, "en-US-u-rg-trzzzz", time.Monday)
	f(t, "en-u-sd-gbsct", time.Monday)
	// The keywords rg and gb.
	f(t, "en-US-u-rg-gb", time.Sunday)
	f(t, "en-u-sd", time.Sunday)
}

// TestWeekNumberICU ensures that [weekNumber] matches ICU in testdata/weeks.txt.
func TestWeekNumberICU(t *testing.T) {
	lines := weekLines(t, "week")
	for _, fields := range lines {
		if len(fields) != 4 {
			t.Fatalf("line %q", fields)
		}
		first := time.Weekday(slices.Index(dayNames[:], fields[0]))
		minDays, err := strconv.Atoi(fields[1])
		test.RequireNoErr(t, err)
		year, err := strconv.Atoi(fields[2])
		test.RequireNoErr(t, err)
		weeks := strings.Fields(fields[3])
		test.RequireEqual(t, 14, len(weeks), "%q", fields)
		for i, expect := range weeks {
			tm := time.Date(year, time.January, 1+i, 12, 0, 0, 0, time.UTC)
			if i >= 7 {
				tm = time.Date(year, time.December, 18+i, 12, 0, 0, 0, time.UTC)
			}
			y, w := weekNumber(tm, first, minDays)
			actual := strconv.Itoa(w)
			switch {
			case y == year-1:
				actual += "-"
			case y == year+1:
				actual += "+"
			case y != year:
				actual += "?"
			}
			test.RequireEqual(t, expect, actual, "%s %s %d", tm.Format(time.DateOnly),
				first, minDays)
		}
	}
	test.RequireEqual(t, 7*7*28, len(lines))
}

// TestWeekNumberISO ensures that [weekNumber] with Monday and 4 days matches
// [time.Time.ISOWeek], also before year 1.
func TestWeekNumberISO(t *testing.T) {
	end := time.Date(2401, time.January, 1, 0, 0, 0, 0, time.UTC)
	for tm := time.Date(-1, time.January, 1, 0, 0, 0, 0, time.UTC); tm.Before(end); {
		y, w := tm.ISOWeek()
		year, week := weekNumber(tm, time.Monday, 4)
		if year != y || week != w {
			t.Fatalf("%v: %d-W%d, ISO 8601 %d-W%d", tm, year, week, y, w)
		}
		tm = tm.AddDate(0, 0, 1)
	}
}

// TestWeekOf ensures that [WeekOf] honors the week data of a tag, the keywords
// fw and rg, and the location of a time.
func TestWeekOf(t *testing.T) {
	f := func(t *testing.T, tag string, tm time.Time, expectYear, expectWeek int) {
		t.Helper()
		year, week := WeekOf(locale.MustParse(tag), tm)
		test.RequireEqual(t,
			fmt.Sprintf("%d-W%d", expectYear, expectWeek),
			fmt.Sprintf("%d-W%d", year, week),
			"%s %v", tag, tm)
	}
	date := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 12, 0, 0, 0, time.UTC)
	}

	// 2027 starts on a Friday.
	f(t, "en-US", date(2027, time.January, 1), 2027, 1)
	f(t, "en-US", date(2026, time.December, 31), 2027, 1)
	f(t, "en-US", date(2026, time.December, 26), 2026, 52)
	f(t, "de", date(2027, time.January, 1), 2026, 53)
	f(t, "de", date(2027, time.January, 4), 2027, 1)
	f(t, "de-u-fw-sun", date(2027, time.January, 3), 2027, 1)
	f(t, "en-US-u-rg-dezzzz", date(2027, time.January, 3), 2026, 53)
	// pt-PT starts weeks on Sunday, like pt-BR, but needs 4 days in week 1, like de.
	f(t, "pt-PT", date(2027, time.January, 2), 2026, 52)
	f(t, "pt-PT", date(2027, time.January, 3), 2027, 1)
	f(t, "pt", date(2027, time.January, 2), 2027, 1)
	// ar-EG starts weeks on Saturday.
	f(t, "ar-EG", date(2027, time.January, 1), 2027, 1)
	f(t, "ar-EG", date(2027, time.January, 2), 2027, 2)
	// 01:00 UTC on January 4 is still Sunday, January 3, in New York.
	ny := time.FixedZone("", -5*3600)
	f(t, "de", time.Date(2027, time.January, 4, 1, 0, 0, 0, time.UTC), 2027, 1)
	f(t, "de", time.Date(2027, time.January, 4, 1, 0, 0, 0, time.UTC).In(ny), 2026, 53)
}

// TestIsWeekend ensures that [IsWeekend] reports false for invalid days.
func TestIsWeekend(t *testing.T) {
	tag := locale.MustParse("en")
	for _, d := range [...]time.Weekday{-8, -1, 7, 8, 100} {
		test.RequireFalse(t, IsWeekend(tag, d), "%d", d)
	}
	test.RequireTrue(t, IsWeekend(tag, time.Sunday))
}

// TestWeekAllocs ensures that the week functions don't allocate.
func TestWeekAllocs(t *testing.T) {
	tm := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, s := range [...]string{"en", "de-CH", "en-US-u-fw-mon-rg-dezzzz"} {
		tag := locale.MustParse(s)
		allocs := testing.AllocsPerRun(100, func() {
			_ = FirstDayOf(tag)
			_ = MinDaysOf(tag)
			_ = IsWeekend(tag, time.Saturday)
			_, _ = WeekOf(tag, tm)
		})
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkWeekOf measures [FirstDayOf] and [WeekOf].
func BenchmarkWeekOf(b *testing.B) {
	tm := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, s := range [...]string{"en", "en-US", "de-CH", "en-US-u-rg-dezzzz"} {
		tag := locale.MustParse(s)
		b.Run("func=FirstDayOf/tag="+s, func(b *testing.B) {
			for b.Loop() {
				_ = FirstDayOf(tag)
			}
		})
		b.Run("func=WeekOf/tag="+s, func(b *testing.B) {
			for b.Loop() {
				_, _ = WeekOf(tag, tm)
			}
		})
	}
}
