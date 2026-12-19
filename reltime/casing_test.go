package reltime

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// contexts holds the contexts in the order of the results of testdata/casing.txt.
var contexts = [...]casing.Context{
	casing.MidSentence, casing.Menu, casing.StandAlone, casing.SentenceStart,
}

// TestCasing ensures that the long formats of each locale that ICU has capitalize
// relative times by context as in testdata/casing.txt.
func TestCasing(t *testing.T) {
	file, err := os.Open("testdata/casing.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var times []string
	lines := map[string][]string{}
	count := 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if fields[0] == "times" {
			times = fields[1:]
			continue
		}
		// The locale, then = and an earlier locale, or each relative time whose
		// results differ by context and its results.
		if len(fields) == 3 && fields[1] == "=" {
			fields = append([]string{fields[0]}, lines[fields[2]]...)
		}
		lines[fields[0]] = fields[1:]
		if len(fields)%(1+len(contexts)) != 1 {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		expect := make(map[string][]string)
		for i := 1; i < len(fields); i += 1 + len(contexts) {
			expect[fields[i]] = fields[i+1 : i+1+len(contexts)]
		}
		for _, item := range times {
			// f or n for Format or FormatNumeric, a unit and an offset.
			parts := strings.Split(item, ":")
			x, err := strconv.ParseInt(parts[2], 10, 64)
			test.RequireNoErr(t, err)
			results := expect[item]
			for i, c := range contexts {
				f := Long(tag, units[parts[1]]).For(c)
				actual := f.Format(x)
				if parts[0] == "n" {
					actual = f.FormatNumeric(x)
				}
				if results == nil {
					results = []string{actual, actual, actual, actual}
				}
				test.RequireEqual(t, results[i], actual, "%s in %s for %d", item, tag, c)
				count++
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 25000 {
		t.Fatalf("only %d results", count)
	}
}

// TestFor ensures that [Format.For] capitalizes what it appends
// at the start of a sentence only, with the casing rules of the locale.
func TestFor(t *testing.T) {
	f := func(t *testing.T, tag string, c casing.Context, x int64, expect string) {
		t.Helper()
		f := Long(locale.MustParse(tag), Day).For(c)
		requireFormat(t, f, x, expect, "%s %d", tag, c)
	}
	f(t, "fr", casing.MidSentence, -1, "hier")
	f(t, "fr", casing.SentenceStart, -1, "Hier")
	f(t, "fr", casing.SentenceStart, -3, "Il y a 3 jours")
	f(t, "fr", casing.Menu, -1, "hier")
	f(t, "fr", casing.StandAlone, -1, "hier")
	f(t, "en", casing.Menu, 3, "in 3 days")
	f(t, "en", casing.SentenceStart, 3, "In 3 days")
	f(t, "tr", casing.SentenceStart, 3, "3 gün sonra")
	requireNumeric(t, Long(locale.MustParse("en"), Day).For(casing.SentenceStart), -1,
		"1 day ago")
	requireNumeric(t, Long(locale.MustParse("en"), Day).For(casing.SentenceStart), 1,
		"In 1 day")
	requireFormat(t, Format{}.For(casing.SentenceStart), int64(-1), "Last year")
}
