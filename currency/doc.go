// Package currency provides the [ISO 4217] currency codes that [CLDR 49] knows,
// with their fraction digits, cash rounding, symbols in locales, and the
// [currencies of regions]:
//
//	en := locale.MustParse("en")
//	currency.CHF.Symbol(en)              // CHF
//	currency.CHF.NarrowSymbol(en)        // Fr.
//	currency.CHF.CashRounding()          // 2, 5: to multiples of 0.05
//	currency.JPY.Digits()                // 0
//	currency.ForRegion("CH", time.Now()) // CHF, true
//	currency.ForLocale(en, time.Now())   // USD, true
//
// [github.com/romshark/cldr/number.Currency] and
// [github.com/romshark/cldr/number.Accounting] format amounts of money.
//
// [ISO 4217]: https://www.iso.org/iso-4217-currency-codes.html
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/numbers.currency_display_names_and_symbols.html
// [currencies of regions]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Supplemental_Currency_Data
package currency
