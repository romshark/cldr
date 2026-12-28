// Package datetime formats times in the [date and time formats] of locales:
//
//	de := locale.MustParse("de")
//	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 3600))
//	datetime.Date(de, datetime.Full).Format(t) // Samstag, 5. Dezember 2026
//	datetime.Time(de, datetime.Full).Format(t) // 15:04:05 GMT+01:00
//
// [Skeleton] picks formats by [skeleton], as ICU message arguments such as
// {t, date, ::yMMMdjm} do:
//
//	f, _ := datetime.Skeleton(de, "yMMMdjm")
//	f.Format(t) // 5. Dez. 2026, 15:04
//
// [Pattern] formats by [pattern], as {t, date, yyyy-MM-dd} does:
//
//	f, _ = datetime.Pattern(de, "d. MMMM y, HH:mm 'Uhr'")
//	f.Format(t) // 5. Dezember 2026, 15:04 Uhr
//
// [Interval] formats ranges of times by skeleton, writing once what the start
// and end share:
//
//	r, _ := datetime.Interval(de, "yMMMd")
//	r.Format(t, t.AddDate(0, 0, 2)) // 5.–7. Dez. 2026
//
// [Format.For] and [IntervalFormat.For] capitalize names that locales write
// in lowercase, such as French months and weekdays, for where a time goes:
//
//	f, _ = datetime.Pattern(locale.MustParse("fr"), "EEEE d MMMM")
//	f.For(casing.SentenceStart).Format(t) // Samedi 5 décembre
//
// Formats use the digits of the [default numbering system] of a locale, such as
// Arabic-Indic digits in ar-EG, or those of the keyword [nu] of a tag, such as Latin
// digits in ar-EG-u-nu-latn. With algorithmic numbering systems, such as roman,
// they write Latin digits. The keyword [hc] sets the hour cycle, such as 15:04
// in en-u-hc-h23, or else the region of the keyword [rg], as in en-US-u-rg-gbzzzz,
// or a region that CLDR has no locale for, as in en-RU.
//
// Formats use the Gregorian calendar. They ignore the keyword [ca] of a tag and
// the [calendars that regions prefer], such as Buddhist in th-TH and en-u-rg-thzzzz.
// [Fractions of seconds] keep their digits past milliseconds, where ICU writes zeros.
//
// The [zone fields] z and zzzz, as in the full and long time formats, write UTC
// by name, such as Coordinated Universal Time in English, if the zone abbreviation
// of a time is UTC, as with [time.Time.UTC]. Otherwise they write
// the [localized GMT format], such as GMT-08:00, as CLDR does for zones without
// a name. So do the fields O, v, VVVV and ZZZZ, always. VV writes the name of
// the [time.Location] of a time as its zone ID, such as America/Los_Angeles.
// For [time.Local], it writes the zone that /etc/localtime links to, and for
// a fixed zone without a name, an ID by offset, such as GMT-08:00. V and VVV
// write unk and the unknown location, such as Unknown Location in English,
// as ICU does for zones it doesn't know. Importing package
// [github.com/romshark/cldr/datetime/zonenames] gives z, v and V [zone names],
// such as Pacific Standard Time, uslax and Los Angeles.
//
// [FirstDayOf], [MinDaysOf] and [IsWeekend] return the [week data] of the region
// of a tag, such as weeks from Sunday in the US. [WeekOf] numbers weeks by it,
// like [time.Time.ISOWeek]:
//
//	t := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
//	datetime.WeekOf(locale.MustParse("en-US"), t) // 2027, 1
//	datetime.WeekOf(de, t)                        // 2026, 53
//
// The [week fields] w, W and Y of formats by [Skeleton] and [Pattern] number weeks
// the same way.
//
// Based on [CLDR 49].
//
// [date and time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns
// [skeleton]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
// [pattern]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Field_Symbol_Table
// [default numbering system]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Default_Numbering_System
// [ca]: https://www.unicode.org/reports/tr35/#Unicode_Calendar_Identifier
// [hc]: https://www.unicode.org/reports/tr35/#UnicodeHourCycleIdentifier
// [nu]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
// [rg]: https://www.unicode.org/reports/tr35/#RegionOverride
// [calendars that regions prefer]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Preference_Data
// [Fractions of seconds]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-second
// [zone fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-zone
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [zone names]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Names
// [week data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data
// [week fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-week
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/by_type/date_&_time.gregorian.html
package datetime
