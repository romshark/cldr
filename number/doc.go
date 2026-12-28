// Package number formats numbers in the decimal, scientific, percent, currency and
// accounting [number formats] of locales, with their symbols, digits and grouping:
//
//	de := locale.MustParse("de")
//	s, _ := number.Decimal(de).Format(1234567.891)          // 1.234.567,891
//	s, _ = number.Currency(de, currency.EUR).Format(1234.5) // 1.234,50 €
//
// [Skeleton] takes the format from an ICU [number skeleton] instead, such as
// compact-short or currency/EUR sign-accounting, and [Pattern] from a
// [number pattern], such as #,##0.00.
// [Format.FormatRange] writes ranges, such as 3–5 and €3.00 – €5.00.
//
// Formats use the numbering system of the keyword nu of a tag, such as Thai digits
// in en-u-nu-thai, or else the default of the locale, such as Arabic-Indic digits
// in ar-EG. Where a locale lacks data in a numbering system, formats take its data
// in latn with the digits of the system, except in arab and arabext, which take the
// data of the root locale. There ICU takes only the symbols of root, and most
// patterns and the grouping of the locale.
//
// As in ICU, a float rounds half to even from its shortest decimal,
// so with 2 fraction digits, 1.005 becomes 1.00 and 1.015 becomes 1.02.
//
// Formatting also returns the [plural.Operands] of the number
// as written, so that its plural category agrees with its digits.
// For an integer part of more than 18 digits, the operand I is its last 18 digits
// plus 10¹⁸, which selects the same category. NaN and the infinities have zero operands.
//
// Based on [CLDR 49].
//
// [number formats]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Formats
// [number skeleton]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
// [number pattern]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Patterns
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/numbers.number_formatting_patterns.html
package number
