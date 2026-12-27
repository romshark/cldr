package locale

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestParse ensures that Parse returns tags in canonical form.
func TestParse(t *testing.T) {
	f := func(t *testing.T, input, expect string) {
		t.Helper()
		tag, err := Parse(input)
		test.RequireNoErr(t, err, "%s", input)
		test.RequireEqual(t, expect, tag.String(), "%s", input)
		// The canonical form is a fixed point.
		again, err := Parse(expect)
		test.RequireNoErr(t, err, "%s", expect)
		test.RequireEqual(t, tag, again, "%s", expect)
	}

	// The examples of TR35, section BCP 47 Language Tag Conversion.
	f(t, "en-US", "en-US")
	f(t, "iw-FX", "he-FR")
	f(t, "cmn-TW", "zh-TW")
	f(t, "zh-cmn-TW", "zh-TW")
	f(t, "sr-CS", "sr-RS")
	f(t, "sh", "sr-Latn")
	f(t, "sh-Cyrl", "sr-Cyrl")
	f(t, "hy-SU", "hy-AM")
	f(t, "i-enochian", "und-x-i-enochian")
	f(t, "x-abc", "und-x-abc")

	// The examples of TR35, section Legacy Variants.
	f(t, "en_US_POSIX", "en-US-u-va-posix")
	f(t, "en-US-POSIX-u-kn-true", "en-US-u-kn-va-posix")
	f(t, "en-US-POSIX-u-kn-va-posix", "en-US-u-kn-va-posix")

	// The examples of TR35, Annex C.
	f(t, "ja-Latn-fonipa-hepburn-heploc", "ja-Latn-alalc97-fonipa")
	f(t, "en-u-ms-imperial", "en-u-ms-uksystem")
	f(t, "en-u-rg-fi01", "en-u-rg-axzzzz")

	// Case and separators.
	f(t, "EN_latn_us", "en-Latn-US")
	f(t, "DE-u-CO-PHONEBK", "de-u-co-phonebk")
	f(t, "en-X-Foo", "en-x-foo")

	// root is und, and a leading script gets und.
	f(t, "root", "und")
	f(t, "ROOT", "und")
	f(t, "root-u-co-phonebk", "und-u-co-phonebk")
	f(t, "root-US", "und-Root-US")
	f(t, "Latn-US", "und-Latn-US")
	f(t, "und", "und")

	// BCP 47 legacy tags and extlang subtags.
	f(t, "i-klingon", "tlh")
	f(t, "i-default", "en-x-i-default")
	f(t, "zh-min", "nan-x-zh-min")
	f(t, "zh_min_nan", "nan")
	f(t, "en-GB-oed", "en-GB-oxendict")
	f(t, "sgn-BE-FR", "sfb")
	f(t, "zh-yue-HK", "yue-HK")
	f(t, "art-lojban", "jbo")

	// Language aliases. CLDR also replaces the primary encompassed language
	// of a macrolanguage, such as arb, with the macrolanguage, such as ar,
	// which x/text didn't.
	f(t, "mo", "ro")
	f(t, "tl", "fil")
	f(t, "arb", "ar")
	f(t, "swh-KE", "sw-KE")
	f(t, "no", "no")
	f(t, "no-bokmal", "nb")
	f(t, "hye-arevmda", "hyw")

	// The territory exception: the likely region of the language and script,
	// if the alias lists it, and else the first region.
	f(t, "az-SU", "az-AZ")
	f(t, "az-Arab-SU", "az-Arab-RU")
	f(t, "und-SU", "und-RU")
	f(t, "und-Cyrl-SU", "und-Cyrl-RU")
	f(t, "sh-YU", "sr-Latn-RS")

	// Order: variants, extensions, attributes and keys.
	f(t, "sl-rozaj-biske-1994", "sl-1994-biske-rozaj")
	f(t, "en-u-ca-gregory-t-ja", "en-t-ja-u-ca-gregory")
	f(t, "en-z-zz-a-aa", "en-a-aa-z-zz")
	f(t, "de-u-foo-bar-co-phonebk", "de-u-bar-foo-co-phonebk")
	f(t, "en-u-nu-latn-ca-buddhist", "en-u-ca-buddhist-nu-latn")
	f(t, "en-t-m0-names-h0-hybrid", "en-t-h0-hybrid-m0-prprname")
	f(t, "en-u-ca-gregory-x-u-a", "en-u-ca-gregory-x-u-a")

	// The u extension: true is removed, and aliases and deprecated values are replaced.
	f(t, "en-u-kn-true", "en-u-kn")
	f(t, "en-u-kb-yes", "en-u-kb")
	f(t, "en-u-ca-islamicc", "en-u-ca-islamic-civil")
	f(t, "en-u-ca-islamic-civil", "en-u-ca-islamic-civil")
	f(t, "en-u-ca-ethiopic-amete-alem", "en-u-ca-ethioaa")
	f(t, "en-u-tz-cnckg", "en-u-tz-cnsha")
	f(t, "en-u-sd-lud", "en-u-sd-lucl")
	f(t, "en-u-attr", "en-u-attr")

	// The t extension: tlang is canonical and lowercase, and true remains.
	f(t, "en-t-iw-Latn", "en-t-he-latn")
	f(t, "und-Latn-t-und-hani-m0-names", "und-Latn-t-und-hani-m0-prprname")
	f(t, "en-t-k0-true", "en-t-k0-true")
	f(t, "en-t-sh-SU", "en-t-sr-latn-ru")

	// The private use subtags remain as they are, after the extensions.
	f(t, "sh-x-sh", "sr-Latn-x-sh")
	f(t, "en-x-1-a", "en-x-1-a")

	// As many variants as Parse allows.
	f(t, "en"+manyVariants(32), "en"+manyVariants(32))
	f(t, "en-t-en"+manyVariants(32), "en-t-en"+manyVariants(32))
}

