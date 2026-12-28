package spellout

import (
	"bufio"
	"math"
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

// TestCasing ensures that the formats of each locale that ICU has capitalize
// numbers and durations by context as in testdata/casing.txt.
func TestCasing(t *testing.T) {
	file, err := os.Open("testdata/casing.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	// The numbers of testdata/casing.cpp.
	defaultNumbers := []string{"0", "1", "2", "3", "8", "22", "101", "-3", "2.5"}
	otherNumbers := []string{"2", "22"}
	seconds := []string{"62"}
	lines := map[string][]string{}
	count := 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		// The locale, then = and an earlier locale, or each number whose results
		// differ by context and its results.
		fields := strings.Split(line, "\t")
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
		check := func(f Format, item, x string) {
			t.Helper()
			results, ok := expect[item]
			delete(expect, item)
			for i, c := range contexts {
				var actual string
				if strings.Contains(x, ".") {
					v, err := strconv.ParseFloat(x, 64)
					test.RequireNoErr(t, err)
					actual = f.For(c).FormatFloat(v)
				} else {
					v, err := strconv.ParseInt(x, 10, 64)
					test.RequireNoErr(t, err)
					actual = f.For(c).FormatInt(v)
				}
				if !ok {
					results = []string{actual, actual, actual, actual}
				}
				test.RequireEqual(t, results[i], actual, "%s in %s for %d", item, tag, c)
				count++
			}
		}
		for i, name := range RuleSets(tag) {
			f, err := WithRuleSet(tag, name)
			test.RequireNoErr(t, err)
			numbers := otherNumbers
			if i == 0 {
				numbers = defaultNumbers
			}
			for _, x := range numbers {
				check(f, "s:%"+name+":"+x, x)
			}
		}
		for _, name := range DurationRuleSets(tag) {
			f, err := DurationWithRuleSet(tag, name)
			test.RequireNoErr(t, err)
			for _, x := range seconds {
				check(f, "d:%"+name+":"+x, x)
			}
		}
		if len(expect) > 0 {
			t.Fatalf("%s: unchecked %v", tag, expect)
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 40000 {
		t.Fatalf("only %d results", count)
	}
}

// TestFor ensures that [Format.For] capitalizes what it appends by context
// with the casing rules of the locale.
func TestFor(t *testing.T) {
	f := func(t *testing.T, tag string, c casing.Context, x int64, expect string) {
		t.Helper()
		f := New(locale.MustParse(tag)).For(c)
		test.RequireEqual(t, expect, f.FormatInt(x), "%s %d", tag, c)
		test.RequireEqual(t,
			"x "+expect,
			string(f.AppendInt([]byte("x "), x)),
			"%s %d", tag, c)
	}
	f(t, "en", casing.MidSentence, 22, "twenty-two")
	f(t, "en", casing.Menu, 22, "Twenty-two")
	f(t, "en-GB", casing.StandAlone, 22, "Twenty-two")
	f(t, "fr", casing.Menu, 22, "vingt-deux")
	f(t, "fr", casing.SentenceStart, 22, "Vingt-deux")
	f(t, "tr", casing.SentenceStart, 2, "\u0130ki")
	f(t, "az", casing.SentenceStart, 2, "\u0130ki")
	f(t, "en", casing.SentenceStart, math.MaxInt64, "9,223,372,036,854,775,807")
	test.RequireEqual(t, "Two point five",
		New(locale.MustParse("en")).For(casing.SentenceStart).FormatFloat(2.5))
	test.RequireEqual(t, "1:02",
		Duration(locale.MustParse("en")).For(casing.SentenceStart).FormatInt(62))
	test.RequireEqual(t, "1", Format{}.For(casing.SentenceStart).FormatInt(1))
}

// TestForAllocs ensures that capitalizing doesn't allocate
// where the buffer has room for the capitals.
func TestForAllocs(t *testing.T) {
	en := New(locale.MustParse("en")).For(casing.Menu)
	tr := New(locale.MustParse("tr")).For(casing.SentenceStart)
	var buf [256]byte
	allocs := testing.AllocsPerRun(100, func() {
		_ = en.AppendInt(buf[:0], 22)
		_ = tr.AppendInt(buf[:0], 2)
		_ = tr.AppendFloat(buf[:0], 2.5)
	})
	test.RequireEqual(t, 0.0, allocs)
}
