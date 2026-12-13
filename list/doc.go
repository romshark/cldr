// Package list joins items into lists by the [list patterns] of locales
// from [CLDR 49], such as A, B, and C in English and A, B und C in German:
//
//	en := locale.MustParse("en")
//	list.And(en, list.Wide).Format("Anna", "Ben", "Carl") // Anna, Ben, and Carl
//	list.Or(en, list.Wide).Format("tea", "coffee")        // tea or coffee
//	list.Unit(en, list.Short).Format("5 ft", "11 in")     // 5 ft, 11 in
//
// As in ICU, Spanish y and o become e and u before /i/ and /o/ sounds,
// as in Pedro e Inés and siete u ocho, and Hebrew ו takes a hyphen before items
// that don't start with a Hebrew letter.
//
// Tags without lists of their own inherit those of their [locale.Tag.Parent].
// The parent of zh-HK is zh, so it joins with 和. Use zh-Hant-HK for 及.
//
// The package takes about 17 KB of a binary.
//
// [list patterns]: https://www.unicode.org/reports/tr35/tr35-general.html#ListPatterns
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package list
