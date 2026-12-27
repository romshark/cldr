package spellout

import (
	"bufio"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// icuNumbers holds the numbers of testdata/spellout.txt.
type icuNumbers struct {
	integers, largeIntegers, seconds         []int64
	doubles, largeDoubles, fractionalSeconds []float64
}

// icuLocale holds the results of a locale in testdata/spellout.txt.
type icuLocale struct {
	sets, durations  map[string][]string // By rule set, without the %.
	def, durationDef string
	large            []string
}

// readICU reads testdata/spellout.txt, with the locales in order.
func readICU(t *testing.T) (icuNumbers, map[string]*icuLocale, []string) {
	t.Helper()
	file, err := os.Open("testdata/spellout.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var n icuNumbers
	ints := map[string]*[]int64{
		"integers":       &n.integers,
		"large-integers": &n.largeIntegers,
		"seconds":        &n.seconds,
	}
	floats := map[string]*[]float64{
		"doubles":            &n.doubles,
		"large-doubles":      &n.largeDoubles,
		"fractional-seconds": &n.fractionalSeconds,
	}
	locales := map[string]*icuLocale{}
	var tags []string
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			t.Fatalf("line %q", line)
		}
		if p := ints[fields[0]]; p != nil {
			for _, f := range fields[1:] {
				x, err := strconv.ParseInt(f, 10, 64)
				test.RequireNoErr(t, err)
				*p = append(*p, x)
			}
			continue
		}
		if p := floats[fields[0]]; p != nil {
			for _, f := range fields[1:] {
				x, err := strconv.ParseFloat(f, 64)
				test.RequireNoErr(t, err)
				*p = append(*p, x)
			}
			continue
		}
		tag, kind := fields[0], fields[1]
		if kind == "=" {
			locales[tag] = locales[fields[2]]
			tags = append(tags, tag)
			continue
		}
		l := locales[tag]
		if l == nil {
			l = &icuLocale{sets: map[string][]string{}, durations: map[string][]string{}}
			locales[tag] = l
			tags = append(tags, tag)
		}
		switch kind {
		case "large":
			l.large = fields[2:]
		case "duration":
			name, def := strings.CutSuffix(strings.TrimPrefix(fields[2], "%"), "*")
			if def {
				l.durationDef = name
			}
			l.durations[name] = fields[3:]
		default:
			name, def := strings.CutSuffix(strings.TrimPrefix(kind, "%"), "*")
			if def {
				l.def = name
			}
			results := fields[2:]
			if results[0] == "=" {
				results = locales[results[1]].sets[strings.TrimPrefix(results[2], "%")]
			}
			l.sets[name] = results
		}
	}
	test.RequireNoErr(t, s.Err())
	return n, locales, tags
}

// TestICU ensures that formats and rule set names match ICU on testdata/spellout.txt.
func TestICU(t *testing.T) {
	n, locales, tags := readICU(t)
	count := 0
	check := func(expect string, f Format, x any, tag, name string) {
		t.Helper()
		var actual string
		switch x := x.(type) {
		case int64:
			actual = f.FormatInt(x)
		case float64:
			actual = f.FormatFloat(x)
		}
		test.RequireEqual(t, expect, actual, "%s %s %v", tag, name, x)
		count++
	}
	checkNames := func(def string, sets map[string][]string, names []string, tag string) {
		t.Helper()
		test.RequireEqual(t, def, names[0], "%s", tag)
		test.RequireEqual(t,
			strings.Join(slices.Sorted(maps.Keys(sets)), " "),
			strings.Join(slices.Sorted(slices.Values(names)), " "),
			"%s", tag)
	}
	for _, tag := range tags {
		// cldr-json lacks the symbols of en-US-u-va-posix, which has the rules of en.
		if tag == "en-US-u-va-posix" {
			continue
		}
		l := locales[tag]
		lt := locale.MustParse(tag)
		checkNames(l.def, l.sets, RuleSets(lt), tag)
		checkNames(l.durationDef, l.durations, DurationRuleSets(lt), tag)
		for name, results := range l.sets {
			f, err := WithRuleSet(lt, name)
			test.RequireNoErr(t, err, "%s", tag)
			test.RequireTrue(t, HasRuleSet(lt, name), "%s %s", tag, name)
			if len(results) != len(n.integers)+len(n.doubles) {
				t.Fatalf("%s %s: %d results", tag, name, len(results))
			}
			for i, x := range n.integers {
				check(results[i], f, x, tag, name)
			}
			for i, x := range n.doubles {
				check(results[len(n.integers)+i], f, x, tag, name)
			}
		}
		for i, x := range n.largeIntegers {
			check(l.large[i], New(lt), x, tag, "large")
		}
		for i, x := range n.largeDoubles {
			check(l.large[len(n.largeIntegers)+i], New(lt), x, tag, "large")
		}
		for name, results := range l.durations {
			f, err := DurationWithRuleSet(lt, name)
			test.RequireNoErr(t, err, "%s", tag)
			test.RequireTrue(t, HasDurationRuleSet(lt, name), "%s %s", tag, name)
			if name == l.durationDef {
				test.RequireEqual(t, Duration(lt).set, f.set)
			}
			for i, x := range n.seconds {
				check(results[i], f, x, tag, name)
			}
			for i, x := range n.fractionalSeconds {
				check(results[len(n.seconds)+i], f, x, tag, name)
			}
		}
	}
	if count < 500_000 {
		t.Fatalf("only %d results", count)
	}
}

