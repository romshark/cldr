// Package quote provides the [quotation marks] of locales from [CLDR 49],
// such as „ and “ in German, and ‚ and ‘ for quotations within quotations:
//
//	de := quote.MarksOf(locale.MustParse("de"))
//	de.Quote("Hallo")                                     // „Hallo“
//	de.Quote("Er sagte " + de.Alternate().Quote("Hallo")) // „Er sagte ‚Hallo‘“
//
// The marks have no spaces, though French puts a narrow no-break space inside « and ».
//
// The data takes about 10 KB of a binary.
//
// [quotation marks]: https://www.unicode.org/reports/tr35/tr35-general.html#Delimiter_Elements
// [CLDR 49]: https://cldr.unicode.org/downloads/cldr-49
package quote
