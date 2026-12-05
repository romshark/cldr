// Package number formats numbers in the decimal, percent and currency
// [number formats] of locales, with their symbols, digits and grouping:
//
//	de := locale.MustParse("de")
//	s, _ := number.Decimal(de).Format(1234567.891)          // 1.234.567,891
//	s, _ = number.Currency(de, currency.EUR).Format(1234.5) // 1.234,50 €
//
// Formats use the default numbering system of a locale, such as Arabic-Indic
// digits in ar-EG, and ignore the keyword nu of a tag.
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
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/numbers.number_formatting_patterns.html
package number
