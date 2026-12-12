package locale

import (
	"bufio"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestMatch ensures that Match finds the best supported locale for desired locales.
func TestMatch(t *testing.T) {
	// f checks that the desired locales, separated by commas, match expect
	// among the supported ones, by the desired locale at expectMatched
	// and with expectConf.
	f := func(
		t *testing.T,
		desired, expect string,
		expectMatched int,
		expectConf Confidence,
		supported ...string,
	) {
		t.Helper()
		tags := make([]Tag, len(supported))
		for i, s := range supported {
			tags[i] = MustParse(s)
		}
		index, matched, conf := NewMatcher(tags...).Match(parseList(t, desired)...)
		name := desired + " >> " + strings.Join(supported, ", ")
		test.RequireEqual(t, expect, supported[index], "%s", name)
		test.RequireEqual(t, expectMatched, matched, "%s", name)
		test.RequireEqual(t, expectConf, conf, "%s", name)
	}

	f(t, "de", "de", 0, Exact, "en", "de", "fr")
	f(t, "ja, fr", "fr", 1, Exact, "en", "de", "fr")
	// Maximized, zh-TW is zh-Hant-TW.
	f(t, "zh-TW", "zh-Hant", 0, Exact, "zh-Hans", "zh-Hant")
	f(t, "zh-Hant-HK", "zh-TW", 0, High, "zh-CN", "zh-TW")
	// CLDR's rules group regions.
	f(t, "en-AU", "en-GB", 0, High, "en", "en-GB")
	f(t, "es-AR", "es-419", 0, High, "es", "es-419")
	f(t, "es-ES", "es", 0, Exact, "es", "es-419")
	f(t, "pt-AO", "pt-PT", 0, High, "pt-BR", "pt-PT")
	// Some languages are close to others.
	f(t, "nn", "nb", 0, Low, "en", "nb")
	f(t, "br", "fr", 0, Low, "en", "fr")
	f(t, "hr", "bs", 0, High, "en", "bs")
	// Without a rule, scripts are too far apart.
	f(t, "zh-Hant", "en", -1, No, "en", "zh-Hans")
	// Variants and extensions don't matter.
	f(t, "de-CH-1996-u-co-phonebk", "de-CH", 0, Exact, "en", "de-CH")
	// A later desired locale must match better by more than the demotion.
	f(t, "en, fr", "en-GB", 0, High, "en-GB", "fr")
	f(t, "en, fr", "en-GB", 0, High, "en-GB", "fr-CA")
	f(t, "en, de", "de", 1, Exact, "ja", "de")
	// Without a match, Match returns the default locale.
	f(t, "ja", "en", -1, No, "en", "de")
	f(t, "", "en", -1, No, "en", "de")
	// und matches only itself.
	f(t, "und", "und", 0, Exact, "en", "und")
	f(t, "en-US", "en", 0, Exact, "und", "en")
	f(t, "und", "en", -1, No, "en", "de")
	// Pseudolocales match only themselves.
	f(t, "en-XA", "en-XA", 0, Exact, "en", "en-XA")
	f(t, "en", "fr", -1, No, "fr", "en-XA")
	// Ties go to the more likely locale, then the default, the paradigm locales
	// and the first supported.
	f(t, "fr-BE", "fr-CA", 0, High, "fr-CA", "fr-CH")
	f(t, "en-NZ", "en-GB", 0, High, "en-AU", "en-GB", "en-IN")
	f(t, "de-LI", "de-DE", 0, High, "de-AT", "de-DE", "de-CH")
	f(t, "sr-BA", "sr-RS", 0, High, "en", "sr-ME", "sr-RS")
	f(t, "zh-Latn", "zh-Hans", 0, Low, "en", "zh-Hani", "zh-Hans")
	f(t, "en-AA", "en", 0, High, "en-GB", "en")
	f(t, "en-CA", "en", 0, High, "en-GB", "en", "en-US")
	// Like in ICU, a language without likely subtags gets those of und.
	f(t, "qaa-GB", "qaa-US", 0, High, "qaa-CA", "qaa-US")

	m := NewMatcher()
	index, matched, conf := m.Match(MustParse("en"))
	test.RequireEqual(t, -1, index)
	test.RequireEqual(t, -1, matched)
	test.RequireEqual(t, No, conf)
}

// TestConfidenceString ensures that String names the levels of Confidence.
func TestConfidenceString(t *testing.T) {
	test.RequireEqual(t, "No", No.String())
	test.RequireEqual(t, "Low", Low.String())
	test.RequireEqual(t, "High", High.String())
	test.RequireEqual(t, "Exact", Exact.String())
	test.RequireEqual(t, "Confidence(4)", Confidence(4).String())
}

// TestMoreLikelyThan ensures that moreLikelyThan prefers the likely script
// of the language and then its likely region.
func TestMoreLikelyThan(t *testing.T) {
	f := func(t *testing.T, a, b string, expect bool) {
		t.Helper()
		ma := maximizeForMatch(MustParse(a).id())
		mb := maximizeForMatch(MustParse(b).id())
		test.RequireEqual(t, expect, ma.moreLikelyThan(&mb), "%s, %s", a, b)
	}
	f(t, "zh-Hans", "zh-Hant", true)
	f(t, "zh-Hant", "zh-Hans", false)
	f(t, "de", "de-AT", true)
	f(t, "de-AT", "de", false)
	f(t, "de-AT", "de-CH", false)
	f(t, "en", "en-US", false)
	f(t, "de", "fr", false)
	// Pseudolocales get the likely region of und and no likely script.
	f(t, "en-XA", "en-XB", false)
	f(t, "en-US-psaccent", "en-GB-psaccent", true)
	f(t, "en-Latn-psaccent", "en-Cyrl-psaccent", false)
}

// parseList parses a list of tags separated by commas.
func parseList(t testing.TB, list string) []Tag {
	t.Helper()
	tags, ok := tryParseList(list)
	test.RequireTrue(t, ok, "%s", list)
	return tags
}

// tryParseList parses a list of tags separated by commas
// and reports whether they are well-formed.
func tryParseList(list string) ([]Tag, bool) {
	var tags []Tag
	for s := range strings.SplitSeq(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			tag, err := Parse(s)
			if err != nil {
				return nil, false
			}
			tags = append(tags, tag)
		}
	}
	return tags, true
}