// TestParseErr ensures that Parse and ParseTag reject ill-formed identifiers
// and name the rejected part.
func TestParseErr(t *testing.T) {
	f := func(t *testing.T, input, expect string) {
		t.Helper()
		expect = fmt.Sprintf("locale: parsing %q: invalid syntax: %s", input, expect)
		_, err := Parse(input)
		var syntaxErr SyntaxError
		test.RequireTrue(t, errors.As(err, &syntaxErr), "%q", input)
		test.RequireEqual(t, expect, err.Error(), "%q", input)
		_, syntaxErr = ParseTag(input)
		test.RequireFalse(t, syntaxErr.IsZero(), "%q", input)
		test.RequireEqual(t, expect, syntaxErr.Error(), "%q", input)
	}

	f(t, "", `subtag ""`)
	f(t, "-", `subtag ""`)
	f(t, "en-", `subtag ""`)
	f(t, "en--US", `subtag ""`)
	f(t, "e", `language "e"`)
	f(t, "E", `language "e"`)
	f(t, "1234", `language "1234"`)
	f(t, "abcdefghi", `subtag "abcdefghi"`)
	f(t, "en-abcdefghi", `subtag "abcdefghi"`)
	f(t, "en US", `character ' '`)
	f(t, "en_US@collation=phonebook", `character '@'`)
	// é (U+00E9) is the bytes C3 A9 in UTF-8, and C3 is Ã (U+00C3) in Latin-1.
	f(t, "en-é", `character 'Ã'`)
	f(t, "i-foo", `language "i"`)
	f(t, "x", `empty extension "x"`)
	f(t, "en-US-US", `subtag "us"`)
	f(t, "en-1a2", `subtag "1a2"`)
	f(t, "en-fonipa-fonipa", `repeated variant "fonipa"`)
	f(t, "en-u", `empty extension "u"`)
	f(t, "en-t", `empty extension "t"`)
	f(t, "en-a", `empty extension "a"`)
	f(t, "en-x", `empty extension "x"`)
	f(t, "en-a-b", `empty extension "a"`)
	f(t, "en-u-ca-gregory-u-nu-latn", `repeated extension "u"`)
	f(t, "en-u-ca-gregory-ca-buddhist", `repeated key "ca"`)
	f(t, "en-u-a1-foo", `u extension key "a1"`)
	f(t, "en-t-m0", `key "m0" without value`)
	f(t, "en-t-m0-names-m0-names", `repeated key "m0"`)
	f(t, "en-t-0m-names", `t extension key "0m"`)
	f(t, "en-t-en-fonipa-fonipa", `repeated variant "fonipa"`)
	f(t, "en-t-1234", `empty extension "t"`)
	f(t, "en-u-ca-gregory-a1", `u extension key "a1"`)
	// The message has the subtag in lowercase, unless split rejects it.
	f(t, "en-ABCDEFGHI", `subtag "ABCDEFGHI"`)
	f(t, "EN-US-US", `subtag "us"`)
	f(t, "en-FONIPA-FONIPA", `repeated variant "fonipa"`)
	f(t, "en-ABCDE-ABCDE", `repeated variant "abcde"`)
	f(t, "en-U", `empty extension "u"`)
	f(t, "EN-U-A1-FOO", `u extension key "a1"`)
	f(t, "en-u-CA-gregory-CA-buddhist", `repeated key "ca"`)
	f(t, "en-T-0M-NAMES", `t extension key "0m"`)
	f(t, "en-T-M0", `key "m0" without value`)
	f(t, "en"+manyVariants(33), "more than 32 variants")
	f(t, "en-t-en"+manyVariants(33), "more than 32 variants")
}

