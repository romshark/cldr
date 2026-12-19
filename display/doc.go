// Package display names locales, regions and scripts in the languages of [CLDR 49]:
//
//	en := display.In(locale.MustParse("en"))
//	en.Name(locale.MustParse("de"))         // German
//	en.Name(locale.MustParse("fr-BE"))      // French (Belgium)
//	en.Region("CH")                         // Switzerland
//	en.Script("Cyrl")                       // Cyrillic
//	display.Self(locale.MustParse("de-CH")) // Schweizer Hochdeutsch
//
// Locale names follow the [locale display name algorithm] of TR35. Names are cased
// for running text, such as немецкий for de in Russian, and [Namer.For] cases them
// for other contexts, such as a language picker:
//
//	ru := display.In(locale.MustParse("ru"))
//	ru.For(casing.Menu).Name(locale.MustParse("de")) // Немецкий
//
// The names take about 2.4 MB in a binary.
//
// [locale display name algorithm]: https://www.unicode.org/reports/tr35/tr35-general.html#locale_display_name_algorithm
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/locale_display_names.languages__a-d_.html
package display
