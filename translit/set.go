package translit

import "slices"

// ether is the code point that stands for the start or end of the context in
// a set, as $ does in [a$].
const ether = 0xFFFF

// uset is a set of code points and strings, as ICU's UnicodeSet.
type uset struct {
	latin1 [4]uint64 // The code points below 0x100.
	ranges []rune    // Inclusive ranges from 0x100.
	// strs holds the strings of two or more code points.
	strs [][]rune
}

// newSet returns the set of the inclusive ranges r and the strings strs.
func newSet(r []rune, strs [][]rune) *uset {
	s := &uset{strs: strs}
	for i := 0; i < len(r); i += 2 {
		lo, hi := r[i], r[i+1]
		for c := lo; c <= min(hi, 0xFF); c++ {
			s.latin1[c>>6] |= 1 << (c & 63)
		}
		if hi >= 0x100 {
			s.ranges = append(s.ranges, max(lo, 0x100), hi)
		}
	}
	return s
}

func (s *uset) contains(c rune) bool {
	if c < 0x100 {
		return s.latin1[c>>6]&(1<<(c&63)) != 0
	}
	return inRanges(s.ranges, c)
}

// matchForward matches s at *off in t, before limit, as ICU's
// UnicodeSet::matches: the longest string, or else a code point.
func (s *uset) matchForward(t *text, off *int, limit int) bool {
	i := *off
	if i == limit {
		return s.contains(ether)
	}
	if len(s.strs) > 0 {
		longest := 0
		for _, str := range s.strs {
			n := len(str)
			if n <= longest || i+n > limit {
				continue
			}
			j := 0
			for j < n && t.at(i+j) == str[j] {
				j++
			}
			if j == n {
				longest = n
			}
		}
		if longest > 0 {
			*off = i + longest
			return true
		}
	}
	if s.contains(t.at(i)) {
		*off = i + 1
		return true
	}
	return false
}

// matchBackward matches s at the code point *off in t, after limit,
// moving *off back, as ICU's UnicodeSet::matches in reverse.
func (s *uset) matchBackward(t *text, off *int, limit int) bool {
	i := *off
	if i == limit {
		return s.contains(ether)
	}
	if len(s.strs) > 0 {
		longest := 0
		for _, str := range s.strs {
			n := len(str)
			if n <= longest || i-n < limit {
				continue
			}
			j := 0
			for j < n && t.at(i-j) == str[n-1-j] {
				j++
			}
			if j == n {
				longest = n
			}
		}
		if longest > 0 {
			*off = i - longest
			return true
		}
	}
	if s.contains(t.at(i)) {
		*off = i - 1
		return true
	}
	return false
}

// toRanges returns the inclusive ranges of the code points of s.
func (s *uset) toRanges() []rune {
	var r []rune
	for c := range rune(0x100) {
		if !s.contains(c) {
			continue
		}
		if n := len(r); n > 0 && r[n-1] == c-1 {
			r[n-1] = c
		} else {
			r = append(r, c, c)
		}
	}
	for i := 0; i < len(s.ranges); i += 2 {
		if n := len(r); n > 0 && r[n-1] == s.ranges[i]-1 {
			r[n-1] = s.ranges[i+1]
		} else {
			r = append(r, s.ranges[i], s.ranges[i+1])
		}
	}
	return slices.Clip(r)
}