// TestMatchConformance ensures conformance to ICU's test data of its LocaleMatcher,
// but for the options that Matcher lacks.
func TestMatchConformance(t *testing.T) {
	file, err := os.Open("testdata/localeMatcherTest.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var (
		supported, def         string
		hasDefault             bool
		favorScript, threshold bool
	)
	cases, skipped := 0, 0
	s := bufio.NewScanner(file)
	for line := 1; s.Scan(); line++ {
		text, _, _ := strings.Cut(s.Text(), "#")
		text = strings.TrimSpace(text)
		switch {
		case text == "":
			continue
		case strings.HasPrefix(text, "** test:"):
			supported, def = "", ""
			hasDefault, favorScript, threshold = false, false, false
			continue
		case strings.HasPrefix(text, "@"):
			key, value, _ := strings.Cut(text[1:], "=")
			switch key {
			case "supported":
				supported = value
			case "default":
				def, hasDefault = value, value != ""
			case "favor":
				favorScript = value == "script"
			case "threshold":
				threshold = value != "" && value != "50"
			default:
				t.Fatalf("line %d: %s", line, text)
			}
			continue
		}
		// ICU doesn't canonicalize sh to sr-Latn, which matches sr.
		if favorScript || threshold || text == "sh >> en" {
			skipped++
			continue
		}
		desired, results, ok := strings.Cut(text, ">>")
		if !ok {
			t.Fatalf("line %d: %s", line, text)
		}
		expect := strings.Split(results, "|")
		for i := range expect {
			expect[i] = strings.TrimSpace(expect[i])
		}
		// Parse rejects some tags that ICU accepts, such as 91.
		supportedTags, ok1 := tryParseList(supported)
		desiredTags, ok2 := tryParseList(desired)
		if !ok1 || !ok2 {
			skipped++
			continue
		}
		var defTag Tag
		switch {
		case hasDefault:
			defTag = MustParse(def)
		case len(supportedTags) > 0:
			defTag = supportedTags[0]
		}
		index, matched, _ := newMatcher(defTag, supportedTags).match(desiredTags)
		var match string
		switch {
		case index >= 0:
			match = supportedTags[index].String()
		case hasDefault:
			match = defTag.String()
		case len(supportedTags) > 0:
			match = supportedTags[0].String()
		default:
			match = "null"
		}
		if expect[0] != "null" {
			expect[0] = MustParse(expect[0]).String()
		}
		test.RequireEqual(t, expect[0], match, "line %d: %s", line, text)
		if len(expect) > 1 && expect[1] != "" {
			test.RequireTrue(t, matched >= 0, "line %d: %s", line, text)
			test.RequireEqual(t,
				MustParse(expect[1]).String(),
				desiredTags[matched].String(),
				"line %d: %s", line, text)
		}
		cases++
	}
	test.RequireNoErr(t, s.Err())
	t.Logf("%d test cases, %d skipped", cases, skipped)
	if cases < 400 {
		t.Fatalf("only %d test cases", cases)
	}
}

