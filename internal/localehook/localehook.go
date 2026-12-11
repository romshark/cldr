// Package localehook lets the packages of locale data look up a tag of package
// locale by its language, script and region, packed in a uint64.
package localehook

import "unsafe"

// The bits of each subtag in a packed tag. A subtag takes a slot of 5 bits
// per character, from the highest, with the last 5 bits of the character:
// 1 to 26 for a letter in either case, and 16 to 25 for a digit.
// Slots past the end of a subtag are 0, so a missing subtag is 0,
// and a region of 2 letters and one of 3 digits pack apart.
const (
	Language uint64 = (1<<15 - 1) << 35
	Script   uint64 = (1<<20 - 1) << 15
	Region   uint64 = 1<<15 - 1
	// LongLanguage marks a language that doesn't pack, whose slots are 0.
	LongLanguage uint64 = 1 << 50
)

// Pack returns the language, script and region of the locale.Tag that t points to,
// packed, and reports whether they fit, which they don't if the language has
// more than 3 letters or is one of 3 that CLDR doesn't list.
// A locale.Tag starts with them, as package locale tests. t can't be a *locale.Tag,
// since package locale imports this one.
func Pack(t unsafe.Pointer) (uint64, bool) {
	k := *(*uint64)(t)
	return k, k&LongLanguage == 0
}
