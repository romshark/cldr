package collation

import "unicode/utf8"

// decodeRune is [utf8.DecodeRuneInString], except that it decodes each
// maximal subpart of an ill-formed sequence as one U+FFFD, as ICU does.
func decodeRune(s string) (rune, int) {
	// Decode most of the BMP without a call.
	if len(s) >= 3 && s[0]&0xf0 == 0xe0 && s[1]&0xc0 == 0x80 && s[2]&0xc0 == 0x80 {
		c := rune(s[0]&0xf)<<12 | rune(s[1]&0x3f)<<6 | rune(s[2]&0x3f)
		if c >= 0x800 && (c < 0xd800 || c > 0xdfff) {
			return c, 3
		}
	} else if len(s) >= 2 && s[0]&0xe0 == 0xc0 && s[1]&0xc0 == 0x80 && s[0] >= 0xc2 {
		return rune(s[0]&0x1f)<<6 | rune(s[1]&0x3f), 2
	}
	c, n := utf8.DecodeRuneInString(s)
	if n != 1 || c != utf8.RuneError {
		return c, n
	}
	// The second byte of a well-formed sequence has
	// a narrower range after E0, ED, F0 and F4.
	need, lo, hi := 0, byte(0x80), byte(0xbf)
	switch b := s[0]; {
	case 0xc2 <= b && b <= 0xdf:
		need = 1
	case b == 0xe0:
		need, lo = 2, 0xa0
	case b == 0xed:
		need, hi = 2, 0x9f
	case 0xe1 <= b && b <= 0xef:
		need = 2
	case b == 0xf0:
		need, lo = 3, 0x90
	case b == 0xf4:
		need, hi = 3, 0x8f
	case 0xf1 <= b && b <= 0xf3:
		need = 3
	}
	for n <= need && n < len(s) && lo <= s[n] && s[n] <= hi {
		lo, hi = 0x80, 0xbf
		n++
	}
	return utf8.RuneError, n
}

// decodeLastRune is [utf8.DecodeLastRuneInString],
// with the ill-formed sequences of [decodeRune].
func decodeLastRune(s string) (rune, int) {
	end := len(s)
	if end == 0 {
		return utf8.RuneError, 0
	}
	if s[end-1] < utf8.RuneSelf {
		return rune(s[end-1]), 1
	}
	start := end - 1
	for start > 0 && start > end-utf8.UTFMax && !utf8.RuneStart(s[start]) {
		start--
	}
	if c, n := decodeRune(s[start:]); start+n == end {
		return c, n
	}
	return utf8.RuneError, 1
}