// TestMatchCandidates ensures that match, which compares a desired locale only
// with its candidates and their region rules, matches as comparing all would.
func TestMatchCandidates(t *testing.T) {
	// The supported locales are mostly those that rules match, so that they are
	// close to desired ones.
	var supportedPool, desiredPool []string
	for _, r := range languageRules {
		supportedPool = append(supportedPool, r.supported)
		desiredPool = append(desiredPool, r.desired)
	}
	more := []string{
		"en-GB", "en-AU", "en-IN", "en-CA", "en-150", "en-001", "es-419", "es-MX",
		"es-ES", "es-AR", "pt-BR", "pt-PT", "pt-AO", "zh-Hant", "zh-TW", "zh-HK",
		"zh-MO", "zh-Hans", "zh-Latn", "ar-EG", "ar-MA", "ar-SA", "ar-001", "sr-Latn",
		"sr-Cyrl", "sr-ME", "de-AT", "de-CH", "fr-CA", "en-XA", "en-XB",
		"en-US-psaccent", "und", "und-x-abc", "und-TW", "qaa", "qaa-GB",
	}
	supportedPool = append(supportedPool, more...)
	desiredPool = append(desiredPool, more...)
	r := rand.New(rand.NewPCG(1, 2))
	pick := func(pool []string, n int) []Tag {
		tags := make([]Tag, n)
		for i := range tags {
			tags[i] = MustParse(pool[r.IntN(len(pool))])
		}
		return tags
	}
	for range 5000 {
		m := NewMatcher(pick(supportedPool, 1+r.IntN(12))...)
		desired := pick(desiredPool, 1+r.IntN(3))
		index, matched, conf := m.match(desired)
		expectIndex, expectMatched, expectConf := m.matchAll(desired)
		test.RequireEqual(t, expectIndex, index, "%v", desired)
		test.RequireEqual(t, expectMatched, matched, "%v", desired)
		test.RequireEqual(t, expectConf, conf, "%v", desired)
	}
}

// TestSupportedLocaleRules ensures that the region rules that newSupportedLocale
// keeps give the distances of all of them, for the languages and scripts of rules
// in all regions.
func TestSupportedLocaleRules(t *testing.T) {
	// Then locales of different languages are at the default distance.
	for _, r := range regionRules {
		test.RequireEqual(t, r.desired.language, r.supported.language)
	}
	// AA is unknown.
	regions := []string{"AA"}
	for _, p := range regionPartitions {
		regions = append(regions, p.region)
	}
	var locales []maximized
	for _, language := range []string{"ar", "en", "es", "pt", "zh", "de"} {
		for _, script := range []string{"Latn", "Hant"} {
			for _, region := range regions {
				l := packLanguage(language) | packScript(script) | packRegion(region)
				locales = append(locales, maximized{lsr: l})
			}
		}
	}
	for _, s := range locales {
		kept := newSupportedLocale(s)
		all := kept
		all.rules = packedRegionRules[:]
		for _, d := range locales {
			if !d.sameLanguage(&s) {
				continue
			}
			desired := desiredLocale{maximized: d}
			expect := regionDistance(&desired, &all, maxDistance)
			if dist := regionDistance(&desired, &kept, maxDistance); dist != expect {
				t.Fatalf("%v, %v: distance %d, expected %d", d, s, dist, expect)
			}
		}
	}
}

// matchAll is match comparing each desired locale with all supported locales
// and all region rules.
func (m *Matcher) matchAll(desired []Tag) (index, matched int, conf Confidence) {
	best, matched, bestDist := -1, -1, 0
	threshold := defaultScriptDistance << microBits
	for i, t := range desired {
		d := desiredLocale{maximized: maximizeForMatch(t.id())}
		found := false
		for j := range m.supported {
			s := m.supported[j]
			s.rules = packedRegionRules[:]
			languageDist := 0
			if !d.sameLanguage(&s.maximized) {
				languageDist = defaultLanguageDistance
				for _, r := range languageRules {
					if d.other == "" && s.other == "" &&
						d.lsr&languageMask == packLanguage(r.desired) &&
						s.lsr&languageMask == packLanguage(r.supported) {
						languageDist = r.distance
					}
				}
			}
			dist := distance(&d, &s, languageDist, threshold)
			switch {
			case dist == 0:
				return m.indexes[j], i, Exact
			case dist < threshold:
				best, matched, threshold, found = j, i, dist, true
				bestDist = dist
			case dist == threshold && found && dist >= 1<<microBits &&
				s.moreLikelyThan(&m.supported[best].maximized):
				best = j
			}
		}
		if threshold -= m.demotion; threshold <= 0 {
			break
		}
	}
	if best < 0 {
		return -1, -1, No
	}
	return m.indexes[best], matched, confidence(bestDist)
}

// testSupported holds the supported locales of TestMatchAllocs and BenchmarkMatch.
const testSupported = "en, en-GB, de, fr, es, es-419, pt-BR, zh-Hans, zh-Hant"

// TestMatchAllocs ensures that Match doesn't allocate.
func TestMatchAllocs(t *testing.T) {
	m := NewMatcher(parseList(t, testSupported)...)
	for _, s := range [...]string{
		"en", "en-AU", "de-CH, fr", "ja, es-MX", "zh-TW", "und", "x-abc", "en-XA", "qaa",
	} {
		desired := parseList(t, s)
		allocs := testing.AllocsPerRun(100, func() { _, _, _ = m.Match(desired...) })
		test.RequireEqual(t, 0.0, allocs, "%s", s)
	}
}

// BenchmarkMatch measures Matcher.Match.
func BenchmarkMatch(b *testing.B) {
	m := NewMatcher(parseList(b, testSupported)...)
	for _, s := range [...]string{"en", "en-AU", "de-CH, fr", "ja, es-MX", "zh-TW"} {
		desired := parseList(b, s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _, _ = m.Match(desired...)
			}
		})
	}
}
