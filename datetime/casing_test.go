package datetime

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// contexts holds the contexts in the order of the results of testdata/casing.txt.
var contexts = [...]casing.Context{
	casing.MidSentence, casing.Menu, casing.StandAlone, casing.SentenceStart,
}

// TestCasing ensures that the formats of each locale that ICU has capitalize
// times and ranges by context as in testdata/casing.txt.
func TestCasing(t *testing.T) {
	file, err := os.Open("testdata/casing.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var formats []string
	count := 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if fields[0] == "formats" {
			formats = fields[1:]
			continue
		}
		// The locale, then each format whose results differ by context and its results.
		if len(fields)%(1+len(contexts)) != 1 {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		expect := make(map[string][]string)
		for i := 1; i < len(fields); i += 1 + len(contexts) {
			expect[fields[i]] = fields[i+1 : i+1+len(contexts)]
		}
		for _, item := range formats {
			results := expect[item]
			for i, c := range contexts {
				actual := formatItem(t, tag, item, c)
				if results == nil {
					results = []string{actual, actual, actual, actual}
				}
				test.RequireEqual(t, results[i], actual, "%s in %s for %d", item, tag, c)
				count++
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 50000 {
		t.Fatalf("only %d results", count)
	}
}

// casingStart is the time of the formats of testdata/casing.txt,
// and the start of its ranges.
var casingStart = time.Date(2026, time.June, 3, 15, 4, 0, 0, time.UTC)

// formatItem returns the result of item, a format of testdata/casing.txt,
// in tag and the context c.
func formatItem(t *testing.T, tag locale.Tag, item string, c casing.Context) string {
	t.Helper()
	kind, arg, _ := strings.Cut(item, ":")
	switch kind {
	case "p":
		f, err := Pattern(tag, arg)
		test.RequireNoErr(t, err)
		return f.For(c).Format(casingStart)
	case "d":
		length := Full
		if arg == "long" {
			length = Long
		}
		return Date(tag, length).For(c).Format(casingStart)
	}
	skeleton, end, _ := strings.Cut(arg, ":")
	f, err := Interval(tag, skeleton)
	test.RequireNoErr(t, err)
	e, err := time.Parse("2006-01-02T15:04", end)
	test.RequireNoErr(t, err)
	return f.For(c).Format(casingStart, e)
}

// TestFor ensures that [Format.For] capitalizes only the first field, by the context
// transforms of its usage, and only names but at the start of a sentence.
func TestFor(t *testing.T) {
	f := func(t *testing.T, tag, pattern string, c casing.Context, expect string) {
		t.Helper()
		p, err := Pattern(locale.MustParse(tag), pattern)
		test.RequireNoErr(t, err)
		actual := p.For(c).Format(casingStart)
		test.RequireEqual(t, expect, actual, "%q in %s for %d", pattern, tag, c)
	}

	f(t, "fr", "MMMM", casing.MidSentence, "juin")
	f(t, "fr", "MMMM", casing.Menu, "juin")
	f(t, "fr", "MMMM", casing.StandAlone, "Juin")
	f(t, "fr", "MMMM", casing.SentenceStart, "Juin")
	f(t, "fr", "MMMM", casing.Context(9), "juin")
	f(t, "fr", "EEEE d MMMM", casing.StandAlone, "Mercredi 3 juin")
	f(t, "fr", "d MMMM", casing.SentenceStart, "3 juin")
	// Literals don't count as fields.
	f(t, "fr", "'le' EEEE", casing.SentenceStart, "le Mercredi")
	f(t, "uk", "cccc", casing.Menu, "Середа")
	// Only the start of a sentence capitalizes other fields.
	f(t, "es", "B", casing.StandAlone, "de la tarde")
	f(t, "es", "B", casing.SentenceStart, "De la tarde")
	// i titlecases to İ in az.
	f(t, "az", "MMMM", casing.SentenceStart, "İyun")
	f(t, "en", "MMMM", casing.SentenceStart, "June")
	// pt-PT transforms only names of languages, so it doesn't take
	// the transforms of days of pt.
	f(t, "pt", "EEEE", casing.Menu, "Quarta-feira")
	f(t, "pt-PT", "EEEE", casing.Menu, "quarta-feira")
	f(t, "pt-AO", "EEEE", casing.Menu, "quarta-feira")
	test.RequireEqual(t, "2026 M06 3, Wed",
		Format{}.For(casing.SentenceStart).Format(casingStart))
}

// TestUsage ensures that [usage] picks the usages of fields as ICU's
// SimpleDateFormat does, with none for narrow and numeric fields.
func TestUsage(t *testing.T) {
	for field, expect := range map[string]int{
		"G": eraAbbrUsage, "GGG": eraAbbrUsage, "GGGG": eraNameUsage, "GGGGG": noUsage,
		"MM": noUsage, "MMM": monthFormatUsage, "MMMM": monthFormatUsage,
		"MMMMM": noUsage, "LLL": monthStandAloneUsage, "LLLL": monthStandAloneUsage,
		"LLLLL": noUsage, "E": dayFormatUsage, "EEEE": dayFormatUsage, "EEEEE": noUsage,
		"EEEEEE": dayFormatUsage, "ee": noUsage, "eee": dayFormatUsage,
		"eeeee": noUsage, "cc": noUsage, "ccc": dayStandAloneUsage,
		"cccccc": dayStandAloneUsage, "ccccc": noUsage, "a": noUsage, "zzzz": noUsage,
	} {
		test.RequireEqual(t, expect, usage(field[0], len(field)), "%s", field)
	}
}

// TestIntervalFor ensures that [IntervalFormat.For] capitalizes only the first time
// of a range.
func TestIntervalFor(t *testing.T) {
	f := func(
		t *testing.T, tag, skeleton string, c casing.Context, end time.Time,
		expect string,
	) {
		t.Helper()
		i, err := Interval(locale.MustParse(tag), skeleton)
		test.RequireNoErr(t, err)
		actual := i.For(c).Format(casingStart, end)
		test.RequireEqual(t, expect, actual, "%q in %s for %d", skeleton, tag, c)
	}

	aug := casingStart.AddDate(0, 2, 0)
	f(t, "fr", "yMMMM", casing.MidSentence, aug, "juin\u2009–\u2009août 2026")
	f(t, "fr", "yMMMM", casing.StandAlone, aug, "Juin\u2009–\u2009août 2026")
	// The fallback, and the date of a range of times within a day.
	f(t, "fr", "MMMMEEEEdjm", casing.StandAlone, aug.Add(2*time.Hour),
		"Mercredi 3 juin à 15:04\u2009–\u2009lundi 3 août à 17:04")
	f(t, "fr", "MMMMEEEEdjm", casing.SentenceStart, casingStart.Add(2*time.Hour),
		"Mercredi 3 juin, 15:04\u2009–\u200917:04")
	f(t, "fr", "yMMMM", casing.SentenceStart, casingStart, "Juin 2026")
	test.RequireEqual(t, "2026 M06 3, Wed",
		IntervalFormat{}.For(casing.SentenceStart).Format(casingStart, casingStart))
}

// TestForAllocs ensures that [Format.Append] doesn't allocate to capitalize.
func TestForAllocs(t *testing.T) {
	p, err := Pattern(locale.MustParse("fr"), "EEEE d MMMM")
	test.RequireNoErr(t, err)
	f := p.For(casing.SentenceStart)
	buf := make([]byte, 0, 64)
	test.RequireEqual(t, 0.0,
		testing.AllocsPerRun(100, func() { _ = f.Append(buf[:0], casingStart) }))
}
