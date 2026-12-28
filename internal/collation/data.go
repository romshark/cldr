package collation

import (
	"math"
	"slices"
	"unicode/utf8"
)

// Data holds the mappings of the root collation or a tailoring.
type Data struct {
	Trie  Trie
	CE32s []uint32
	CEs   []uint64
	// Contexts holds the prefixes and contractions, each as a default CE32
	// followed by a [ContextTrie].
	Contexts []uint32
	// Unsafe holds the code points with lccc 0 that continue contractions of
	// the data or its base, sorted.
	Unsafe []rune
	// Base is the root of a tailoring, or nil for the root.
	Base      *Data
	JamoCE32s []uint32
	// Root holds the data that tailorings share.
	*Root
	// Builder returns the CE32 of a BuilderDataTag CE32 for c,
	// or FallbackCE32. Only gencollate sets it.
	Builder func(c rune, ce32 uint32) uint32
}

// Root holds the data of the root collation that tailorings share.
type Root struct {
	Norm *Norm
	// NumericPrimary is the lead byte of numeric collation.
	NumericPrimary uint32
	// Compressible holds the compressible lead bytes of primary weights.
	Compressible [256]bool
	// ScriptStarts holds the first two bytes of the first primary weight
	// of each reordering group, after 0 and before the limit of the last.
	ScriptStarts []uint16
	// Scripts holds the codes of the scripts, such as Latn, sorted, and
	// ScriptIndexes their indexes in ScriptStarts. Scripts that share a group,
	// such as Hira and Kana, share the index. SpecialIndex holds those of
	// the special groups.
	Scripts       []string
	ScriptIndexes []uint8
	SpecialIndex  [16]uint8
}

// ScriptIndex returns the index in ScriptStarts of the script code,
// or 0 for none.
func (r *Root) ScriptIndex(code string) int {
	if i, ok := slices.BinarySearch(r.Scripts, code); ok {
		return int(r.ScriptIndexes[i])
	}
	return 0
}

// CE32 returns the CE32 of c in d, without falling back.
func (d *Data) CE32(c rune) uint32 { return d.Trie.Get(c) }

// IsUnsafeBackward reports whether c may continue a sequence that
// collates differently from its parts: whether it has lccc != 0, continues
// a contraction, or is a digit with numeric collation.
func (d *Data) IsUnsafeBackward(c rune, numeric bool) bool {
	if d.Norm.MayHaveLCCC(c) {
		return true
	}
	if numeric && d.isDigit(c) {
		return true
	}
	_, ok := slices.BinarySearch(d.Unsafe, c)
	return ok
}

func (d *Data) isDigit(c rune) bool {
	if c < 0x660 {
		return '0' <= c && c <= '9'
	}
	ce32 := d.CE32(c)
	if ce32 == FallbackCE32 {
		ce32 = d.Base.CE32(c)
	}
	return HasTag(ce32, DigitTag)
}

// FinalCE32 resolves DigitTag and U0000Tag.
func (d *Data) FinalCE32(ce32 uint32) uint32 {
	if HasTag(ce32, DigitTag) {
		return d.CE32s[Index(ce32)]
	}
	if HasTag(ce32, U0000Tag) {
		return d.CE32s[0]
	}
	return ce32
}

// CEFromOffsetCE32 returns the CE of c for an OffsetTag CE32.
func (d *Data) CEFromOffsetCE32(c rune, ce32 uint32) uint64 {
	return MakeCE(PrimaryFromOffsetData(c, d.CEs[Index(ce32)]))
}

// IsCompressiblePrimary reports whether the lead byte of p is compressible.
func (d *Data) IsCompressiblePrimary(p uint32) bool { return d.Compressible[p>>24] }

// Trie maps code points to 32-bit values in four stages, of which the BMP
// skips the first. Index[Planes+c>>16] is the number of a block of 64 entries
// in Index for c>>10&63, starting at BMP for the BMP. Those hold the numbers
// of blocks of 128 entries in Index for c>>3&127, which hold the numbers of
// blocks of 8 values in Data for c&7. Tries share the blocks.
type Trie struct {
	Index       []uint16
	Data        []uint32
	BMP, Planes int
	// All holds the value of each code point instead, as gencollate needs.
	All []uint32
}