// TestNew ensures that [New] finds the rules of tag as ICU does,
// but keeps the digits and plurals of tag.
func TestNew(t *testing.T) {
	f := func(t *testing.T, tag, name string, x float64, expect string) {
		t.Helper()
		f := New(locale.MustParse(tag))
		if name != "" {
			var err error
			f, err = WithRuleSet(locale.MustParse(tag), name)
			test.RequireNoErr(t, err, "%s %s", tag, name)
		}
		test.RequireEqual(t, expect, f.FormatFloat(x), "%s %s %v", tag, name, x)
	}
	f(t, "en-x-private", "", 21, "twenty-one")
	// ICU's aliases: zh-HK is zh-Hant-HK, which is yue, but zh-TW is zh-Hant.
	f(t, "zh-HK", "spellout-cardinal-financial", 3, "\u53c1")
	f(t, "zh-Hant-HK-u-nu-hanidec", "spellout-cardinal-financial", 3, "\u53c1")
	f(t, "zh-TW", "spellout-cardinal-financial", 3, "\u53c3")
	// ICU writes Cyrillic, though the likely script of sr-ME is Latn.
	f(t, "sr-ME", "", 21, "dvadeset jedan")
	f(t, "de-CH-1996", "", 1234,
		"ein\u00adtausend\u00adzwei\u00adhundert\u00advier\u00adund\u00addreissig")
	f(t, "es-MX", "", 1.5, "uno punto cinco")
	f(t, "fr-CA", "", 1.5, "un virgule cinq")
	f(t, "en-IN", "", 123456, "one lakh twenty-three thousand four hundred fifty-six")
	f(t, "en-u-nu-arab", "", 1.5e18,
		"\u0661\u066c\u0665\u0660\u0660\u066c\u0660\u0660\u0660\u066c\u0660\u0660\u0660"+
			"\u066c\u0660\u0660\u0660\u066c\u0660\u0660\u0660\u066c\u0660\u0660\u0660")
}

// TestRange ensures that formats take the extremes of integers and floats as ICU does.
func TestRange(t *testing.T) {
	en := New(locale.MustParse("en"))
	test.RequireEqual(t, "-9,223,372,036,854,775,808", en.FormatInt(math.MinInt64))
	test.RequireEqual(t, "9,223,372,036,854,775,807", en.FormatInt(math.MaxInt64))
	test.RequireEqual(t, "18,446,744,073,709,551,615", en.FormatUint(math.MaxUint64))
	// Doubles past int64 saturate, as in ICU.
	test.RequireEqual(t, "9,223,372,036,854,775,807", en.FormatFloat(1e300))
	test.RequireEqual(t, "zero", en.FormatFloat(math.Copysign(0, -1)))
	test.RequireEqual(t, "minus zero point five", en.FormatFloat(-0.5))
	test.RequireEqual(t, "one quadrillion point five", en.FormatFloat(1e15+0.5))
	test.RequireEqual(t,
		"zero point"+strings.Repeat(" three", 16),
		en.FormatFloat(1.0/3))
	test.RequireEqual(t,
		"zero point"+strings.Repeat(" zero", 323)+" four nine",
		en.FormatFloat(5e-324))
}

// TestFallback ensures that numbers ICU throws on format in digits.
func TestFallback(t *testing.T) {
	// 59.5 rounds to 60, whose rule formats 59.5 modulo 60 with itself again.
	d := Duration(locale.MustParse("en"))
	test.RequireEqual(t, "59.5", d.FormatFloat(59.5))
	test.RequireEqual(t, "x59.5", string(d.AppendFloat([]byte("x"), 59.5)))
}

// TestWithRuleSet ensures that [WithRuleSet] and [HasRuleSet] inherit public
// rule sets and reject others.
func TestWithRuleSet(t *testing.T) {
	frCA, enGB := locale.MustParse("fr-CA"), locale.MustParse("en-GB")
	f, err := WithRuleSet(frCA, "spellout-cardinal-feminine")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "vingt-et-une", f.Format(21))
	test.RequireTrue(t, HasRuleSet(frCA, "spellout-cardinal-feminine"))
	f, err = WithRuleSet(locale.MustParse("ru"), "spellout-cardinal-feminine")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "\u0434\u0432\u0435", f.Format(2))
	// %%and is private, and names don't start with %.
	names := []string{"spellout-cardinal-feminine", "%spellout-ordinal", "and", ""}
	for _, name := range names {
		test.RequireFalse(t, HasRuleSet(enGB, name), "%q", name)
		_, err = WithRuleSet(enGB, name)
		test.RequireErrIs(t, errNoRuleSet, err)
		test.RequireEqual(t,
			"spellout: en-GB has no rule set "+strconv.Quote(name),
			err.Error())
	}
}

