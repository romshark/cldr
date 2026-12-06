// Package size holds programs that do the same with each library that can,
// so that BenchmarkBinarySize can compare their sizes. They support [Locales]
// and no other locale. Each folder holds the programs of one task:
//
//   - numbers writes a number as a decimal, a percentage and an amount of euros,
//     and the cardinal and ordinal plural categories of its integer part.
//   - dates writes a time in the full, long, medium and short date and time formats.
//   - names writes the name of a tag.
//   - match finds the locale that best matches an Accept-Language header.
//   - sort writes words in the collation order of a locale.
//
// For example:
//
//	go run ./size/numbers/cldr de 1234567.891
//	go run ./size/dates/go-playground de 2026-12-05T15:04:05Z
//	go run ./size/names/x-text de fr-BE
//	go run ./size/match/cldr "de-CH, en;q=0.8"
//	go run ./size/sort/x-text de "zebra Müller Mueller"
package size

// Locales are 20 common locales.
var Locales = [...]string{
	"ar", // Arabic
	"de", // German
	"en", // English
	"es", // Spanish
	"fa", // Persian
	"fr", // French
	"hi", // Hindi
	"id", // Indonesian
	"it", // Italian
	"ja", // Japanese
	"ko", // Korean
	"nl", // Dutch
	"pl", // Polish
	"pt", // Portuguese
	"ru", // Russian
	"th", // Thai
	"tr", // Turkish
	"uk", // Ukrainian
	"vi", // Vietnamese
	"zh", // Chinese
}
