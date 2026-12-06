// Package plural implements the [CLDR plural rules] and [plural ranges] of locales.
//
// [LocaleCategories] reports the plural categories that a locale uses,
// and [LocaleFuncs] returns the functions that select one for a number.
// The functions take the [Operands] of a source number,
// because the rules also test its visible fraction digits.
// In English, 1 is one but 1.0 is other:
//
//	cardinal, _ := plural.LocaleFuncs(locale.MustParse("en"))
//	cardinal(plural.Operands{I: 1}) // "one"
//	o, _ := plural.ParseOperands("1.0")
//	cardinal(o) // "other"
//
// [LocaleRangeFunc] returns the function that selects the category of a range,
// such as 1–3, by those of its start and end.
//
// Based on [CLDR 49].
//
// [CLDR plural rules]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Language_Plural_Rules
// [plural ranges]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_Ranges
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/supplemental/language_plural_rules.html
package plural