// NewTrie returns the trie whose first stage starts at planes in index.
func NewTrie(index []uint16, data []uint32, planes int) Trie {
	return Trie{Index: index, Data: data, BMP: int(index[planes]) << 6, Planes: planes}
}

// Get returns the value of c.
func (t *Trie) Get(c rune) uint32 {
	if t.All != nil {
		return t.All[c]
	}
	var i int
	if c < 0x10000 {
		i = t.BMP + int(c>>10)
	} else {
		i = int(t.Index[t.Planes+int(c>>16)])<<6 + int(c>>10&63)
	}
	i = int(t.Index[i])<<7 + int(c>>3&127)
	return t.Data[int(t.Index[i])<<3+int(c&7)]
}

// A ContextTrie maps strings of code points, such as contraction suffixes or
// reversed prefixes, to CE32s. Each node is a count n followed by n edges,
// sorted by code point, then their n CE32s, those of the strings so far or
// NoCE32. An edge holds the code point in its low 21 bits, and the index of
// the next node relative to the first, or 0, in the others.
type ContextTrie struct {
	nodes       []uint32
	start, node int
	ce32        uint32
}

// The results of [ContextTrie.Next].
const (
	NoMatch = iota
	// NoValue matches a prefix of a string.
	NoValue
	// FinalValue matches a string that no other string extends.
	FinalValue
	// IntermediateValue matches a string that others extend.
	IntermediateValue
)

// HasValue reports whether the result r matches a string.
func HasValue(r int) bool { return r >= FinalValue }

// HasNext reports whether strings extend the match of the result r.
func HasNext(r int) bool { return r == NoValue || r == IntermediateValue }

// NewContextTrie returns the trie that starts at index i of contexts.
func NewContextTrie(contexts []uint32, i int) ContextTrie {
	return ContextTrie{nodes: contexts, start: i, node: i}
}

// Restart returns to the first node.
func (t *ContextTrie) Restart() { t.node = t.start }

// Next follows c from the current node.
func (t *ContextTrie) Next(c rune) int {
	if t.node < 0 {
		return NoMatch
	}
	n := int(t.nodes[t.node])
	edges := t.nodes[t.node+1 : t.node+1+2*n]
	lo, hi := 0, n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if rune(edges[m]&maxRune) < c {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == n || rune(edges[lo]&maxRune) != c {
		t.node = -1
		return NoMatch
	}
	t.ce32 = edges[n+lo]
	next := int(edges[lo] >> nextShift)
	if next == 0 {
		t.node = -1
	} else {
		t.node = t.start + next
	}
	switch {
	case t.ce32 == NoCE32:
		if next == 0 {
			return NoMatch
		}
		return NoValue
	case next == 0:
		return FinalValue
	}
	return IntermediateValue
}

// Value returns the CE32 of the last match.
func (t *ContextTrie) Value() uint32 { return t.ce32 }

// State returns the current node, or -1 after a mismatch,
// for [ContextTrie.Reset].
func (t *ContextTrie) State() int { return t.node }

// Reset returns to a node from [ContextTrie.State].
func (t *ContextTrie) Reset(node int) { t.node = node }

const (
	maxRune   = 1<<21 - 1
	nextShift = 21
)

// AppendContextTrie appends the trie of the strings in m to contexts,
// or returns false if the trie is too large.
func AppendContextTrie(contexts []uint32, m map[string]uint32) ([]uint32, bool) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	start := len(contexts)
	ok := true
	var add func(keys []string, depth int) int
	add = func(keys []string, depth int) int {
		// Group the keys by their code point at depth.
		type edge struct {
			c    rune
			keys []string
		}
		var edges []edge
		for _, k := range keys {
			s := k
			for range depth {
				_, n := utf8.DecodeRuneInString(s)
				s = s[n:]
			}
			if s == "" {
				continue
			}
			c, _ := utf8.DecodeRuneInString(s)
			if len(edges) == 0 || edges[len(edges)-1].c != c {
				edges = append(edges, edge{c: c})
			}
			edges[len(edges)-1].keys = append(edges[len(edges)-1].keys, k)
		}
		i := len(contexts) - start
		n := len(edges)
		contexts = append(contexts, uint32(n))
		contexts = append(contexts, make([]uint32, 2*n)...)
		for j, e := range edges {
			ce32 := uint32(NoCE32)
			rest := e.keys
			if utf8.RuneCountInString(e.keys[0]) == depth+1 {
				ce32 = m[e.keys[0]]
				rest = e.keys[1:]
			}
			next := 0
			if len(rest) > 0 {
				next = add(rest, depth+1)
			}
			if next > math.MaxUint32>>nextShift {
				ok = false
			}
			contexts[start+i+1+j] = uint32(e.c) | uint32(next)<<nextShift
			contexts[start+i+1+n+j] = ce32
		}
		return i
	}
	add(keys, 0)
	return contexts, ok
}

