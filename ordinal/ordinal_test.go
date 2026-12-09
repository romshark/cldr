package ordinal

import (
	"bufio"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestICU ensures that formats and rule set names match ICU on testdata/ordinals.txt.
func TestICU(t *testing.T) {
	file, err := os.Open("testdata/ordinals.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	sets := map[string][]string{}
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		// A locale and a rule set, then pairs of a number and its ordinal.
		fields := strings.Split(line, "\t")
		if len(fields)%2 != 0 {
			t.Fatalf("line %q", line)
		}
		sets[fields[0]] = append(sets[fields[0]], fields[1])
		tag := locale.MustParse(fields[0])
		f, err := NewRuleSet(tag, fields[1])
		test.RequireNoErr(t, err, "%s", fields[0])
		test.RequireTrue(t, HasRuleSet(tag, fields[1]), "%s %s", fields[0], fields[1])
		if fields[1] == "%digits-ordinal" {
			test.RequireEqual(t, New(tag).set, f.set, "%s", fields[0])
		}
		for i := 2; i < len(fields); i += 2 {
			x, err := strconv.ParseInt(fields[i], 10, 64)
			test.RequireNoErr(t, err)
			test.RequireEqual(t,
				fields[i+1],
				f.FormatInt(x),
				"%s %s %d", fields[0], fields[1], x)
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 30000 {
		t.Fatalf("only %d ordinals", count)
	}
	for tag, names := range sets {
		l := locales[lookup(locale.MustParse(tag))]
		var actual []string
		for _, s := range setNames[l.first : l.first+l.n] {
			actual = append(actual, s.name)
		}
		slices.Sort(actual)
		test.RequireEqual(t,
			strings.Join(names, " "),
			strings.Join(actual, " "),
			"%s", tag)
	}
}

// TestNew ensures that [New] inherits rules, but keeps the digits and plurals of tag.
func TestNew(t *testing.T) {
	f := func(t *testing.T, tag string, x int64, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, New(locale.MustParse(tag)).FormatInt(x), "%s", tag)
	}
	f(t, "en-x-private", 1, "1st")
	f(t, "zh-TW", 1234567, "第1,234,567")
	f(t, "yue-CN", 1, "第1")
	f(t, "sr-Latn", 1234567, "1.234.567.")
	f(t, "es-US", 1, "1º.")
	f(t, "hi-Latn", -22, "\u221222th") // The rules of its parent, en-IN.
	f(t, "ca-ES-valencia", 1, "1r")
	f(t, "de-AT-1996", 1234567, "1\u00a0234\u00a0567.")
	f(t, "fr-CA", -22, "\u221222e")
}

// TestRange ensures that formats take the extremes of int64 and uint64.
func TestRange(t *testing.T) {
	en := New(locale.MustParse("en"))
	test.RequireEqual(t, "\u22129,223,372,036,854,775,808th", en.FormatInt(math.MinInt64))
	test.RequireEqual(t, "18,446,744,073,709,551,615th", en.FormatUint(math.MaxUint64))
	// ICU writes ste, as it picks the plural category of the nearest double.
	test.RequireEqual(t,
		"9\u00a0223\u00a0372\u00a0036\u00a0854\u00a0775\u00a0807de",
		New(locale.MustParse("af")).FormatInt(math.MaxInt64))
}

// TestNewRuleSet ensures that [NewRuleSet] and [HasRuleSet] inherit rule sets
// and reject others.
func TestNewRuleSet(t *testing.T) {
	frCA, enGB := locale.MustParse("fr-CA"), locale.MustParse("en-GB")
	f, err := NewRuleSet(frCA, "%digits-ordinal-feminine")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "1re", f.Format(1))
	test.RequireTrue(t, HasRuleSet(frCA, "%digits-ordinal-feminine"))
	for _, name := range []string{"%digits-ordinal-masculine", "%spellout-ordinal", ""} {
		test.RequireFalse(t, HasRuleSet(enGB, name), "%q", name)
		_, err = NewRuleSet(enGB, name)
		test.RequireErrIs(t, errUnknown, err)
		test.RequireEqual(t,
			"ordinal: unknown rule set "+strconv.Quote(name)+" in en-GB",
			err.Error())
	}
}

// TestZero ensures that the zero [Format] formats as [New] of [locale.Root].
func TestZero(t *testing.T) {
	root := New(locale.Root)
	for _, x := range []int64{0, 1, 2, -1234, math.MaxInt64} {
		test.RequireEqual(t, root.FormatInt(x), Format{}.FormatInt(x))
	}
}

// TestAppend ensures that the Format and Append methods agree on all integer types.
func TestAppend(t *testing.T) {
	type myInt int
	f := New(locale.MustParse("en"))
	test.RequireEqual(t, "x\u22125th", string(f.Append([]byte("x"), int8(-5))))
	test.RequireEqual(t, "\u22125th", f.Format(int8(-5)))
	test.RequireEqual(t, "\u2212128th", f.Format(int8(math.MinInt8)))
	test.RequireEqual(t, "255th", f.Format(uint8(math.MaxUint8)))
	test.RequireEqual(t, "21st", f.Format(myInt(21)))
	test.RequireEqual(t, "1,002nd", f.Format(uintptr(1002)))
	test.RequireEqual(t,
		"18,446,744,073,709,551,615th",
		f.Format(uint64(math.MaxUint64)))
	test.RequireEqual(t, "x\u221222nd", string(f.AppendInt([]byte("x"), -22)))
	test.RequireEqual(t, "x23rd", string(f.AppendUint([]byte("x"), 23)))
}

// TestAllocs ensures that formats, appending and [HasRuleSet] don't allocate.
func TestAllocs(t *testing.T) {
	tag := locale.MustParse("es-MX")
	var buf [64]byte
	allocs := testing.AllocsPerRun(100, func() {
		f, _ := NewRuleSet(tag, "%digits-ordinal-feminine")
		_ = f.AppendInt(buf[:0], -1234567)
		_ = New(tag).AppendUint(buf[:0], 21)
		_ = HasRuleSet(tag, "%digits-ordinal-feminine")
		_ = HasRuleSet(tag, "%digits-ordinal-neuter")
	})
	test.RequireEqual(t, 0.0, allocs)
	// The string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() { s = New(tag).Format(21) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "21º.", s)
}

// BenchmarkNew measures [New].
func BenchmarkNew(b *testing.B) {
	for _, s := range [...]string{"en", "es-MX", "zh-TW"} {
		tag := locale.MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = New(tag)
			}
		})
	}
}

// BenchmarkHasRuleSet measures [HasRuleSet] for a rule set and a missing one.
func BenchmarkHasRuleSet(b *testing.B) {
	tag := locale.MustParse("fr-CA")
	for _, name := range [...]string{
		"%digits-ordinal-feminine",
		"%digits-ordinal-neuter",
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				_ = HasRuleSet(tag, name)
			}
		})
	}
}

// BenchmarkAppend measures [Format.Append] with plural texts, groups and negative rules.
func BenchmarkAppend(b *testing.B) {
	for _, c := range [...]struct {
		tag string
		x   int
	}{{"en", 22}, {"fr", 1234567}, {"ms", -1}} {
		f := New(locale.MustParse(c.tag))
		var buf [64]byte
		b.Run(c.tag, func(b *testing.B) {
			for b.Loop() {
				_ = f.Append(buf[:0], c.x)
			}
		})
	}
}
