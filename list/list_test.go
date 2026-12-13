package list

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// styles holds the formats of testdata/*.txt by name.
var styles = map[string]func(locale.Tag) Format{
	"and-wide":    func(tag locale.Tag) Format { return And(tag, Wide) },
	"and-short":   func(tag locale.Tag) Format { return And(tag, Short) },
	"and-narrow":  func(tag locale.Tag) Format { return And(tag, Narrow) },
	"or-wide":     func(tag locale.Tag) Format { return Or(tag, Wide) },
	"or-short":    func(tag locale.Tag) Format { return Or(tag, Short) },
	"or-narrow":   func(tag locale.Tag) Format { return Or(tag, Narrow) },
	"unit-wide":   func(tag locale.Tag) Format { return Unit(tag, Wide) },
	"unit-short":  func(tag locale.Tag) Format { return Unit(tag, Short) },
	"unit-narrow": func(tag locale.Tag) Format { return Unit(tag, Narrow) },
}

// readICU calls f with the format and the fields of each line of testdata/name,
// and returns the number of lines.
func readICU(t *testing.T, name string, fields int, f func(Format, []string)) int {
	t.Helper()
	file, err := os.Open("testdata/" + name)
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		v := strings.Split(line, "\t")
		style, ok := styles[v[1]]
		if len(v) != 2+fields || !ok {
			t.Fatalf("line %q", line)
		}
		f(style(locale.MustParse(v[0])), v)
		count++
	}
	test.RequireNoErr(t, s.Err())
	return count
}

// requireList ensures that f formats and appends items as expect.
func requireList(t *testing.T, f Format, expect string, items []string, msg ...any) {
	t.Helper()
	test.RequireEqual(t, expect, f.Format(items...), msg...)
	test.RequireEqual(t, "x"+expect, string(f.Append([]byte("x"), items...)), msg...)
}

// TestListsICU ensures that the formats match ICU on testdata/lists.txt.
func TestListsICU(t *testing.T) {
	count := readICU(t, "lists.txt", 3, func(f Format, line []string) {
		items := []string{"A", "B", "C", "D"}
		for n := 2; n <= 4; n++ {
			requireList(t, f, line[n], items[:n], "%q", line)
		}
	})
	if count < 900*9 {
		t.Fatalf("only %d lines", count)
	}
}

// TestContextsICU ensures that the contextual rules match ICU on testdata/contexts.txt.
func TestContextsICU(t *testing.T) {
	count := readICU(t, "contexts.txt", 3, func(f Format, line []string) {
		requireList(t, f, line[3], []string{"A", line[2]}, "%q", line)
		requireList(t, f, line[4], []string{"A", "B", line[2]}, "%q", line)
	})
	if count < 1000 {
		t.Fatalf("only %d lines", count)
	}
}

// TestLookup ensures that the formats ignore extensions, and that tags missing
// from the data inherit the lists of their parents.
func TestLookup(t *testing.T) {
	f := func(t *testing.T, tag, expect string) {
		t.Helper()
		for name, style := range styles {
			test.RequireEqual(t,
				style(locale.MustParse(expect)),
				style(locale.MustParse(tag)),
				"%s %s", tag, name)
		}
	}
	f(t, "en-US", "en")
	f(t, "en-IN", "en-001")
	f(t, "de-CH-1996", "de")
	f(t, "es-AR", "es-419")
	// The parent of zh-HK is zh, and that of zh-Hant und.
	f(t, "zh-HK", "zh")
	f(t, "zh-Hant-HK-u-nu-hanidec", "zh-Hant-HK")
	f(t, "xyz", "und")
	f(t, "de-XY", "de")
	// [locale.Parse] replaces iw with he.
	f(t, "iw", "he")
	f(t, "fr-CA-x-private", "fr-CA")
	f(t, "es-u-va-posix", "es")
}

