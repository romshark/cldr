// Package localehook lets packages such as plural look up a locale.Tag by its language,
// script and region, packed in a uint64, and package collate check script codes.
package localehook

import "unsafe"

// The bits of each subtag in a packed tag. Each character takes a slot of 5 bits,
// the first character highest, that holds its low 5 bits, which are 1 to 26
// for a letter in either case and 16 to 25 for a digit. Empty slots are 0,
// so a missing subtag is 0 and a 2-letter region never packs like a 3-digit one.
const (
	Language uint64 = (1<<15 - 1) << 35
	Script   uint64 = (1<<20 - 1) << 15
	Region   uint64 = 1<<15 - 1
	// LongLanguage marks a language that doesn't fit, whose slots are then 0.
	LongLanguage uint64 = 1 << 50
)

// IsScript, which package locale sets, reports whether CLDR lists the script code,
// such as Latn, ignoring case.
var IsScript func(code string) bool

// Pack returns the packed language, script and region of the locale.Tag
// that t points to, and reports whether the language fits,
// which it doesn't if it has more than 3 letters or CLDR doesn't list it.
//
// A locale.Tag starts with the packed subtags, which package locale tests.
// t can't be a *locale.Tag, since package locale imports this package.
func Pack(t unsafe.Pointer) (uint64, bool) {
	k := *(*uint64)(t)
	return k, k&LongLanguage == 0
}