// TestDurationWithRuleSet ensures that [DurationWithRuleSet] and
// [HasDurationRuleSet] inherit public duration rule sets and reject others.
func TestDurationWithRuleSet(t *testing.T) {
	en, de := locale.MustParse("en"), locale.MustParse("de")
	enGB := locale.MustParse("en-GB")
	f, err := DurationWithRuleSet(enGB, "with-words")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "1 hour, 1 minute, 1 second", f.Format(3661))
	test.RequireTrue(t, HasDurationRuleSet(enGB, "with-words"))
	test.RequireDeepEqual(t, []string{"duration"}, DurationRuleSets(de))
	test.RequireFalse(t, HasDurationRuleSet(de, "with-words"))
	// %%min is private, and spellout rule sets aren't duration rule sets.
	for _, name := range []string{"min", "spellout-numbering", "%duration"} {
		test.RequireFalse(t, HasDurationRuleSet(en, name), "%q", name)
		_, err = DurationWithRuleSet(en, name)
		test.RequireErrIs(t, errNoDurationRuleSet, err)
		test.RequireEqual(t,
			"spellout: en has no duration rule set "+strconv.Quote(name),
			err.Error())
	}
	test.RequireFalse(t, HasRuleSet(en, "with-words"))
	_, err = WithRuleSet(en, "with-words")
	test.RequireErrIs(t, errNoRuleSet, err)
}

// TestZero ensures that the zero [Format] formats as [New] of [locale.Root].
func TestZero(t *testing.T) {
	root := New(locale.Root)
	for _, x := range []float64{0, 1, 2.5, -1234, math.Inf(1), math.NaN(), 1e20} {
		test.RequireEqual(t, root.FormatFloat(x), Format{}.FormatFloat(x))
	}
	test.RequireEqual(t, root.FormatInt(math.MinInt64), Format{}.FormatInt(math.MinInt64))
}

// TestAppend ensures that the Format and Append methods agree on all number types.
func TestAppend(t *testing.T) {
	type myInt int
	f := New(locale.MustParse("en"))
	test.RequireEqual(t, "x minus five", string(f.Append([]byte("x "), int8(-5))))
	test.RequireEqual(t, "minus five", f.Format(int8(-5)))
	test.RequireEqual(t, "two hundred fifty-five", f.Format(uint8(math.MaxUint8)))
	test.RequireEqual(t, "twenty-one", f.Format(myInt(21)))
	test.RequireEqual(t, "one thousand two", f.Format(uintptr(1002)))
	test.RequireEqual(t, "two point five", f.Format(2.5))
	// A float32 formats as its shortest decimal.
	test.RequireEqual(t, "zero point one", f.Format(float32(0.1)))
	test.RequireEqual(t, "18,446,744,073,709,551,615", f.Format(uint64(math.MaxUint64)))
	test.RequireEqual(t, "x forty-two", string(f.AppendInt([]byte("x "), 42)))
	test.RequireEqual(t, "x forty-three", string(f.AppendUint([]byte("x "), 43)))
	test.RequireEqual(t, "x one point five", string(f.AppendFloat([]byte("x "), 1.5)))
}

// TestAllocs ensures that formats, appending,
// [HasRuleSet] and [HasDurationRuleSet] don't allocate.
func TestAllocs(t *testing.T) {
	tag, en := locale.MustParse("fr-CA"), locale.MustParse("en")
	var buf [256]byte
	allocs := testing.AllocsPerRun(100, func() {
		f, _ := WithRuleSet(tag, "spellout-ordinal-feminine")
		_ = f.AppendInt(buf[:0], -1234567)
		_ = New(tag).AppendFloat(buf[:0], 21.75)
		_ = Duration(tag).AppendInt(buf[:0], 3661)
		f, _ = DurationWithRuleSet(en, "with-words")
		_ = f.AppendFloat(buf[:0], 3661.5)
		_ = HasRuleSet(tag, "spellout-ordinal-feminine")
		_ = HasRuleSet(tag, "spellout-ordinal-neuter")
		_ = HasDurationRuleSet(en, "with-words")
		_ = HasDurationRuleSet(en, "with-letters")
	})
	test.RequireEqual(t, 0.0, allocs)
	// The string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() { s = New(tag).Format(21) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "vingt-et-un", s)
}

// BenchmarkHasRuleSet measures [HasRuleSet] for a rule set and a missing one.
func BenchmarkHasRuleSet(b *testing.B) {
	tag := locale.MustParse("fr-CA")
	for _, name := range [...]string{
		"spellout-ordinal-feminine",
		"spellout-ordinal-neuter",
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				_ = HasRuleSet(tag, name)
			}
		})
	}
}
