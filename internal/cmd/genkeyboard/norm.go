package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// norm holds the canonical decompositions and combining classes of norm.txt.
type norm struct {
	ccc map[rune]uint8
	// decomp holds the canonical decomposition mapping of each code point that
	// has one, of one or two code points, without Hangul syllables.
	decomp map[rune][]rune
	// excluded holds the code points of Full_Composition_Exclusion.
	excluded map[rune]bool
}

func parseNorm(data []byte) (*norm, error) {
	n := &norm{
		ccc:      make(map[rune]uint8),
		decomp:   make(map[rune][]rune),
		excluded: make(map[rune]bool),
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Split(line, ";")
		if len(f) == 1 {
			lo, hi, _ := strings.Cut(f[0], "..")
			if hi == "" {
				hi = lo
			}
			first, err1 := strconv.ParseUint(lo, 16, 32)
			last, err2 := strconv.ParseUint(hi, 16, 32)
			if err1 != nil || err2 != nil || first > last {
				return nil, fmt.Errorf("norm.txt: %q", line)
			}
			for c := first; c <= last; c++ {
				n.excluded[rune(c)] = true
			}
			continue
		}
		if len(f) != 4 {
			return nil, fmt.Errorf("norm.txt: %q", line)
		}
		c, err := parseHex(f[0])
		if err != nil || len(c) != 1 {
			return nil, fmt.Errorf("norm.txt: %q", line)
		}
		ccc, err := strconv.ParseUint(f[1], 10, 8)
		if err != nil {
			return nil, fmt.Errorf("norm.txt: %q", line)
		}
		if ccc != 0 {
			n.ccc[c[0]] = uint8(ccc)
		}
		if f[2] != "" {
			d, err := parseHex(f[2])
			if err != nil || len(d) > 2 {
				return nil, fmt.Errorf("norm.txt: %q", line)
			}
			n.decomp[c[0]] = d
		}
	}
	if len(n.decomp) == 0 {
		return nil, errors.New("norm.txt: no decompositions")
	}
	return n, nil
}

// parseHex parses code points in hex separated by spaces, such as 0041 0300.
func parseHex(s string) ([]rune, error) {
	var r []rune
	for f := range strings.FieldsSeq(s) {
		c, err := strconv.ParseUint(f, 16, 32)
		if err != nil || c > maxRune || 0xd800 <= c && c <= 0xdfff {
			return nil, fmt.Errorf("bad code point %q", f)
		}
		r = append(r, rune(c))
	}
	return r, nil
}

const maxRune = 0x10ffff

// Hangul syllables decompose algorithmically.
const (
	hangulBase  = 0xac00
	hangulCount = 11172
	jamoLBase   = 0x1100
	jamoVBase   = 0x1161
	jamoTBase   = 0x11a7
	jamoTCount  = 28
	jamoNCount  = 21 * 28
)

// appendNFD appends the full canonical decomposition of c to b.
func (n *norm) appendNFD(b []rune, c rune) []rune {
	if c >= hangulBase && c < hangulBase+hangulCount {
		c -= hangulBase
		b = append(b, jamoLBase+c/jamoNCount, jamoVBase+c%jamoNCount/jamoTCount)
		if t := c % jamoTCount; t != 0 {
			b = append(b, jamoTBase+t)
		}
		return b
	}
	d, ok := n.decomp[c]
	if !ok {
		return append(b, c)
	}
	for _, c := range d {
		b = n.appendNFD(b, c)
	}
	return b
}

// nfd returns the elements s in NFD, where markers, which are above maxRune,
// stay before the code point that follows them, as in the
// [marker algorithm].
//
// [marker algorithm]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#marker-algorithm-overview
func (n *norm) nfd(s []rune) []rune {
	var d []rune
	for _, c := range s {
		if c > maxRune {
			d = append(d, c)
		} else {
			d = n.appendNFD(d, c)
		}
	}
	// Sort the runs of non-starters by combining class with their markers.
	type unit struct {
		elems []rune
		ccc   uint8
	}
	var units []unit
	start := 0
	for i, c := range d {
		if c <= maxRune {
			units = append(units, unit{d[start : i+1], n.ccc[c]})
			start = i + 1
		}
	}
	for i := 0; i < len(units); {
		j := i
		for j < len(units) && units[j].ccc != 0 {
			j++
		}
		slices.SortStableFunc(units[i:j], func(a, b unit) int {
			return int(a.ccc) - int(b.ccc)
		})
		i = j + 1
	}
	r := make([]rune, 0, len(d))
	for _, u := range units {
		r = append(r, u.elems...)
	}
	return append(r, d[start:]...)
}

// composites returns the primary composites, which compose from
// the two code points of their decomposition mapping.
func (n *norm) composites() []rune {
	var r []rune
	for c, d := range n.decomp {
		if len(d) == 2 && !n.excluded[c] && n.ccc[d[0]] == 0 {
			r = append(r, c)
		}
	}
	slices.Sort(r)
	return r
}