// TestFormat ensures that [Format.Format] and [Format.Append] join items
// in the patterns of CLDR.
func TestFormat(t *testing.T) {
	en := And(locale.MustParse("en"), Wide)
	requireList(t, en, "", nil)
	requireList(t, en, "A", []string{"A"})
	requireList(t, en, "A and B", []string{"A", "B"})
	requireList(t, en, "A, B, C, D, and E", []string{"A", "B", "C", "D", "E"})
	requireList(t, en, " and ", []string{"", ""})
	requireList(t, en, ", , and ", []string{"", "", ""})
	requireList(t, en, "", []string{""})
	// The zero Format is the and list of the root locale.
	requireList(t, Format{}, "A, B, C", []string{"A", "B", "C"})
	test.RequireEqual(t, And(locale.Root, Wide), Format{})
	// The suffix of a pattern follows the item.
	mn := Or(locale.MustParse("mn"), Wide)
	requireList(t, mn, "A, B, C зэргийн аль нэг", []string{"A", "B", "C"})
	requireList(t, Unit(locale.MustParse("ja"), Narrow), "ABC", []string{"A", "B", "C"})
}

// TestRules ensures that the contextual rules of es and he change the separator
// before the last item only, and hold for invalid UTF-8.
func TestRules(t *testing.T) {
	es := And(locale.MustParse("es"), Wide)
	requireList(t, es, "Inés, Pedro y Juan", []string{"Inés", "Pedro", "Juan"})
	requireList(t, es, "Pedro, Inés y Juan", []string{"Pedro", "Inés", "Juan"})
	requireList(t, es, "Pedro, Juan e Inés", []string{"Pedro", "Juan", "Inés"})
	// Only the pattern two changes in unit-short, where end has no y.
	esUnit := Unit(locale.MustParse("es"), Short)
	requireList(t, esUnit, "Pedro e Inés", []string{"Pedro", "Inés"})
	requireList(t, esUnit, "Ana, Pedro, Inés", []string{"Ana", "Pedro", "Inés"})
	he := And(locale.MustParse("he"), Wide)
	requireList(t, he, "A ו-\xff", []string{"A", "\xff"})
	requireList(t, he, "A ו", []string{"A", ""})
	// The rules hold for es and he alone.
	requireList(t, Or(locale.MustParse("es"), Wide), "A u Oscar", []string{"A", "Oscar"})
	requireList(t, Or(locale.MustParse("ca"), Wide), "A o Oscar", []string{"A", "Oscar"})
}

// TestAllocs ensures that [Format.Append] and the formats don't allocate,
// and that [Format.Format] allocates once.
func TestAllocs(t *testing.T) {
	tags := []locale.Tag{
		locale.MustParse("en"), locale.MustParse("es-MX"),
		locale.MustParse("he-u-nu-latn"), locale.MustParse("xyz"),
	}
	items := []string{"Anna", "Ben", "Inés"}
	buf := make([]byte, 0, 64)
	allocs := testing.AllocsPerRun(100, func() {
		for _, tag := range tags {
			buf = And(tag, Wide).Append(buf[:0], items...)
			buf = Unit(tag, Narrow).Append(buf[:0], items...)
		}
	})
	test.RequireEqual(t, 0.0, allocs)
	f := And(locale.MustParse("es"), Wide)
	allocs = testing.AllocsPerRun(100, func() { _ = f.Format(items...) })
	test.RequireEqual(t, 1.0, allocs)
	allocs = testing.AllocsPerRun(100, func() { _ = f.Format(items[0]) })
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkAnd measures [And] of en, of es-MX, which has contextual rules,
// and of de-CH-1996, which takes the lists of its parent de-CH.
func BenchmarkAnd(b *testing.B) {
	for _, tag := range [...]string{"en", "es-MX", "de-CH-1996"} {
		b.Run(tag, func(b *testing.B) {
			l := locale.MustParse(tag)
			for b.Loop() {
				_ = And(l, Wide)
			}
		})
	}
}

// BenchmarkFormat measures [Format.Format] and [Format.Append] of lists of 2 and 5
// items in es.
func BenchmarkFormat(b *testing.B) {
	f := And(locale.MustParse("es"), Wide)
	for _, items := range [][]string{
		{"Pedro", "Inés"},
		{"Ana", "Pedro", "Juan", "Lucía", "Inés"},
	} {
		b.Run(strconv.Itoa(len(items)), func(b *testing.B) {
			b.Run("Format", func(b *testing.B) {
				for b.Loop() {
					_ = f.Format(items...)
				}
			})
			b.Run("Append", func(b *testing.B) {
				buf := make([]byte, 0, 64)
				for b.Loop() {
					buf = f.Append(buf[:0], items...)
				}
			})
		})
	}
}
