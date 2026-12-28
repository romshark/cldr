// Package collate compares strings in the [collation order] of locales,
// as ICU does:
//
//	c := collate.New(locale.MustParse("sv"))
//	words := []string{"ångström", "zebra", "apple"}
//	slices.SortFunc(words, c.Compare) // apple zebra ångström
//
// [New] takes the collation of the nearest locale with one, such as de for de-CH
// and zh-Hant for zh-TW. The keyword co selects another [collation type],
// such as the phonebook order of de-u-co-phonebk, and other keywords change
// the [settings], such as the numeric order of en-u-kn.
//
// [Collator.Key] returns sort keys, which compare with [bytes.Compare] as their
// strings do, for sorting the same strings many times or in a database.
// They are the sort keys of ICU, unless a string has more than 30 combining marks
// in a row or, with the keyword kc and uppercase first, more than 13 characters
// without an uppercase letter, for which the keys of ICU contradict its comparison.
// Both read each ill-formed sequence of UTF-8 as U+FFFD, as ICU does.
//
// Based on [CLDR 49].
//
// [collation order]: https://www.unicode.org/reports/tr35/tr35-collation.html
// [collation type]: https://www.unicode.org/reports/tr35/tr35-collation.html#Collation_Types
// [settings]: https://www.unicode.org/reports/tr35/tr35-collation.html#Setting_Options
// [CLDR 49]: https://www.unicode.org/cldr/charts/49/collation/index.html
package collate
