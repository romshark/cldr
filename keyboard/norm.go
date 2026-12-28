package keyboard

import (
	"cmp"
	"slices"
)

// Hangul syllables decompose algorithmically.
const (
	hangulBase  = 0xac00
	hangulCount = 11172
	jamoLBase   = 0x1100
	jamoLCount  = 19
	jamoVBase   = 0x1161
	jamoVCount  = 21
	jamoTBase   = 0x11a7
	jamoTCount  = 28
	jamoNCount  = jamoVCount * jamoTCount
)

// ccc returns the canonical combining class of c.
func ccc(c rune) uint8 {
	if c < 0x300 || c > maxRune {
		return 0
	}
	i, _ := slices.BinarySearch(cccRuns[:], uint32(c)<<8|0xff)
	return uint8(cccRuns[i-1])
}

// decompose appends the full canonical decomposition of c to b.
func decompose(b []rune, c rune) []rune {
	if c < 0xc0 {
		return append(b, c)
	}
	if c >= hangulBase && c < hangulBase+hangulCount {
		c -= hangulBase
		b = append(b, jamoLBase+c/jamoNCount, jamoVBase+c%jamoNCount/jamoTCount)
		if t := c % jamoTCount; t != 0 {
			b = append(b, jamoTBase+t)
		}
		return b
	}
	i, found := slices.BinarySearch(decompositions[:], uint64(c)<<42)
	if !found && (i == len(decompositions) || rune(decompositions[i]>>42) != c) {
		return append(b, c)
	}
	d := decompositions[i]
	b = decompose(b, rune(d>>21&maxRune21))
	if second := rune(d & maxRune21); second != 0 {
		b = decompose(b, second)
	}
	return b
}

const maxRune21 = 1<<21 - 1

// compose returns the primary composite of a starter and c, if any.
func compose(starter, c rune) (rune, bool) {
	if l := starter - jamoLBase; 0 <= l && l < jamoLCount {
		if v := c - jamoVBase; 0 <= v && v < jamoVCount {
			return hangulBase + (l*jamoVCount+v)*jamoTCount, true
		}
		return 0, false
	}
	if s := starter - hangulBase; 0 <= s && s < hangulCount && s%jamoTCount == 0 {
		if t := c - jamoTBase; 0 < t && t < jamoTCount {
			return starter + t, true
		}
		return 0, false
	}
	pair := uint64(starter)<<21 | uint64(c)
	i, found := slices.BinarySearchFunc(composites[:], pair,
		func(i uint16, pair uint64) int {
			return cmp.Compare(decompositions[i]&(1<<42-1), pair)
		})
	if !found {
		return 0, false
	}
	return rune(decompositions[composites[i]] >> 42), true
}

// normalizer normalizes elements to NFD, keeping each marker before the code
// point after it, as the [marker algorithm] does.
//
// [marker algorithm]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#marker-algorithm-overview
type normalizer struct {
	decomposed []rune
	units      []unit
}

// unit is a code point with the markers before it, decomposed[start:end].
type unit struct {
	start, end int32
	ccc        uint8
}

// normalize returns b with its elements from start in NFD.
// Those before start must be in NFD.
func (n *normalizer) normalize(b []rune, start int) []rune {
	// Start at the last starter before start, as code points from start
	// may sort before the non-starters after it.
	for start > 0 {
		start--
		if c := b[start]; c <= maxRune && ccc(c) == 0 {
			break
		}
	}
	d := n.decomposed[:0]
	for _, c := range b[start:] {
		if c > maxRune {
			d = append(d, c)
		} else {
			d = decompose(d, c)
		}
	}
	units := n.units[:0]
	unitStart := 0
	sorted := true
	for i, c := range d {
		if c > maxRune {
			continue
		}
		u := unit{int32(unitStart), int32(i + 1), ccc(c)}
		if k := len(units); k > 0 && u.ccc != 0 && units[k-1].ccc > u.ccc {
			sorted = false
		}
		units = append(units, u)
		unitStart = i + 1
	}
	n.decomposed, n.units = d, units
	b = b[:start]
	if sorted {
		return append(b, d...)
	}
	// Sort the runs of non-starters by combining class, keeping the order of equal ones.
	byCCC := func(a, b unit) int { return cmp.Compare(a.ccc, b.ccc) }
	runStart := 0
	for i := 0; i <= len(units); i++ {
		if i < len(units) && units[i].ccc != 0 {
			continue
		}
		slices.SortStableFunc(units[runStart:i], byCCC)
		runStart = i + 1
	}
	for _, u := range units {
		b = append(b, d[u.start:u.end]...)
	}
	return append(b, d[unitStart:]...)
}

// appendNFC appends the code points of the elements b, which are in NFD,
// to dst in NFC, without markers.
func appendNFC(dst []rune, b []rune) []rune {
	starter := -1
	var last uint8 // The combining class of the last code point after starter.
	for _, c := range b {
		if c > maxRune {
			continue
		}
		cc := ccc(c)
		if starter >= 0 && (len(dst)-1 == starter || last != 0 && last < cc) {
			if comp, ok := compose(dst[starter], c); ok {
				dst[starter] = comp
				continue
			}
		}
		if cc == 0 {
			starter = len(dst)
		}
		last = cc
		dst = append(dst, c)
	}
	return dst
}
