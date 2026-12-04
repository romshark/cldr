package locale

import (
	"slices"
	"strings"
)

// ParseAcceptLanguage returns the tags of an HTTP [Accept-Language] header
// by descending weight, such as for [Matcher.Match]:
//
//	locale.ParseAcceptLanguage("fr-CH, fr;q=0.9, en;q=0.8, *;q=0.5") // fr-CH, fr, en
//
// It skips the wildcard *, which the default of a [Matcher] covers,
// the entries of weight 0, which aren't acceptable, and ill-formed entries.
//
// [Accept-Language]: https://www.rfc-editor.org/rfc/rfc9110#field.accept-language
func ParseAcceptLanguage(s string) []Tag {
	var buf [16]Tag
	tags := AppendAcceptLanguage(buf[:0], s)
	if len(tags) == 0 {
		return nil
	}
	// Copying the tags allocates them once, and only as many as there are.
	return append(make([]Tag, 0, len(tags)), tags...)
}

// AppendAcceptLanguage is like [ParseAcceptLanguage], but appends the tags to tags.
// It doesn't allocate if tags has room for them and s has at most 16 entries.
func AppendAcceptLanguage(tags []Tag, s string) []Tag {
	start := len(tags)
	var keysBuf [16]uint64
	keys := keysBuf[:0]
	sorted := true
	for s != "" {
		var entry string
		entry, s, _ = cut(s, ',')
		r, param, hasWeight := cut(entry, ';')
		q := 1000
		if hasWeight {
			var ok bool
			if q, ok = weight(trimSpace(param)); !ok {
				continue
			}
		}
		r = trimSpace(r)
		if q == 0 || r == "*" {
			continue
		}
		var t Tag
		if err := parse(&t, r); !err.IsZero() {
			continue
		}
		// A key sorts by descending weight, then by position.
		k := uint64(1000-q)<<54 | uint64(len(keys))
		sorted = sorted && (len(keys) == 0 || keys[len(keys)-1] < k)
		keys = append(keys, k)
		tags = append(tags, t)
	}
	// Browsers send the entries by descending weight.
	if sorted {
		return tags
	}
	slices.Sort(keys)
	var parsedBuf [16]Tag
	parsed := append(parsedBuf[:0], tags[start:]...)
	for i, k := range keys {
		tags[start+i] = parsed[k&(1<<54-1)]
	}
	return tags
}

// cut is like [strings.Cut] with a separator of one byte, which it finds faster.
func cut(s string, sep byte) (before, after string, found bool) {
	if i := strings.IndexByte(s, sep); i >= 0 {
		return s[:i], s[i+1:], true
	}
	return s, "", false
}

// trimSpace returns s without leading and trailing spaces and tabs,
// which HTTP calls optional whitespace.
func trimSpace(s string) string {
	for s != "" && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for s != "" && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// weight returns the weight of the parameter "q=" qvalue, such as q=0.5,
// in thousandths, and reports whether param is such a parameter.
func weight(param string) (int, bool) {
	if len(param) < 3 || param[0] != 'q' && param[0] != 'Q' || param[1] != '=' {
		return 0, false
	}
	// qvalue = ( "0" [ "." 0*3DIGIT ] ) / ( "1" [ "." 0*3("0") ] )
	v := param[2:]
	if v[0] != '0' && v[0] != '1' || len(v) > 1 && v[1] != '.' || len(v) > 5 {
		return 0, false
	}
	q := int(v[0]-'0') * 1000
	for i, scale := 2, 100; i < len(v); i, scale = i+1, scale/10 {
		if !isDigit(v[i : i+1]) {
			return 0, false
		}
		q += int(v[i]-'0') * scale
	}
	return q, q <= 1000
}
