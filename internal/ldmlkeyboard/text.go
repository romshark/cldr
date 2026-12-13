package ldmlkeyboard

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxRune = 0x10ffff

// parseHex parses code points in hex separated by spaces, such as 41 300.
func parseHex(s string) ([]rune, error) {
	var r []rune
	for f := range strings.FieldsSeq(s) {
		c, err := strconv.ParseUint(f, 16, 32)
		if err != nil || len(f) > 6 || c > maxRune || 0xd800 <= c && c <= 0xdfff {
			return nil, fmt.Errorf("bad code point %q", f)
		}
		r = append(r, rune(c))
	}
	return r, nil
}

// Elements are code points and markers, and above them,
// references in replacements and classes in reorders.
const (
	markerBase = 0x110000
	toGroup    = 0x200000 // Plus a capture group, 0 to 9.
	toMap      = 0x200010 // Plus the index of a mapped set.
	classBase  = 0x200000 // Plus the index of a class.
)

// variables holds the variables of a keyboard and its markers.
type variables struct {
	strings map[string][]rune
	sets    map[string][][]rune
	usets   map[string]ranges
	markers map[string]int
}

// marker returns the element of the marker name.
// Markers take elements in the order of first use.
func (v *variables) marker(name string) (rune, error) {
	if !isNMToken(name) {
		return 0, fmt.Errorf("bad marker \\m{%s}", name)
	}
	m, ok := v.markers[name]
	if !ok {
		m = len(v.markers)
		v.markers[name] = m
	}
	return markerBase + rune(m), nil
}

func isNMToken(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '_', c == '-', c == '.', c == ':', c >= 0xc0:
		default:
			return false
		}
	}
	return true
}

func isVarID(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, c := range s {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '_':
		default:
			return false
		}
	}
	return true
}

// text returns the elements of s, an attribute value with \u{…}
// and \m{…} escapes and ${…} string variables.
func (v *variables) text(s string) ([]rune, error) {
	var r []rune
	for s != "" {
		item, rest, err := v.textItem(s)
		if err != nil {
			return nil, err
		}
		r, s = append(r, item...), rest
	}
	return r, nil
}

// textItem returns the elements of the escape, variable or character at
// the start of s, and the rest of s. Other backslashes are literal,
// as in \u0300, which keyboards use by mistake.
func (v *variables) textItem(s string) ([]rune, string, error) {
	if body, rest, ok := cutBraced(s, `\u{`); ok {
		cps, err := parseHex(body)
		if err != nil || len(cps) == 0 {
			return nil, s, fmt.Errorf("bad escape \\u{%s}", body)
		}
		return cps, rest, nil
	}
	if body, rest, ok := cutBraced(s, `\m{`); ok {
		m, err := v.marker(body)
		if err != nil {
			return nil, s, err
		}
		return []rune{m}, rest, nil
	}
	if body, rest, ok := cutBraced(s, "${"); ok {
		str, ok := v.strings[body]
		if !ok {
			return nil, s, fmt.Errorf("unknown string ${%s}", body)
		}
		return str, rest, nil
	}
	c, size := utf8.DecodeRuneInString(s)
	if c == utf8.RuneError && size == 1 {
		return nil, s, fmt.Errorf("invalid UTF-8 in %q", s)
	}
	return []rune{c}, s[size:], nil
}

// cutBraced cuts prefix, such as \u{, and the body up to the closing } from
// the start of s.
func cutBraced(s, prefix string) (body, rest string, ok bool) {
	return cutClosed(s, prefix, "}")
}

// cutBracketed cuts prefix, such as $[, and the body up to the closing ]
// from the start of s.
func cutBracketed(s, prefix string) (body, rest string, ok bool) {
	return cutClosed(s, prefix, "]")
}

func cutClosed(s, prefix, end string) (body, rest string, ok bool) {
	rest, ok = strings.CutPrefix(s, prefix)
	if !ok {
		return "", s, false
	}
	body, rest, ok = strings.Cut(rest, end)
	if !ok {
		return "", s, false
	}
	return body, rest, true
}

// set returns the items of the set value s, separated by white space.
// An item $[id] stands for the items of the set id.
func (v *variables) set(s string) ([][]rune, error) {
	var items [][]rune
	for f := range strings.FieldsSeq(s) {
		if id, ok := strings.CutPrefix(f, "$["); ok && strings.HasSuffix(id, "]") {
			set, ok := v.sets[id[:len(id)-1]]
			if !ok {
				return nil, fmt.Errorf("unknown set %s", f)
			}
			items = append(items, set...)
			continue
		}
		item, err := v.text(f)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("empty set %q", s)
	}
	return items, nil
}

// ranges holds inclusive ranges of elements, sorted and disjoint,
// as pairs of first and last. Those of UnicodeSets hold no markers.
type ranges []rune

// normalize returns r sorted and with adjacent and overlapping ranges merged.
func (r ranges) normalize() ranges {
	pairs := make([][2]rune, 0, len(r)/2)
	for i := 0; i < len(r); i += 2 {
		pairs = append(pairs, [2]rune{r[i], r[i+1]})
	}
	slices.SortFunc(pairs, func(a, b [2]rune) int { return int(a[0] - b[0]) })
	var out ranges
	for _, p := range pairs {
		if n := len(out); n > 0 && p[0] <= out[n-1]+1 {
			out[n-1] = max(out[n-1], p[1])
			continue
		}
		out = append(out, p[0], p[1])
	}
	return out
}

