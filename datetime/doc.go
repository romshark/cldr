// Package datetime formats times in the [date and time formats] of locales:
//
//	de := locale.MustParse("de")
//	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 3600))
//	datetime.Date(de, datetime.Full).Format(t) // Samstag, 5. Dezember 2026
//	datetime.Time(de, datetime.Full).Format(t) // 15:04:05 GMT+01:00
//
// Formats use the Gregorian calendar and the default digits of the locale,
// such as Arabic-Indic digits in ar-EG. They ignore the keywords ca, hc and nu
// of a tag, and the calendars that some regions prefer, such as Buddhist in Thailand.
//
// The full and long time formats write UTC by name, such as Coordinated Universal
// Time in English, if the zone abbreviation of a time is UTC, as with [time.Time.UTC].
// They write other zones as offsets from GMT, such as GMT-08:00, as CLDR does
// for zones without a name. Zone names, such as Pacific Standard Time,
// would take megabytes.
//
// Based on [CLDR 49].
//
// [date and time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/date_&_time.gregorian.html
package datetime
