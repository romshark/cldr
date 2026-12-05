// Package display names locales in the languages of CLDR:
//
//	en := display.In(locale.MustParse("en"))
//	en.Name(locale.MustParse("de"))         // German
//	en.Name(locale.MustParse("fr-BE"))      // French (Belgium)
//	display.Self(locale.MustParse("de-CH")) // Schweizer Hochdeutsch
//
// Names follow the [locale display name algorithm] of TR35 and are cased for running
// text, such as немецкий for de in Russian, so a language picker may need
// to capitalize them.
//
// The names take about 2.8 MB in a binary.
//
// Based on [CLDR 49].
//
// [locale display name algorithm]: https://www.unicode.org/reports/tr35/tr35-general.html#locale_display_name_algorithm
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/locale_display_names.languages__a-d_.html
package display