// manyVariants returns n variants to append to a tag, such as -10000-10001.
func manyVariants(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "-%d", 10000+i)
	}
	return b.String()
}

// TestSyntaxErrorZero ensures that a well-formed string has a zero SyntaxError
// and that Parse returns nil for it.
func TestSyntaxErrorZero(t *testing.T) {
	_, syntaxErr := ParseTag("en-US")
	test.RequireTrue(t, syntaxErr.IsZero())
	_, err := Parse("en-US")
	test.RequireTrue(t, err == nil)
	test.RequireEqual(t, "locale: well-formed", SyntaxError{}.Error())
}

// TestParseErrAllocs ensures that ParseTag doesn't allocate the error
// and that Parse allocates only the error.
func TestParseErrAllocs(t *testing.T) {
	for _, s := range [...]string{
		"", "e", "E", "en US", "en-fonipa-fonipa", "en-FONIPA-FONIPA", "EN-US-US",
		"en-a", "en-u-ca-gregory-ca-buddhist", "en-u-CA-gregory-CA-buddhist",
		"EN-U-A1-FOO", "en-t-m0", "en-T-M0", "en-T-0M-NAMES", "en-t-en-fonipa-fonipa",
	} {
		allocs := testing.AllocsPerRun(100, func() { _, _ = Parse(s) })
		test.RequireEqual(t, 1.0, allocs, "%q", s)
		allocs = testing.AllocsPerRun(100, func() { _, _ = ParseTag(s) })
		test.RequireEqual(t, 0.0, allocs, "%q", s)
	}
}

