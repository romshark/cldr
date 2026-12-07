// Package ordinal formats integers as ordinals in digits, such as 1st,
// by the [rule-based number formats] of [CLDR 49]:
//
//	en, fr := locale.MustParse("en"), locale.MustParse("fr")
//	ordinal.New(en).Format(1)                     // 1st
//	ordinal.New(en).Format(22)                    // 22nd
//	ordinal.New(fr).Format(1)                     // 1er
//	ordinal.New(locale.MustParse("de")).Format(3) // 3.
//	ordinal.New(locale.MustParse("zh")).Format(3) // 第3
//
// Locales that inflect ordinals for gender or case have more rule sets,
// which [NewRuleSet] takes by name:
//
//	f, _ := ordinal.NewRuleSet(fr, "%digits-ordinal-feminine")
//	f.Format(1) // 1re
//
// The default rule set of some of them, such as ru, writes the number alone.
//
// Numbers are written in the digits and separators of [number.Decimal], but grouped
// as the rules say, such as 1.000.º in es, where number.Decimal writes 1000.
// Package [github.com/romshark/cldr/spellout] writes ordinals in words,
// such as twenty-second.
//
// The data takes about 50 KB of a binary.
//
// [rule-based number formats]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Rule-Based_Number_Formatting
// [CLDR 49]: https://github.com/unicode-org/cldr/tree/release-49/common/rbnf
package ordinal
