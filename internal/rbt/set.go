// Package rbt parses the rules of rule-based transliterators, as ICU's
// TransliteratorParser does, for package translit and its generator.
package rbt

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Ether is the code point that stands for the start or end of the context in
// a set, as $ does in [a$].
const Ether = 0xFFFF

// MaxRune is the largest code point.
const MaxRune = 0x10FFFF

// Set is a set of code points and strings, as ICU's UnicodeSet.
// The zero value is the empty set.
type Set struct {
	// Ranges holds the inclusive ranges of the code points, sorted and
	// separated by gaps: lo0, hi0, lo1, hi1, ...
	Ranges []rune
	// Strings holds the strings of two or more code points, sorted.
	Strings []string
}

// NewSet returns the set of the ranges lo0, hi0, lo1, hi1, ...
func NewSet(ranges ...rune) *Set {
	s := new(Set)
	for i := 0; i+1 < len(ranges); i += 2 {
		s.AddRange(ranges[i], ranges[i+1])
	}
	return s
}

// Clone returns a copy of s.
func (s *Set) Clone() *Set {
	return &Set{Ranges: slices.Clone(s.Ranges), Strings: slices.Clone(s.Strings)}
}

// Contains reports whether s contains c.
func (s *Set) Contains(c rune) bool {
	r := s.Ranges
	i, _ := slices.BinarySearch(r, c)
	// c is in a range if it is at an odd index or equals a range start.
	if i < len(r) && r[i] == c {
		return true
	}
	return i&1 == 1
}

// Add adds c to s.
func (s *Set) Add(c rune) { s.AddRange(c, c) }

// AddRange adds the code points from lo to hi to s.
func (s *Set) AddRange(lo, hi rune) {
	if lo > hi {
		return
	}
	s.Ranges = union(s.Ranges, []rune{lo, hi})
}

// AddString adds str to s, as a code point if it has one.
func (s *Set) AddString(str string) {
	if c, n := utf8.DecodeRuneInString(str); n == len(str) && n > 0 {
		s.Add(c)
		return
	}
	if i, ok := slices.BinarySearch(s.Strings, str); !ok {
		s.Strings = slices.Insert(s.Strings, i, str)
	}
}

// AddAll adds the code points and strings of o to s.
func (s *Set) AddAll(o *Set) {
	s.Ranges = union(s.Ranges, o.Ranges)
	for _, str := range o.Strings {
		s.AddString(str)
	}
}

// RetainAll removes the code points and strings that o lacks from s.
func (s *Set) RetainAll(o *Set) {
	s.Ranges = intersect(s.Ranges, o.Ranges)
	s.Strings = slices.DeleteFunc(s.Strings, func(str string) bool {
		_, ok := slices.BinarySearch(o.Strings, str)
		return !ok
	})
}

// RemoveAll removes the code points and strings of o from s.
func (s *Set) RemoveAll(o *Set) {
	s.Ranges = intersect(s.Ranges, complement(o.Ranges))
	s.Strings = slices.DeleteFunc(s.Strings, func(str string) bool {
		_, ok := slices.BinarySearch(o.Strings, str)
		return ok
	})
}

// Complement replaces the code points of s with those it lacks, and removes
// its strings, as ICU's complement().removeAllStrings() does.
func (s *Set) Complement() {
	s.Ranges = complement(s.Ranges)
	s.Strings = nil
}

// Key returns a string that identifies the contents of s.
func (s *Set) Key() string {
	var b strings.Builder
	for _, c := range s.Ranges {
		b.WriteRune(c)
	}
	for _, str := range s.Strings {
		b.WriteByte(0)
		b.WriteString(str)
	}
	return b.String()
}

func complement(r []rune) []rune {
	out := make([]rune, 0, len(r)+2)
	next := rune(0)
	for i := 0; i < len(r); i += 2 {
		if r[i] > next {
			out = append(out, next, r[i]-1)
		}
		next = r[i+1] + 1
	}
	if next <= MaxRune {
		out = append(out, next, MaxRune)
	}
	return out
}

func union(a, b []rune) []rune {
	out := make([]rune, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		var lo, hi rune
		if j >= len(b) || (i < len(a) && a[i] <= b[j]) {
			lo, hi = a[i], a[i+1]
			i += 2
		} else {
			lo, hi = b[j], b[j+1]
			j += 2
		}
		if n := len(out); n > 0 && lo <= out[n-1]+1 {
			out[n-1] = max(out[n-1], hi)
			continue
		}
		out = append(out, lo, hi)
	}
	return out
}

func intersect(a, b []rune) []rune {
	var out []rune
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		lo, hi := max(a[i], b[j]), min(a[i+1], b[j+1])
		if lo <= hi {
			out = append(out, lo, hi)
		}
		if a[i+1] < b[j+1] {
			i += 2
		} else {
			j += 2
		}
	}
	return out
}
