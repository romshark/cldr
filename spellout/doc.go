// Package spellout formats numbers in words, such as one thousand two hundred
// thirty-four, by the [spellout rules] of [CLDR 49], as ICU does for {n, spellout}:
//
//	en := locale.MustParse("en")
//	s := spellout.New(en)
//	s.Format(1234)     // one thousand two hundred thirty-four
//	s.FormatFloat(3.5) // three point five
//
// Locales have more rule sets, for ordinals, years, and grammatical genders and
// cases, which [WithRuleSet] takes by name, as {n, spellout, %name} does:
//
//	o, _ := spellout.WithRuleSet(en, "spellout-ordinal")
//	o.Format(22) // twenty-second
//	y, _ := spellout.WithRuleSet(en, "spellout-numbering-year")
//	y.Format(1999) // nineteen ninety-nine
//	f, _ := spellout.WithRuleSet(locale.MustParse("de"), "spellout-cardinal-feminine")
//	f.Format(1) // eine
//
// [RuleSets] lists them. [Duration] formats seconds by the rules of ICU 79.1,
// as {d, duration}, which CLDR lacks, and [DurationWithRuleSet] by their other
// rule sets, as {d, duration, %name}:
//
//	spellout.Duration(en).Format(62) // 1:02
//	w, _ := spellout.DurationWithRuleSet(en, "with-words")
//	w.Format(62) // 1 minute, 2 seconds
//
// [Format.For] capitalizes numbers for where they go, such as the start
// of a sentence:
//
//	s.For(casing.SentenceStart).Format(22) // Twenty-two
//
// The rules write large numbers in digits, such as from 10^18 in en.
// Numbers that ICU fails on, such as the duration 59.5, format in digits too.
//
// The data takes about 700 KB of a binary.
//
// [spellout rules]: https://www.unicode.org/reports/tr35/tr35-numbers.html#SpelloutRules
// [CLDR 49]: https://github.com/unicode-org/cldr/tree/release-49/common/rbnf
package spellout