// ContextStrings returns the strings and CE32s of the trie that starts at
// index i of contexts, in order.
func ContextStrings(contexts []uint32, i int) (keys []string, ce32s []uint32) {
	start := i
	var walk func(i int, prefix []rune)
	walk = func(i int, prefix []rune) {
		n := int(contexts[i])
		for j := range n {
			edge := contexts[i+1+j]
			s := append(slices.Clip(prefix), rune(edge&maxRune))
			if ce32 := contexts[i+1+n+j]; ce32 != NoCE32 {
				keys = append(keys, string(s))
				ce32s = append(ce32s, ce32)
			}
			if next := int(edge >> nextShift); next != 0 {
				walk(start+next, s)
			}
		}
	}
	walk(i, nil)
	return keys, ce32s
}

// Norm holds the canonical decompositions and combining classes of Unicode.
type Norm struct {
	// FCD maps code points to their lccc<<8 | tccc: the combining class of the
	// first and last code point of their decomposition.
	FCD Trie
	// Decomp holds the decomposition of the code points in Decomposed,
	// from Decomp[DecompIndex[i]] to Decomp[DecompIndex[i+1]].
	Decomposed  []rune
	DecompIndex []uint16
	Decomp      string
}

// FCD16 returns lccc<<8 | tccc of c. Only from U+0300 can lccc be nonzero.
func (n *Norm) FCD16(c rune) uint16 {
	if c < 0xc0 {
		return 0
	}
	return uint16(n.FCD.Get(c))
}

// MayHaveLCCC reports whether lccc of c may be nonzero.
func (n *Norm) MayHaveLCCC(c rune) bool { return c >= 0x300 && n.FCD16(c) > 0xff }

// CCC returns the combining class of c, if c doesn't decompose.
func (n *Norm) CCC(c rune) uint8 { return uint8(n.FCD16(c)) }

// Decomposition returns the full canonical decomposition of c,
// or "" if c doesn't decompose.
func (n *Norm) Decomposition(c rune) string {
	if c >= HangulBase && c <= HangulEnd {
		c -= HangulBase
		t := c % JamoTCount
		c /= JamoTCount
		s := string([]rune{JamoLBase + c/JamoVCount, JamoVBase + c%JamoVCount})
		if t != 0 {
			s += string(JamoTBase + t)
		}
		return s
	}
	i, ok := slices.BinarySearch(n.Decomposed, c)
	if !ok {
		return ""
	}
	return n.Decomp[n.DecompIndex[i]:n.DecompIndex[i+1]]
}

// AppendNFD appends the canonical decomposition of s to b.
func (n *Norm) AppendNFD(b []rune, s string) []rune {
	start := len(b)
	for len(s) > 0 {
		c, size := decodeRune(s)
		s = s[size:]
		if d := n.Decomposition(c); d != "" {
			for _, c := range d {
				b = append(b, c)
			}
		} else {
			b = append(b, c)
		}
	}
	// Sort each run of non-starters by combining class, keeping the order of
	// equal classes.
	byCCC := func(a, b rune) int { return int(n.CCC(a)) - int(n.CCC(b)) }
	for i := start; i <= len(b); i++ {
		if i < len(b) && n.CCC(b[i]) != 0 {
			continue
		}
		if i-start > 1 {
			slices.SortStableFunc(b[start:i], byCCC)
		}
		start = i + 1
	}
	return b
}

// IsFCD reports whether s is in canonical order without normalization
// except for compositions: each tccc is at most the next lccc, or that is 0.
func (n *Norm) IsFCD(s string) bool {
	var prev uint8
	for len(s) > 0 {
		c, size := decodeRune(s)
		s = s[size:]
		fcd := n.FCD16(c)
		if lccc := uint8(fcd >> 8); lccc != 0 && lccc < prev {
			return false
		}
		prev = uint8(fcd)
	}
	return true
}