// complement returns the code points that r lacks.
func (r ranges) complement() ranges {
	var out ranges
	next := rune(0)
	for i := 0; i < len(r); i += 2 {
		if r[i] > next {
			out = append(out, next, r[i]-1)
		}
		next = r[i+1] + 1
	}
	if next <= maxRune {
		out = append(out, next, maxRune)
	}
	return out
}

func (r ranges) intersect(s ranges) ranges {
	var out ranges
	for i, j := 0, 0; i < len(r) && j < len(s); {
		lo, hi := max(r[i], s[j]), min(r[i+1], s[j+1])
		if lo <= hi {
			out = append(out, lo, hi)
		}
		if r[i+1] < s[j+1] {
			i += 2
		} else {
			j += 2
		}
	}
	return out
}

func (r ranges) minus(s ranges) ranges { return r.intersect(s.complement()) }

// uset parses a UnicodeSet without properties and strings, such as
// [a-z $[vowels] \u{300}-\u{36F}] or [$[range]-[G]], from the start of s.
// It returns the rest of s.
func (v *variables) uset(s string) (ranges, string, error) {
	rest, ok := strings.CutPrefix(s, "[")
	if !ok {
		return nil, s, fmt.Errorf("UnicodeSet %q doesn't start with [", s)
	}
	negate := false
	if r, ok := strings.CutPrefix(rest, "^"); ok {
		negate, rest = true, r
	}
	var set ranges
	op := byte(0) // The operator before the next set: - or &.
	combine := func(r ranges) {
		switch op {
		case '-':
			set = set.normalize().minus(r.normalize())
		case '&':
			set = set.normalize().intersect(r.normalize())
		default:
			set = append(set, r...)
		}
		op = 0
	}
	var prev rune = -1 // The last code point, which may start a range.
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		if rest == "" {
			return nil, s, fmt.Errorf("UnicodeSet %q lacks ]", s)
		}
		switch {
		case rest[0] == '{' || strings.HasPrefix(rest, `\p`) ||
			strings.HasPrefix(rest, `\P`) || strings.HasPrefix(rest, "[:"):
			return nil, s, fmt.Errorf("UnicodeSet %q has strings or properties", s)
		case rest[0] == ']':
			if op != 0 {
				return nil, s, fmt.Errorf("UnicodeSet %q ends with %c", s, op)
			}
			set = set.normalize()
			if negate {
				set = set.complement()
			}
			return set, rest[1:], nil
		case rest[0] == '[':
			sub, r, err := v.uset(rest)
			if err != nil {
				return nil, s, err
			}
			combine(sub)
			rest, prev = r, -1
			continue
		case strings.HasPrefix(rest, "$["):
			id, r, _ := strings.Cut(rest[2:], "]")
			sub, ok := v.usets[id]
			if !ok {
				return nil, s, fmt.Errorf("unknown uset $[%s]", id)
			}
			combine(sub)
			rest, prev = r, -1
			continue
		case (rest[0] == '-' || rest[0] == '&') && prev < 0:
			if op != 0 || len(set) == 0 {
				return nil, s, fmt.Errorf("UnicodeSet %q has a stray %c", s, rest[0])
			}
			op, rest = rest[0], rest[1:]
			continue
		case rest[0] == '-' && prev >= 0:
			last, r, err := usetChar(strings.TrimLeft(rest[1:], " \t\r\n"))
			if err != nil {
				return nil, s, err
			}
			if last < prev {
				return nil, s, fmt.Errorf("UnicodeSet %q has a reverse range", s)
			}
			set[len(set)-1] = last
			rest, prev = r, -1
			continue
		}
		if op != 0 {
			return nil, s, fmt.Errorf("UnicodeSet %q has %c before a character", s, op)
		}
		if body, r, ok := cutBraced(rest, `\u{`); ok {
			cps, err := parseHex(body)
			if err != nil || len(cps) == 0 {
				return nil, s, fmt.Errorf("bad escape \\u{%s}", body)
			}
			for _, c := range cps {
				set = append(set, c, c)
			}
			rest, prev = r, cps[len(cps)-1]
			continue
		}
		c, r, err := usetChar(rest)
		if err != nil {
			return nil, s, err
		}
		set = append(set, c, c)
		rest, prev = r, c
	}
}

// usetChar returns the code point at the start of s in a UnicodeSet.
func usetChar(s string) (rune, string, error) {
	if body, rest, ok := cutBraced(s, `\u{`); ok {
		cps, err := parseHex(body)
		if err != nil || len(cps) != 1 {
			return 0, s, fmt.Errorf("bad escape \\u{%s}", body)
		}
		return cps[0], rest, nil
	}
	if strings.HasPrefix(s, `\`) && len(s) > 1 {
		s = s[1:]
	}
	c, size := utf8.DecodeRuneInString(s)
	if s == "" || c == utf8.RuneError && size == 1 {
		return 0, s, fmt.Errorf("bad character at %q", s)
	}
	return c, s[size:], nil
}

// parseList returns the space-separated values of s,
// repeating the last one to fill n values.
func parseList[T any](s string, n int, parse func(string) (T, error)) ([]T, error) {
	var values []T
	for f := range strings.FieldsSeq(s) {
		v, err := parse(f)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	if len(values) > n {
		return nil, fmt.Errorf("%d values for %d elements", len(values), n)
	}
	for len(values) > 0 && len(values) < n {
		values = append(values, values[len(values)-1])
	}
	return values, nil
}

func parseWeight(s string) (int8, error) {
	v, err := strconv.ParseInt(s, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("bad weight %q", s)
	}
	return int8(v), nil
}

func parseBool(s string) (bool, error) {
	switch s {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, fmt.Errorf("bad boolean %q", s)
}
