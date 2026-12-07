// Package zonehook lets package datetime/zonenames add zone names
// to the formats of package datetime.
package zonehook

import "time"

// Name returns the name of the zone of t for the field c, z or v, of length n,
// in the locale at index id in localeIDs of package datetime. region codes
// the region of the tag with [Region], or is 0 if it has none. So that Name
// needn't allocate, the name is pattern with {0} and {1} replaced by a0 and a1.
// pattern is "" if the zone has no name.
//
// Package datetime/zonenames sets Name.
var Name func(id, region uint16, t time.Time, c byte, n int) (pattern, a0, a1 string)

// Region returns a number from 1 to 1999 for the region r, two letters such
// as DE or three digits such as 419, or 0 if r is neither.
func Region(r string) uint16 {
	switch {
	case len(r) == 2 && isUpper(r[0]) && isUpper(r[1]):
		return uint16(r[0]-'A')*26 + uint16(r[1]-'A') + 1
	case len(r) == 3 && isDigit(r[0]) && isDigit(r[1]) && isDigit(r[2]):
		return 1000 + uint16(r[0]-'0')*100 + uint16(r[1]-'0')*10 + uint16(r[2]-'0')
	}
	return 0
}

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }
func isDigit(c byte) bool { return '0' <= c && c <= '9' }
