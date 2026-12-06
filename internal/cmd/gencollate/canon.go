package main

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/collation"
)

// canon holds the data of canonical closure that Normalizer2Impl derives in
// makeCanonIterDataFromNorm16.
type canon struct {
	// composites maps starters to the primary composites that start with
	// them and another code point.
	composites map[rune][]rune
	// startSets maps code points to the code points with a decomposition
	// that starts with them and isn't a primary composite.
	startSets map[rune][]rune
	// notSegmentStarters holds the code points that can't start a segment
	// of CanonicalIterator: those with a combining class, those that combine
	// with a code point before them and those that follow the first code
	// point of a decomposition that isn't a primary composite.
	notSegmentStarters map[rune]bool
}

// The limits of CanonicalIterator and addOnlyClosure.
const (
	permuteDepthLimit = 8
	equivalentsLimit  = 4096
	closureLimit      = 2400
)

var errTooManyEquivalents = errors.New("too many canonically equivalent strings")

func (n *norm) initCanon() {
	c := &n.canon
	c.composites = make(map[rune][]rune)
	c.startSets = make(map[rune][]rune)
	c.notSegmentStarters = make(map[rune]bool)
	primary := make(map[rune]bool)
	for pair, comp := range n.compose {
		c.composites[pair[0]] = append(c.composites[pair[0]], comp)
		primary[comp] = true
		if _, ok := n.decomp[pair[1]]; !ok {
			c.notSegmentStarters[pair[1]] = true
		}
	}
	// Jamo V and T combine with the syllables before them.
	for i := range rune(collation.JamoVCount) {
		c.notSegmentStarters[collation.JamoVBase+i] = true
	}
	for i := rune(1); i < collation.JamoTCount; i++ {
		c.notSegmentStarters[collation.JamoTBase+i] = true
	}
	for r, cc := range n.ccc {
		if cc != 0 {
			c.notSegmentStarters[r] = true
		}
	}
	for r, d := range n.decomp {
		if primary[r] {
			continue
		}
		first, size := utf8.DecodeRuneInString(d)
		c.startSets[first] = append(c.startSets[first], r)
		for _, r2 := range d[size:] {
			c.notSegmentStarters[r2] = true
		}
	}
	for _, m := range []map[rune][]rune{c.composites, c.startSets} {
		for _, list := range m {
			slices.Sort(list)
		}
	}
}

func (n *norm) isCanonSegmentStarter(c rune) bool { return !n.notSegmentStarters[c] }

// isInert reports whether c has neither a decomposition nor a combining
// class.
func (n *norm) isInert(c rune) bool {
	_, ok := n.decomp[c]
	return !ok && n.ccc[c] == 0 && (c < collation.HangulBase || c > collation.HangulEnd)
}

// canonStartSet returns the code points with a decomposition that starts
// with c, sorted, as getCanonStartSet does.
func (n *norm) canonStartSet(c rune) []rune {
	set := slices.Clone(n.startSets[c])
	if _, ok := n.decomp[c]; !ok {
		if isJamoL(c) {
			s := collation.HangulBase + (c-collation.JamoLBase)*collation.JamoVTCount
			for i := range rune(collation.JamoVTCount) {
				set = append(set, s+i)
			}
		} else {
			set = n.appendComposites(set, c)
		}
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// appendComposites appends the primary composites of c, and of those, to set.
func (n *norm) appendComposites(set []rune, c rune) []rune {
	for _, comp := range n.composites[c] {
		set = n.appendComposites(set, comp)
		set = append(set, comp)
	}
	return set
}

// canonicalEquivalents returns the strings that are canonically equivalent
// to s, as CanonicalIterator does, sorted within each segment.
func (n *norm) canonicalEquivalents(s string) ([]string, error) {
	source := []rune(n.nfd(s))
	if len(source) == 0 {
		return []string{""}, nil
	}
	// Split source into segments that start with segment starters.
	var segments []string
	start := 0
	for i := 1; i < len(source); i++ {
		if n.isCanonSegmentStarter(source[i]) {
			segments = append(segments, string(source[start:i]))
			start = i
		}
	}
	segments = append(segments, string(source[start:]))
	pieces := make([][]string, len(segments))
	total := 1
	for i, seg := range segments {
		eq, err := n.equivalents(seg)
		if err != nil {
			return nil, err
		}
		pieces[i] = eq
		if total *= len(eq); total > closureLimit {
			return nil, errTooManyEquivalents
		}
	}
	// The product of the pieces, with the last varying fastest.
	results := []string{""}
	for _, piece := range pieces {
		next := make([]string, 0, len(results)*len(piece))
		for _, r := range results {
			for _, p := range piece {
				next = append(next, r+p)
			}
		}
		results = next
	}
	return results, nil
}

// equivalents returns the strings that are canonically equivalent to
// segment, as getEquivalents does.
func (n *norm) equivalents(segment string) ([]string, error) {
	basic := make(map[string]bool)
	if err := n.equivalents2(basic, segment); err != nil {
		return nil, err
	}
	result := make(map[string]bool)
	for item := range basic {
		perms := make(map[string]bool)
		if err := n.permute(perms, item, 0); err != nil {
			return nil, err
		}
		for possible := range perms {
			if n.nfd(possible) == segment {
				result[possible] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(result)), nil
}

// permute adds the permutations of s to result, keeping code points
// without a combining class after the first in place.
func (n *norm) permute(result map[string]bool, s string, depth int) error {
	if depth > permuteDepthLimit {
		return errTooManyEquivalents
	}
	if utf8.RuneCountInString(s) <= 1 {
		result[s] = true
		return nil
	}
	for i, c := range s {
		if i != 0 && n.ccc[c] == 0 {
			continue
		}
		sub := make(map[string]bool)
		size := utf8.RuneLen(c)
		if err := n.permute(sub, s[:i]+s[i+size:], depth+1); err != nil {
			return err
		}
		for r := range sub {
			result[string(c)+r] = true
		}
	}
	return nil
}

// equivalents2 adds segment and the strings that compose some of its code
// points to result, as getEquivalents2 does.
func (n *norm) equivalents2(result map[string]bool, segment string) error {
	result[segment] = true
	for i, c := range segment {
		for _, c2 := range n.canonStartSet(c) {
			remainder, ok, err := n.extract(c2, segment, i)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			prefix := segment[:i] + string(c2)
			for item := range remainder {
				result[prefix+item] = true
			}
			if len(result) > equivalentsLimit {
				return errTooManyEquivalents
			}
		}
	}
	return nil
}

// extract returns the equivalents of the rest of segment after the
// decomposition of comp at segmentPos, if segment holds it there.
func (n *norm) extract(
	comp rune, segment string, segmentPos int,
) (map[string]bool, bool, error) {
	decomp := []rune(n.nfd(string(comp)))
	var temp strings.Builder
	temp.WriteRune(comp)
	inputLen := temp.Len()
	j := 0
	ok := false
	for i := segmentPos; i < len(segment); {
		c, size := utf8.DecodeRuneInString(segment[i:])
		i += size
		if c != decomp[j] {
			temp.WriteRune(c)
			continue
		}
		if j++; j == len(decomp) {
			temp.WriteString(segment[i:])
			ok = true
			break
		}
	}
	if !ok {
		return nil, false, nil
	}
	if temp.Len() == inputLen {
		return map[string]bool{"": true}, true, nil
	}
	if n.nfd(temp.String()) != segment[segmentPos:] {
		return nil, false, nil
	}
	result := make(map[string]bool)
	if err := n.equivalents2(result, temp.String()[inputLen:]); err != nil {
		return nil, false, err
	}
	return result, true, nil
}
