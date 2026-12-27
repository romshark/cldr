// Package reltime formats the [relative times] of [CLDR 49], such as 3 days ago,
// in 2 hours and yesterday:
//
//	en, de := locale.MustParse("en"), locale.MustParse("de")
//	reltime.Long(en, reltime.Day).Format(-3)       // 3 days ago
//	reltime.Long(en, reltime.Day).Format(-1)       // yesterday
//	reltime.Short(en, reltime.Hour).Format(2)      // in 2 hr.
//	reltime.Long(de, reltime.Day).Format(2)        // übermorgen
//	reltime.Long(de, reltime.Day).FormatNumeric(2) // in 2 Tagen
//
// As in ICU, [Format.Format] writes the phrases of locales, such as yesterday,
// and [Format.FormatNumeric] always writes numbers. Numbers are written as by
// [number.Decimal]. Weekdays, as in last Sunday, aren't supported.
//
// [Format.For] capitalizes relative times at the start of a sentence:
//
//	reltime.Long(de, reltime.Day).For(casing.SentenceStart).Format(-1) // Gestern
//
// Tags without relative times of their own inherit those of their likely script or
// their [locale.Tag.Parent], such as za 3 dana of sr-Latn for sr-ME.
//
// The package takes about 300 KB of a binary.
//
// [relative times]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package reltime