// FuzzParse ensures that Parse returns a canonical tag or a syntax error for any input.
func FuzzParse(f *testing.F) {
	for _, s := range [...]string{
		"en-US", "zh-cmn-TW", "i-enochian", "en_US_POSIX", "root-u-co-phonebk",
		"ja-Latn-fonipa-hepburn-heploc", "en-u-rg-fi01", "en-t-sh-SU-m0-names",
		"de-u-foo-bar-co-phonebk-z-zz-a-aa-x-u-a", "en-US-POSIX-u-kn-true",
		"", "en--US", "en-fonipa-fonipa", "en-u-a1-foo", "en-t-en-fonipa-fonipa",
	} {
		f.Add(s)
	}
	file, err := os.Open("testdata/localeCanonicalization.txt")
	test.RequireNoErr(f, err)
	defer func() { _ = file.Close() }()
	s := bufio.NewScanner(file)
	for s.Scan() {
		input, _, ok := strings.Cut(s.Text(), "\t;\t")
		if ok && !strings.HasPrefix(input, "#") {
			f.Add(input)
		}
	}
	test.RequireNoErr(f, s.Err())

	f.Fuzz(func(t *testing.T, s string) {
		tag, err := Parse(s)
		// Subtags are case-insensitive, and "-" and "_" separate them alike.
		for _, same := range [...]string{
			asciiUpper(s), asciiLower(s), strings.ReplaceAll(s, "-", "_"),
		} {
			other, otherErr := Parse(same)
			test.RequireEqual(t, err == nil, otherErr == nil, "%q, %q", s, same)
			test.RequireEqual(t, tag, other, "%q, %q", s, same)
		}
		// ParseTag agrees with Parse.
		tagOfParseTag, syntaxErr := ParseTag(s)
		test.RequireEqual(t, tag, tagOfParseTag, "%q", s)
		test.RequireEqual(t, err == nil, syntaxErr.IsZero(), "%q", s)
		if err != nil {
			test.RequireEqual(t, err.Error(), syntaxErr.Error(), "%q", s)
			return
		}
		// The canonical form is a fixed point.
		again, err := Parse(tag.String())
		test.RequireNoErr(t, err, "%q: %s", s, tag)
		test.RequireEqual(t, tag, again, "%q: %s", s, tag)

		_ = tag.Validate()
		// Maximize returns a canonical tag and is idempotent.
		maximized := tag.Maximize()
		again, err = Parse(maximized.String())
		test.RequireNoErr(t, err, "%q: %s", s, maximized)
		test.RequireEqual(t, maximized, again, "%q: %s", s, maximized)
		test.RequireEqual(t, maximized, maximized.Maximize(), "%q: %s", s, maximized)
		// Minimize returns a canonical tag, is idempotent and keeps the maximized tag.
		minimized := tag.Minimize()
		again, err = Parse(minimized.String())
		test.RequireNoErr(t, err, "%q: %s", s, minimized)
		test.RequireEqual(t, minimized, again, "%q: %s", s, minimized)
		test.RequireEqual(t, minimized, minimized.Minimize(), "%q: %s", s, minimized)
		test.RequireEqual(t, maximized, minimized.Maximize(), "%q: %s", s, minimized)
		// A tag matches itself.
		index, matched, conf := NewMatcher(tag).Match(tag)
		test.RequireEqual(t, 0, index, "%q: %s", s, tag)
		test.RequireEqual(t, 0, matched, "%q: %s", s, tag)
		test.RequireEqual(t, Exact, conf, "%q: %s", s, tag)
		// The parents of the tag are canonical and lead to Root.
		p := tag
		for range len(tag.String()) {
			if p == Root {
				break
			}
			p = p.Parent()
			again, err := Parse(p.String())
			test.RequireNoErr(t, err, "%q: %s", s, p)
			test.RequireEqual(t, p, again, "%q: %s", s, p)
		}
		test.RequireEqual(t, Root, p, "%q: %s", s, tag)
	})
}

// asciiUpper returns s with the ASCII letters in uppercase.
// [strings.ToUpper] also maps letters such as ſ (U+017F) to ASCII.
func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// asciiLower returns s with the ASCII letters in lowercase.
// [strings.ToLower] also maps letters such as K (U+212A) to ASCII.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}

