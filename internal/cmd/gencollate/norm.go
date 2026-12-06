package main

import (
	"bufio"
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/collation"
)

// norm holds the canonical decompositions, combining classes and decimal
// digits of norm.txt.
type norm struct {
	ccc map[rune]uint8
	// decomp holds the full canonical decomposition of each code point that
	// has one, without Hangul syllables.
	decomp map[rune]string
	// compose maps pairs of a starter and a code point to their primary
	// composite.
	compose map[[2]rune]rune
	digits  map[rune]uint8
	canon
	*collation.Norm
}

func parseNorm(data []byte) (*norm, error) {
	n := &norm{
		ccc:     make(map[rune]uint8),
		decomp:  make(map[rune]string),
		compose: make(map[[2]rune]rune),
		digits:  make(map[rune]uint8),
	}
	single := make(map[rune][]rune)
	excluded := make(map[rune]bool)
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
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("norm.txt: %q", line)
			}
			for c := first; c <= last; c++ {
				excluded[rune(c)] = true
			}
			continue
		}
		if len(f) != 4 {
			return nil, fmt.Errorf("norm.txt: %q", line)
		}
		c, err := parseCodePoints(f[0])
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
			d, err := parseCodePoints(f[2])
			if err != nil {
				return nil, fmt.Errorf("norm.txt: %q", line)
			}
			single[c[0]] = d
		}
		if f[3] != "" {
			n.digits[c[0]] = f[3][0] - '0'
		}
	}
	var full func(c rune) []rune
	full = func(c rune) []rune {
		d, ok := single[c]
		if !ok {
			return []rune{c}
		}
		var r []rune
		for _, c := range d {
			r = append(r, full(c)...)
		}
		return r
	}
	for c, d := range single {
		n.decomp[c] = string(full(c))
		// Primary composites decompose into two code points, starting with
		// a starter.
		if len(d) == 2 && !excluded[c] && n.ccc[d[0]] == 0 {
			n.compose[[2]rune{d[0], d[1]}] = c
		}
	}
	n.Norm = n.build()
	n.initCanon()
	return n, nil
}

// build returns the tables of the runtime.
func (n *norm) build() *collation.Norm {
	r := new(collation.Norm)
	fcd := make([]uint32, 0x110000)
	for c := range fcd {
		fcd[c] = uint32(n.fcd16(rune(c)))
	}
	r.FCD = collation.Trie{All: fcd}
	r.Decomposed = slices.Sorted(func(yield func(rune) bool) {
		for c := range n.decomp {
			if !yield(c) {
				return
			}
		}
	})
	var b strings.Builder
	r.DecompIndex = make([]uint16, 0, len(r.Decomposed)+1)
	for _, c := range r.Decomposed {
		r.DecompIndex = append(r.DecompIndex, uint16(b.Len()))
		b.WriteString(n.decomp[c])
	}
	r.DecompIndex = append(r.DecompIndex, uint16(b.Len()))
	r.Decomp = b.String()
	return r
}

// fcd16 returns the lccc<<8 | tccc of c.
func (n *norm) fcd16(c rune) uint16 {
	d, ok := n.decomp[c]
	if !ok {
		if c >= collation.HangulBase && c <= collation.HangulEnd {
			return 0
		}
		cc := uint16(n.ccc[c])
		return cc<<8 | cc
	}
	first, _ := utf8.DecodeRuneInString(d)
	last, _ := utf8.DecodeLastRuneInString(d)
	return uint16(n.ccc[first])<<8 | uint16(n.ccc[last])
}

// nfd returns the canonical decomposition of s.
func (n *norm) nfd(s string) string { return string(n.AppendNFD(nil, s)) }

// parseCodePoints parses hexadecimal code points separated by spaces.
func parseCodePoints(s string) ([]rune, error) {
	var r []rune
	for f := range strings.FieldsSeq(s) {
		c, err := strconv.ParseUint(f, 16, 32)
		if err != nil || c > utf8.MaxRune {
			return nil, fmt.Errorf("code point %q", f)
		}
		r = append(r, rune(c))
	}
	return r, nil
}
