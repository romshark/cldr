// Package title titlecases the first letter of text as ICU does
// for the capitalization contexts of package casing.
//
// As in ICU, it titlecases a lowercase letter by the full mappings of Unicode,
// such as ß to Ss and ﬁ to Fi, and by the rules of tr, az, nl and hy, such as
// ij to IJ in nl. Letters and case pairs that Unicode 18 added stay as they are,
// as package unicode has Unicode 17.
//
// ICU titlecases the first letter of each sentence, which the text of CLDR
// never has more than one of.
package title

import (
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// Rules are the case mappings of a language that differ from the default ones.
type Rules uint8

const (
	Default  Rules = iota
	Turkic         // tr and az, where i titlecases to İ.
	Dutch          // nl, where ij titlecases to IJ.
	Armenian       // hy, where և titlecases to Եվ instead of Եւ.
)

// RulesOf returns the rules of the language of tag, such as tr-CY,
// in the canonical form of package locale.
func RulesOf[S string | []byte](tag S) Rules {
	lang := tag
	for i := range len(tag) {
		if tag[i] == '-' {
			lang = tag[:i]
			break
		}
	}
	switch string(lang) {
	case "tr", "az":
		return Turkic
	case "nl":
		return Dutch
	case "hy":
		return Armenian
	}
	return Default
}

// String returns s with its first letter titlecased if it is lowercase.
func String(s string, r Rules) string {
	c, n := utf8.DecodeRuneInString(s)
	if !unicode.IsLower(c) {
		return s
	}
	t := mapping(make([]byte, 0, len(s)+utf8.UTFMax), c, r)
	rest := s[n:]
	if j := dutchJ(rest, c, r); j >= 0 {
		t = append(append(append(t, rest[:j]...), 'J'), rest[j+1:]...)
	} else {
		t = append(t, rest...)
	}
	// As strings.Builder does, so that t is allocated once.
	return unsafe.String(unsafe.SliceData(t), len(t))
}

// Bytes titlecases the first letter of b[start:] if it is lowercase,
// and returns the extended buffer.
func Bytes(b []byte, start int, r Rules) []byte {
	c, n := utf8.DecodeRune(b[start:])
	if !unicode.IsLower(c) {
		return b
	}
	if rest := b[start+n:]; len(rest) > 0 {
		if j := dutchJ(unsafe.String(&rest[0], len(rest)), c, r); j >= 0 {
			rest[j] = 'J'
		}
	}
	var buf [8]byte
	m := mapping(buf[:0], c, r)
	end := len(b) + len(m) - n
	if end > len(b) {
		b = append(b, m[:end-len(b)]...)
	}
	copy(b[start+len(m):], b[start+n:])
	copy(b[start:], m)
	return b[:end]
}

// mapping appends the titlecase of the lowercase letter c in r to dst.
func mapping(dst []byte, c rune, r Rules) []byte {
	switch {
	case c == 'i' && r == Turkic:
		return append(dst, "\u0130"...) // İ
	case c < utf8.RuneSelf:
		return append(dst, byte(c)-'a'+'A')
	case c == '\u0587' && r == Armenian: // և
		return append(dst, "\u0535\u057E"...) // Եվ
	}
	if s := full(c); s != "" {
		return append(dst, s...)
	}
	return utf8.AppendRune(dst, unicode.ToTitle(c))
}

// dutchJ returns the index in rest of the j that r titlecases after the first
// letter c, the rest of the text, or -1 if none. As in ICU, nl titlecases
// ij to IJ, and í, or i and an acute, followed by j and an acute, to ÍJ́,
// unless a combining mark follows.
func dutchJ(rest string, c rune, r Rules) int {
	const acute = "\u0301"
	if r != Dutch || c != 'i' && c != 'í' {
		return -1
	}
	i, accented := 0, c == 'í'
	if c == 'i' && strings.HasPrefix(rest, acute) {
		i, accented = len(acute), true
	}
	if i == len(rest) || rest[i] != 'j' {
		return -1
	}
	j := i
	i++
	if accented {
		if !strings.HasPrefix(rest[i:], acute) {
			return -1
		}
		i += len(acute)
	}
	m, _ := utf8.DecodeRuneInString(rest[i:])
	if i < len(rest) && unicode.Is(unicode.M, m) {
		return -1
	}
	return j
}

// full returns the titlecase of c in the full mappings of [SpecialCasing.txt]
// where it differs from the simple one, or "" if it doesn't.
//
// [SpecialCasing.txt]: https://www.unicode.org/Public/UCD/latest/ucd/SpecialCasing.txt
func full(c rune) string {
	switch c {
	case '\u00DF': // ß
		return "Ss"
	case '\u0149': // ŉ
		return "\u02BCN"
	case '\u01F0': // ǰ
		return "J\u030C"
	case '\u0390', '\u1FD3': // ΐ
		return "\u0399\u0308\u0301"
	case '\u03B0', '\u1FE3': // ΰ
		return "\u03A5\u0308\u0301"
	case '\u0587': // և
		return "\u0535\u0582"
	case '\u1E96': // ẖ
		return "H\u0331"
	case '\u1E97': // ẗ
		return "T\u0308"
	case '\u1E98': // ẘ
		return "W\u030A"
	case '\u1E99': // ẙ
		return "Y\u030A"
	case '\u1E9A': // ẚ
		return "A\u02BE"
	case '\u1F50': // ὐ
		return "\u03A5\u0313"
	case '\u1F52': // ὒ
		return "\u03A5\u0313\u0300"
	case '\u1F54': // ὔ
		return "\u03A5\u0313\u0301"
	case '\u1F56': // ὖ
		return "\u03A5\u0313\u0342"
	case '\u1FB2': // ᾲ
		return "\u1FBA\u0345"
	case '\u1FB4': // ᾴ
		return "\u0386\u0345"
	case '\u1FB6': // ᾶ
		return "\u0391\u0342"
	case '\u1FB7': // ᾷ
		return "\u0391\u0342\u0345"
	case '\u1FC2': // ῂ
		return "\u1FCA\u0345"
	case '\u1FC4': // ῄ
		return "\u0389\u0345"
	case '\u1FC6': // ῆ
		return "\u0397\u0342"
	case '\u1FC7': // ῇ
		return "\u0397\u0342\u0345"
	case '\u1FD2': // ῒ
		return "\u0399\u0308\u0300"
	case '\u1FD6': // ῖ
		return "\u0399\u0342"
	case '\u1FD7': // ῗ
		return "\u0399\u0308\u0342"
	case '\u1FE2': // ῢ
		return "\u03A5\u0308\u0300"
	case '\u1FE4': // ῤ
		return "\u03A1\u0313"
	case '\u1FE6': // ῦ
		return "\u03A5\u0342"
	case '\u1FE7': // ῧ
		return "\u03A5\u0308\u0342"
	case '\u1FF2': // ῲ
		return "\u1FFA\u0345"
	case '\u1FF4': // ῴ
		return "\u038F\u0345"
	case '\u1FF6': // ῶ
		return "\u03A9\u0342"
	case '\u1FF7': // ῷ
		return "\u03A9\u0342\u0345"
	case '\uFB00': // ﬀ
		return "Ff"
	case '\uFB01': // ﬁ
		return "Fi"
	case '\uFB02': // ﬂ
		return "Fl"
	case '\uFB03': // ﬃ
		return "Ffi"
	case '\uFB04': // ﬄ
		return "Ffl"
	case '\uFB05', '\uFB06': // ﬅ ﬆ
		return "St"
	case '\uFB13': // ﬓ
		return "\u0544\u0576"
	case '\uFB14': // ﬔ
		return "\u0544\u0565"
	case '\uFB15': // ﬕ
		return "\u0544\u056B"
	case '\uFB16': // ﬖ
		return "\u054E\u0576"
	case '\uFB17': // ﬗ
		return "\u0544\u056D"
	}
	return ""
}
