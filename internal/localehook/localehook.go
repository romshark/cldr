// Package localehook lets the packages of locale data look up a tag of package
// locale by its language, script and region, packed in a uint64.
package localehook

// The bits of each subtag in a packed tag. A subtag takes a slot of 5 bits
// per character, from the highest, with the last 5 bits of the character:
// 1 to 26 for a letter in either case, and 16 to 25 for a digit.
// Slots past the end of a subtag are 0, so a missing subtag is 0,
// and a region of 2 letters and one of 3 digits pack apart.
const (
	Language uint64 = (1<<15 - 1) << 35
	Script   uint64 = (1<<20 - 1) << 15
	Region   uint64 = 1<<15 - 1
)

// Pack is the func(locale.Tag) (uint64, bool) that package locale sets.
// It returns the language, script and region of a tag packed, and reports
// whether they fit, which they don't if the language has more than 3 letters.
// Its type can't name locale.Tag, since package locale imports this one.
var Pack any