// TestConformance ensures conformance to the canonicalization test data of CLDR.
func TestConformance(t *testing.T) {
	file, err := os.Open("testdata/localeCanonicalization.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		input, expect, ok := strings.Cut(line, "\t;\t")
		if !ok {
			t.Fatalf("line %q", line)
		}
		tag, err := Parse(input)
		test.RequireNoErr(t, err, "%s", input)
		test.RequireEqual(t,
			expect,
			strings.ReplaceAll(tag.String(), "-", "_"),
			"%s", input)
		lines++
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestTag ensures that the methods of Tag return its subtags.
func TestTag(t *testing.T) {
	tag := MustParse("sr-Latn-RS-ekavsk-1994-u-nu-latn")
	test.RequireEqual(t, "sr", tag.Language())
	test.RequireEqual(t, "Latn", tag.Script())
	test.RequireEqual(t, "RS", tag.Region())
	test.RequireDeepEqual(t, []string{"1994", "ekavsk"}, tag.Variants())

	en := MustParse("en")
	test.RequireEqual(t, "en", en.Language())
	test.RequireEqual(t, "", en.Script())
	test.RequireEqual(t, "", en.Region())
	test.RequireDeepEqual(t, nil, en.Variants())

	// Equal tags have the same canonical form.
	test.RequireEqual(t, MustParse("he-IL"), MustParse("IW_il"))
	test.RequireFalse(t, MustParse("en") == MustParse("en-Latn-US"))
}

// TestKeyword ensures that [Tag.Keyword] returns the values of keywords
// of the u extension only.
func TestKeyword(t *testing.T) {
	f := func(t *testing.T, tag, key, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, MustParse(tag).Keyword(key), "%s %s", tag, key)
	}

	f(t, "en-u-hc-h23", "hc", "h23")
	f(t, "en-u-ca-buddhist-hc-h23-nu-thai", "hc", "h23")
	f(t, "en-u-ca-buddhist-hc-h23-nu-thai", "nu", "thai")
	f(t, "en-u-ca-islamic-umalqura-nu-arab", "ca", "islamic-umalqura")
	f(t, "en-u-ca-islamic-umalqura-x-foo", "ca", "islamic-umalqura")
	f(t, "de-u-bar-foo-co-phonebk", "co", "phonebk")
	f(t, "en-u-kn-true", "kn", "true")
	f(t, "en-u-kn-nu-latn", "kn", "true")
	f(t, "en-t-ja-u-nu-latn-z-zz", "nu", "latn")
	f(t, "en", "hc", "")
	f(t, "en-u-nu-latn", "hc", "")
	// Attributes, values and the subtags of other extensions aren't keys.
	f(t, "en-u-bar-foo-co-phonebk", "bar", "")
	f(t, "en-u-ca-gregory-nu-latn", "gregory", "")
	f(t, "en-t-ja-m0-names", "m0", "")
	f(t, "en-a-hc-h23", "hc", "")
	f(t, "en-x-u-hc-h23", "hc", "")
}

// TestKeywordAllocs ensures that [Tag.Keyword] doesn't allocate.
func TestKeywordAllocs(t *testing.T) {
	tag := MustParse("en-t-ja-u-ca-buddhist-hc-h23-nu-thai-x-foo")
	var value string
	allocs := testing.AllocsPerRun(100, func() { value = tag.Keyword("nu") })
	test.RequireEqual(t, 0.0, allocs)
	test.RequireEqual(t, "thai", value)
}

// TestRoot ensures that Root is und and the zero Tag.
func TestRoot(t *testing.T) {
	test.RequireEqual(t, "und", Root.String())
	test.RequireEqual(t, "und", Root.Language())
	test.RequireEqual(t, Root, MustParse("und"))
	test.RequireEqual(t, Root, MustParse("root"))
	test.RequireEqual(t, Root, Tag{})
	test.RequireEqual(t, "und-US", MustParse("und-US").String())
	test.RequireEqual(t, "und", MustParse("und-US").Language())
}

// TestAppendText ensures that AppendText appends the tag as String returns it.
func TestAppendText(t *testing.T) {
	for _, s := range [...]string{"und", "zh-Hant-TW", "en-US-u-ca-gregory-x-abc"} {
		b, err := MustParse(s).AppendText([]byte("tag: "))
		test.RequireNoErr(t, err)
		test.RequireEqual(t, "tag: "+s, string(b))
	}
}

// TestMustParse ensures that MustParse panics with the error of Parse.
func TestMustParse(t *testing.T) {
	defer func() {
		err, ok := recover().(error)
		test.RequireTrue(t, ok)
		var syntaxErr SyntaxError
		test.RequireTrue(t, errors.As(err, &syntaxErr))
		test.RequireEqual(t,
			`locale: parsing "en-": invalid syntax: subtag ""`,
			err.Error())
	}()
	MustParse("en-")
}

// TestPairBit ensures that pairBit numbers the subtags of two letters, ignoring case.
func TestPairBit(t *testing.T) {
	f := func(t *testing.T, subtag string, expectWord int, expectBit uint64) {
		t.Helper()
		word, bit, ok := pairBit(subtag)
		test.RequireTrue(t, ok, "%q", subtag)
		test.RequireEqual(t, expectWord, word, "%q", subtag)
		test.RequireEqual(t, expectBit, bit, "%q", subtag)
	}

	f(t, "aa", 0, 1)
	f(t, "AB", 0, 1<<1)
	f(t, "zz", 10, 1<<35)
	f(t, "ZZ", 10, 1<<35)
	for _, subtag := range []string{"", "a", "abc", "a1", "1a", "a-", "[a", "a@"} {
		_, _, ok := pairBit(subtag)
		test.RequireFalse(t, ok, "%q", subtag)
	}
}

// id returns the languageID of s, with the regions of s joined by spaces.
func (s *subtags) id() languageID {
	return languageID{s.language(), s.script(), s.region(), s.variants()}
}

// TestRulesBySubtag ensures that rulesBySubtag holds each rule once, in order,
// under the subtag of its first nonempty field.
func TestRulesBySubtag(t *testing.T) {
	count := 0
	for _, x := range [...]*subtagIndex{
		&rulesBySubtag.language, &rulesBySubtag.script,
		&rulesBySubtag.region, &rulesBySubtag.variant,
	} {
		for i := range x.subtags.Len() {
			positions := rulesOf(x, x.subtags.Key(i))
			test.RequireTrue(t, slices.IsSorted(positions))
			count += len(positions)
		}
	}
	test.RequireEqual(t, len(aliasRules), count)
	for i := range aliasRules {
		from := &aliasRules[i].from
		x, subtag := &rulesBySubtag.language, from.language()
		switch {
		case subtag != "":
		case from.script() != "":
			x, subtag = &rulesBySubtag.script, from.script()
		case from.region() != "":
			x, subtag = &rulesBySubtag.region, from.region()
		default:
			x = &rulesBySubtag.variant
			subtag, _, _ = strings.Cut(from.variants(), "-")
		}
		test.RequireTrue(t, slices.Contains(rulesOf(x, subtag), uint16(i)), "rule %d", i)
	}
}

// TestAliasRules ensures that the replacements are canonical and the rules ordered.
func TestAliasRules(t *testing.T) {
	for _, r := range aliasRules {
		for region := range strings.SplitSeq(r.to.region(), " ") {
			to := r.to.id()
			to.region = region
			canonical := to
			canonicalizeID(&canonical)
			test.RequireEqual(t, to, canonical, "%+v", to)
		}
	}
	// Annex C of TR35 puts the rules whose types have more subtags first,
	// and then those with subtags in earlier fields. Genlocale tests
	// the examples of its section Preprocessing.
	position := func(from languageID) int {
		return slices.IndexFunc(aliasRules[:],
			func(r aliasRule) bool { return r.from.id() == from })
	}
	test.RequireTrue(t,
		position(languageID{variants: "hepburn-heploc"}) <
			position(languageID{variants: "heploc"}))
	test.RequireTrue(t,
		position(languageID{language: "sgn", region: "BR"}) <
			position(languageID{language: "aa", variants: "saaho"}))
}

// aliasMap returns the aliases of t and their replacements.
func aliasMap(t *aliasTable) map[string]string {
	m := make(map[string]string)
	for i := range t.aliases.Len() {
		m[t.aliases.Key(i)] = aliasSubtag(t.replacements[i])
	}
	return m
}

// TestAliasTables ensures that replacement finds the replacement of each alias.
func TestAliasTables(t *testing.T) {
	for _, table := range [...]*aliasTable{
		&legacyAliases, &uValueAliases, &tValueAliases, &subdivisionAliases,
	} {
		test.RequireEqual(t, table.aliases.Len(), len(table.replacements))
		for alias, r := range aliasMap(table) {
			found, ok := replacement(table, alias)
			test.RequireTrue(t, ok, "%s", alias)
			test.RequireEqual(t, r, found)
			_, ok = replacement(table, alias+"x")
			test.RequireFalse(t, ok, "%sx", alias)
		}
	}
}

// TestLegacyAliases ensures that legacy aliases are lowercase, replacements parse
// and legacyShapes has the shape of each alias.
func TestLegacyAliases(t *testing.T) {
	var shapes uint64
	for k, r := range aliasMap(&legacyAliases) {
		test.RequireEqual(t, strings.ToLower(k), k)
		_, err := Parse(r)
		test.RequireNoErr(t, err, "%s: %s", k, r)
		subtags, syntaxErr := split(nil, k)
		test.RequireTrue(t, syntaxErr.IsZero(), "%s", k)
		shapes |= shape(subtags)
	}
	test.RequireEqual(t, shapes, legacyShapes)
}

// TestParseAllocs ensures that Parse doesn't allocate the strings of a tag
// that the input or CLDR holds, in any case.
func TestParseAllocs(t *testing.T) {
	// f checks that Parse allocates expect times.
	f := func(t *testing.T, input string, expect float64) {
		t.Helper()
		var err error
		allocs := testing.AllocsPerRun(100, func() { _, err = Parse(input) })
		test.RequireNoErr(t, err, "%s", input)
		test.RequireEqual(t, expect, allocs, "%s", input)
	}

	f(t, "en", 0)
	f(t, "pt_PT", 0)
	f(t, "zh-cmn-Hant-TW", 0)
	f(t, "iw-FX", 0)
	f(t, "sh-YU", 0)
	f(t, "i-klingon", 0)
	f(t, "sl-1994-biske-rozaj", 0)
	f(t, "en-US-u-ca-gregory-nu-latn", 0)
	f(t, "en-t-he-m0-ungegn", 0)
	f(t, "en-x-abc", 0)
	f(t, "EN-us", 0)
	f(t, "zh-hant-tw", 0)
	f(t, "ZH-HANT-TW", 0)
	f(t, "sh-yu", 0)
	f(t, "en-FONIPA", 0)
	f(t, "en_US_POSIX", 0)
	f(t, "de-de-u-co-phonebk", 0)
	f(t, "und-Latn-t-und-cyrl", 0)
	f(t, "en-us-x-twain", 0)
	// The input lacks the canonical extensions or variants, and CLDR lacks them too.
	f(t, "de-DE-U-CO-PHONEBK", 1)
	f(t, "en_u_ca_islamic_civil", 1)
	f(t, "und-latn-t-und-CYRL", 1)
	f(t, "en-x-ABC", 1)
	f(t, "sl-ROZAJ-biske", 1)
	f(t, "en-t-iw-m0-names", 1)
}

// BenchmarkParseTag measures ParseTag.
func BenchmarkParseTag(b *testing.B) {
	for _, s := range [...]string{
		"en", "pt_PT",
		"zh-cmn-Hant-TW",
		"iw-FX",
		"sh-YU",
		"i-klingon",
		"en-US-u-ca-gregory-nu-latn",
		"en-t-iw-m0-names",
		// Ill-formed:
		"en-fonipa-fonipa",
		"en-u-ca-gregory-ca-buddhist",
	} {
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_, _ = ParseTag(s)
			}
		})
	}
}

// BenchmarkString measures Tag.String.
func BenchmarkString(b *testing.B) {
	for _, s := range [...]string{
		"und",
		"en",
		"zh-Hant-TW",
		"en-US-u-ca-gregory-nu-latn",
	} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.String()
			}
		})
	}
}
