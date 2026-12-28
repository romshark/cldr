package display

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestNames ensures that each locale that ICU has names tags, regions and scripts
// as in testdata/names.txt.
func TestNames(t *testing.T) {
	file, err := os.Open("testdata/names.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	count := 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// The locale, then pairs of a tag, region or script and its name.
		fields := strings.Split(line, "\t")
		if len(fields)%2 != 1 {
			t.Fatalf("line %q", line)
		}
		n := In(locale.MustParse(fields[0]))
		for i := 1; i < len(fields); i += 2 {
			var actual string
			switch code := fields[i]; {
			case code[0] >= 'a' && code[0] <= 'z': // A tag starts with its language.
				actual = n.Name(locale.MustParse(code))
			case len(code) == 4:
				actual = n.Script(code)
			default:
				actual = n.Region(code)
			}
			test.RequireEqual(t, fields[i+1], actual, "%s in %s", fields[i], fields[0])
			count++
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 10000 {
		t.Fatalf("only %d names", count)
	}
}

// contexts holds the contexts in the order of the names of testdata/casing.txt.
var contexts = [...]casing.Context{
	casing.MidSentence, casing.Menu, casing.StandAlone, casing.SentenceStart,
}

// TestCasing ensures that each locale that ICU has capitalizes names by context
// as in testdata/casing.txt.
func TestCasing(t *testing.T) {
	file, err := os.Open("testdata/casing.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var codes []string
	count := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if fields[0] == "codes" {
			codes = fields[1:]
			continue
		}
		// The locale, then each code whose names differ by context and its names.
		if len(fields)%(1+len(contexts)) != 1 {
			t.Fatalf("line %q", line)
		}
		tag := locale.MustParse(fields[0])
		n := In(tag)
		expect := make(map[string][]string)
		for i := 1; i < len(fields); i += 1 + len(contexts) {
			expect[fields[i]] = fields[i+1 : i+1+len(contexts)]
		}
		for _, code := range codes {
			names := expect[code]
			for i, c := range contexts {
				actual := name(n.For(c), tag, code)
				if names == nil {
					names = []string{actual, actual, actual, actual}
				}
				test.RequireEqual(t, names[i], actual, "%s in %s for %d", code, tag, c)
				count++
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if count < 20000 {
		t.Fatalf("only %d names", count)
	}
}

// name returns the name of code in n, where self is tag.
func name(n Namer, tag locale.Tag, code string) string {
	switch {
	case code == "self":
		return n.Name(tag)
	case code[0] >= 'a' && code[0] <= 'z':
		return n.Name(locale.MustParse(code))
	case len(code) == 4:
		return n.Script(code)
	}
	return n.Region(code)
}

// TestFor ensures that [Namer.For] capitalizes names by the context transforms
// of their kind, ORs those of a locale with those of its parents as ICU does,
// and leaves names without a lowercase first letter.
func TestFor(t *testing.T) {
	f := func(t *testing.T, in string, c casing.Context, tag, expect string) {
		t.Helper()
		actual := In(locale.MustParse(in)).For(c).Name(locale.MustParse(tag))
		test.RequireEqual(t, expect, actual, "%s in %s for %d", tag, in, c)
	}

	f(t, "fr", casing.MidSentence, "fr", "français")
	f(t, "fr", casing.Menu, "fr", "Français")
	f(t, "fr", casing.StandAlone, "fr", "français")
	f(t, "fr", casing.SentenceStart, "fr", "Français")
	f(t, "fr", casing.Menu, "fr-BE", "Français (Belgique)")
	f(t, "fr", casing.Context(9), "fr", "français")
	f(t, "pl", casing.Menu, "pl", "polski")
	f(t, "pl", casing.SentenceStart, "pl", "Polski")
	// pt-PT turns off what pt capitalizes in menus, which ICU ignores.
	f(t, "pt-PT", casing.Menu, "de", "Alemão")
	f(t, "tr", casing.SentenceStart, "nl", "Felemenkçe")
	f(t, "und", casing.SentenceStart, "de", "")
	de := locale.MustParse("de")
	test.RequireEqual(t, "", Namer{}.For(casing.SentenceStart).Name(de))
	ru := In(locale.MustParse("ru"))
	test.RequireEqual(t, "Кириллица", ru.For(casing.Menu).Script("Cyrl"))
	test.RequireEqual(t, "кириллица", ru.Script("Cyrl"))
	fr := In(locale.MustParse("fr"))
	test.RequireEqual(t, "cyrillique", fr.For(casing.Menu).Script("Cyrl"))
	test.RequireEqual(t, "Cyrillique", fr.For(casing.SentenceStart).Script("Cyrl"))
	test.RequireEqual(t, "Allemagne", fr.For(casing.Menu).Region("DE"))
}

// TestName ensures that [Namer.Name] prefers names such as Swiss High German
// for de-CH, and joins the names of subtags with the patterns of the locale.
func TestName(t *testing.T) {
	f := func(t *testing.T, in, tag, expect string) {
		t.Helper()
		actual := In(locale.MustParse(in)).Name(locale.MustParse(tag))
		test.RequireEqual(t, expect, actual, "%s in %s", tag, in)
	}

	f(t, "en", "de", "German")
	f(t, "en", "de-CH", "Swiss High German")
	f(t, "en", "de-AT-1996", "Austrian German (German orthography of 1996)")
	f(t, "en", "fr-BE", "French (Belgium)")
	f(t, "en", "sr-Latn-RS", "Serbian (Latin, Serbia)")
	f(t, "en", "ca-ES-valencia", "Catalan (Spain, Valencian)")
	// ICU4C writes Chinese (Traditional, Taiwan) and German (Latin, Switzerland).
	f(t, "en", "zh-Hant-TW", "Traditional Chinese (Taiwan)")
	f(t, "en", "de-Latn-CH", "Swiss High German (Latin)")
	// ICU looks up two variants as one, writing Slovenian (BISKE_ROZAJ).
	f(t, "en", "sl-rozaj-biske", "Slovenian (San Giorgio/Bila dialect, Resian)")
	// Parentheses in names become brackets, fullwidth with fullwidth patterns.
	f(t, "en", "en-MM", "English (Myanmar [Burma])")
	f(t, "zh", "en-MM", "英语（缅甸）")
	f(t, "zh", "en-CC", "英语（科科斯［基林］群岛）")
	// Locales have patterns and separators of their own.
	f(t, "ar", "sr-Latn-RS", "الصربية (اللاتينية، صربيا)")
	f(t, "dz", "dz-BT", "རྫོང་ཁ། (འབྲུག།)")
	// The root locale has no names, and parents fill in missing ones.
	f(t, "und", "en", "")
	f(t, "en-AU", "de", "German")
	f(t, "en-IN", "en-US", "American English")
	// The parent of pa-Arab is und, so it lacks the name of de that pa has.
	f(t, "pa-Arab", "pa", "پنجابی")
	f(t, "pa-Arab", "de", "")
	// ICU names und root.
	f(t, "en", "und", "Unknown language")
	f(t, "en", "und-Latn", "Unknown language (Latin)")
	// Unknown subtags have no names.
	f(t, "en", "xyz", "")
	f(t, "en", "de-XY", "")
	f(t, "en", "de-Qaaa", "")
	f(t, "en", "de-1234x", "")
	// Extensions and private use subtags are ignored.
	f(t, "en", "de-u-co-phonebk", "German")
	f(t, "en", "de-CH-x-foo", "Swiss High German")
}

// TestRegion ensures that [Namer.Region] names regions in any case, replaces
// deprecated codes and rejects other subtags.
func TestRegion(t *testing.T) {
	f := func(t *testing.T, in, code, expect string) {
		t.Helper()
		actual := In(locale.MustParse(in)).Region(code)
		test.RequireEqual(t, expect, actual, "%s in %s", code, in)
	}

	f(t, "en", "CH", "Switzerland")
	f(t, "en", "419", "Latin America")
	f(t, "de", "CH", "Schweiz")
	// Parentheses stay, where Name has brackets.
	f(t, "en", "MM", "Myanmar (Burma)")
	f(t, "zh", "CC", "科科斯（基林）群岛")
	// Lowercase ch is also the language Chamorro.
	f(t, "en", "ch", "Switzerland")
	f(t, "en", "Ch", "Switzerland")
	// locale.Parse replaces BU with MM, and SU with RU for und.
	f(t, "en", "BU", "Myanmar (Burma)")
	f(t, "en", "bu", "Myanmar (Burma)")
	f(t, "en", "UK", "United Kingdom")
	f(t, "en", "SU", "Russia")
	f(t, "en", "ZZ", "Unknown Region")
	f(t, "en", "XY", "")
	f(t, "und", "CH", "")
	// Not regions.
	f(t, "en", "", "")
	f(t, "en", "C", "")
	f(t, "en", "CHE", "")
	f(t, "en", "41", "")
	f(t, "en", "4l9", "")
	f(t, "en", "Latn", "")
	f(t, "en", "C\xc3", "")
}

// TestScript ensures that [Namer.Script] prefers the names of scripts on their own,
// names scripts in any case, replaces deprecated codes and rejects other subtags.
func TestScript(t *testing.T) {
	f := func(t *testing.T, in, code, expect string) {
		t.Helper()
		actual := In(locale.MustParse(in)).Script(code)
		test.RequireEqual(t, expect, actual, "%s in %s", code, in)
	}

	f(t, "en", "Latn", "Latin")
	f(t, "en", "Cyrl", "Cyrillic")
	f(t, "en", "Hans", "Simplified Han")
	f(t, "en", "Hant", "Traditional Han")
	f(t, "en", "Rohg", "Hanifi Rohingya")
	f(t, "de", "Hans", "Vereinfachtes Chinesisch")
	f(t, "ja", "Hans", "漢字(簡体字)")
	f(t, "en-GB", "Hans", "Simplified Han")
	// fr lacks a name of Rohg on its own.
	f(t, "fr", "Rohg", "hanifi")
	f(t, "en", "latn", "Latin")
	f(t, "en", "LATN", "Latin")
	f(t, "en", "hans", "Simplified Han")
	// locale.Parse replaces Qaai with Zinh.
	f(t, "en", "Qaai", "Inherited")
	f(t, "en", "Zzzz", "Unknown Script")
	f(t, "en", "Xyzw", "")
	f(t, "und", "Latn", "")
	// Not scripts.
	f(t, "en", "", "")
	f(t, "en", "Lat", "")
	f(t, "en", "Latin", "")
	f(t, "en", "L4tn", "")
	f(t, "en", "CH", "")
	f(t, "en", "Hans-stand-alone", "")
}

// TestIn ensures that [In] finds the names of the locale of a tag or its nearest
// parent, and that the zero [Namer] is that of the root locale.
func TestIn(t *testing.T) {
	de := locale.MustParse("de")
	test.RequireEqual(t, "Deutsch", In(locale.MustParse("de")).Name(de))
	test.RequireEqual(t, "Deutsch", In(locale.MustParse("de-DE")).Name(de))
	test.RequireEqual(t, "Deutsch", In(locale.MustParse("de-XY-u-co-phonebk")).Name(de))
	test.RequireEqual(t, "German", In(locale.MustParse("en-US")).Name(de))
	test.RequireEqual(t, "German", In(locale.MustParse("en-150")).Name(de))
	test.RequireEqual(t, "nemački", In(locale.MustParse("sr-ME")).Name(de))
	test.RequireEqual(t, "немачки", In(locale.MustParse("sr-RS")).Name(de))
	test.RequireEqual(t, "德文", In(locale.MustParse("zh-TW")).Name(de))
	test.RequireEqual(t, In(locale.Root), Namer{})
	test.RequireEqual(t, "", Namer{}.Name(de))
	test.RequireEqual(t, In(locale.Root), In(locale.MustParse("xyz")))
}

// TestSelf ensures that [Self] names locales in their own languages.
func TestSelf(t *testing.T) {
	for tag, expect := range map[string]string{
		"de":      "Deutsch",
		"de-CH":   "Schweizer Hochdeutsch",
		"en-GB":   "British English",
		"fr-CA":   "français canadien",
		"ja":      "日本語",
		"zh-Hant": "繁體中文",
		"sr-Latn": "srpski (latinica)",
		"pa-Arab": "پنجابی (عربی)",
		"und":     "",
		"xyz":     "",
	} {
		test.RequireEqual(t, expect, Self(locale.MustParse(tag)), tag)
	}
}

// TestAllocs ensures that [In] and [Namer.Name] allocate only the names
// they compose or capitalize, and [Namer.Region] and [Namer.Script] only
// for codes without names.
func TestAllocs(t *testing.T) {
	en := locale.MustParse("en")
	for tag, allocs := range map[string]float64{
		"de":         0,
		"de-CH":      0,
		"zh-Hant-TW": 1,
		"fr-BE":      1,
		"xyz":        0,
	} {
		tag := locale.MustParse(tag)
		test.RequireEqual(t,
			allocs,
			testing.AllocsPerRun(100, func() { _ = In(en).Name(tag) }),
			"%s", tag)
	}
	// Codes without names, such as the deprecated BU and Qaai, go through
	// locale.ParseTag, which keeps its input.
	// Capitalizing allocates a name, once for composed ones.
	for in, allocs := range map[string]float64{
		"fr":    1,
		"fr-BE": 1,
		"de":    0,
	} {
		n := In(locale.MustParse(in)).For(casing.Menu)
		de := locale.MustParse("de")
		test.RequireEqual(t,
			allocs,
			testing.AllocsPerRun(100, func() { _ = n.Name(de) }),
			"%s", in)
	}
	fr := In(locale.MustParse("fr")).For(casing.Menu)
	frBE := locale.MustParse("fr-BE")
	test.RequireEqual(t, 1.0, testing.AllocsPerRun(100, func() { _ = fr.Name(frBE) }))
	for code, allocs := range map[string]float64{
		"CH": 0,
		"ch": 0,
		"BU": 1,
		"XY": 1,
	} {
		test.RequireEqual(t,
			allocs,
			testing.AllocsPerRun(100, func() { _ = In(en).Region(code) }),
			"%s", code)
	}
	for code, allocs := range map[string]float64{
		"Hans": 0,
		"hans": 0,
		"Qaai": 1,
	} {
		test.RequireEqual(t,
			allocs,
			testing.AllocsPerRun(100, func() { _ = In(en).Script(code) }),
			"%s", code)
	}
}

// BenchmarkName measures [Namer.Name] for de, de-CH, which has a name of its own,
// and fr-BE, whose name it composes.
func BenchmarkName(b *testing.B) {
	en := In(locale.MustParse("en"))
	for _, s := range [...]string{"de", "de-CH", "fr-BE"} {
		tag := locale.MustParse(s)
		b.Run("tag="+s, func(b *testing.B) {
			for b.Loop() {
				_ = en.Name(tag)
			}
		})
	}
}

// BenchmarkRegion measures [Namer.Region] for CH and the deprecated BU.
func BenchmarkRegion(b *testing.B) {
	en := In(locale.MustParse("en"))
	for _, code := range [...]string{"CH", "BU"} {
		b.Run("code="+code, func(b *testing.B) {
			for b.Loop() {
				_ = en.Region(code)
			}
		})
	}
}

// BenchmarkScript measures [Namer.Script] for Latn and Hans, which has a name
// on its own.
func BenchmarkScript(b *testing.B) {
	en := In(locale.MustParse("en"))
	for _, code := range [...]string{"Latn", "Hans"} {
		b.Run("code="+code, func(b *testing.B) {
			for b.Loop() {
				_ = en.Script(code)
			}
		})
	}
}
