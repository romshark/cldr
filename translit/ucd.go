package translit

import (
	"compress/flate"
	"encoding/binary"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/romshark/cldr/internal/rbt"
)

// The Unicode properties of ucdData, which gentranslit writes deflated.
// Integers are unsigned varints.
//
//	ucd     = runs(script) runs(gc) runs(ccc) ranges* decomp case
//	          values(script) values(gc) values(ccc) names*
//	runs    = n (length value)*          values of consecutive code points
//	ranges  = n (gap span)*              a binary property
//	decomp  = n (gap canonical string)*  the decomposition mappings
//	case    = n (gap string string string)*  lower, upper and title forms
//	string  = n rune*
//	values  = n (value names)*           the names of values
//	names   = n (len byte*)*             the names of a value or property,
//	                                     the short one first
//
// An empty case form is the code point itself.
// The gap of a code point is its distance from the previous one, less one,
// and that of a range its distance from the end of the previous one, less one.
// A range's span is its end less its start.

// ucdTables holds the decoded Unicode properties.
type ucdTables struct {
	script, gc, ccc runs
	binary          [numBinaryProps][]rune // Inclusive ranges.

	// nfd and nfkd map code points to their full decompositions.
	nfd, nfkd decompositions
	// compose maps pairs of code points to their primary composites.
	compose map[uint64]rune

	// caseKeys holds the code points whose lowercase, uppercase or titlecase
	// form differs, and caseForms their forms.
	caseKeys  []rune
	caseForms [][3][]rune

	// scripts holds the names of the scripts by value, and scriptValues,
	// gcValues and cccValues the values of the loose names of values.
	// binaryNames holds the loose names of the binary properties.
	scripts                           [][]string
	scriptValues, gcValues, cccValues map[string]uint8
	gcNames                           []string // Short names by value.
	binaryNames                       map[string]int
}

// runs maps code points to small values.
type runs struct {
	starts []rune
	values []uint8
}

func (r *runs) get(c rune) uint8 {
	i, found := slices.BinarySearch(r.starts, c)
	if !found {
		i--
	}
	return r.values[i]
}

// decompositions maps code points to strings of code points.
type decompositions struct {
	keys  []rune
	ends  []uint32
	runes []rune
}

func (d *decompositions) get(c rune) []rune {
	if len(d.keys) == 0 || c < d.keys[0] {
		return nil // Such as ASCII.
	}
	i, found := slices.BinarySearch(d.keys, c)
	if !found {
		return nil
	}
	start := uint32(0)
	if i > 0 {
		start = d.ends[i-1]
	}
	return d.runes[start:d.ends[i]]
}

var ucd = sync.OnceValue(func() *ucdTables {
	d := &reader{b: inflate(ucdData)}
	u := new(ucdTables)
	for _, r := range []*runs{&u.script, &u.gc, &u.ccc} {
		n := d.int()
		r.starts = make([]rune, n)
		r.values = make([]uint8, n)
		c := rune(0)
		for i := range n {
			r.starts[i] = c
			c += rune(d.int())
			r.values[i] = uint8(d.int())
		}
	}
	for i := range u.binary {
		u.binary[i] = d.ranges()
	}

	// The decompositions of one level, which become full ones.
	type mapping struct {
		c         rune
		canonical bool
		to        []rune
	}
	n := d.int()
	maps := make([]mapping, n)
	c := rune(-1)
	for i := range maps {
		c += rune(d.int()) + 1
		maps[i] = mapping{c: c, canonical: d.int() != 0, to: d.runes()}
	}
	one := make(map[rune]*mapping, n)
	for i := range maps {
		one[maps[i].c] = &maps[i]
	}
	var full func(dst []rune, c rune, compat bool) []rune
	full = func(dst []rune, c rune, compat bool) []rune {
		m := one[c]
		if m == nil || !m.canonical && !compat {
			return append(dst, c)
		}
		for _, c := range m.to {
			dst = full(dst, c, compat)
		}
		return dst
	}
	u.compose = make(map[uint64]rune)
	compEx := u.binary[binaryCompEx]
	for _, m := range maps {
		if m.canonical {
			u.nfd.keys = append(u.nfd.keys, m.c)
			u.nfd.runes = full(u.nfd.runes, m.c, false)
			u.nfd.ends = append(u.nfd.ends, uint32(len(u.nfd.runes)))
			if len(m.to) == 2 && !inRanges(compEx, m.c) {
				u.compose[uint64(m.to[0])<<32|uint64(m.to[1])] = m.c
			}
		}
		u.nfkd.keys = append(u.nfkd.keys, m.c)
		u.nfkd.runes = full(u.nfkd.runes, m.c, true)
		u.nfkd.ends = append(u.nfkd.ends, uint32(len(u.nfkd.runes)))
	}

	n = d.int()
	u.caseKeys = make([]rune, n)
	u.caseForms = make([][3][]rune, n)
	c = -1
	for i := range n {
		c += rune(d.int()) + 1
		u.caseKeys[i] = c
		for j := range 3 {
			u.caseForms[i][j] = d.runes()
		}
	}
	values := func() (map[string]uint8, [][]string) {
		n := d.int()
		m := make(map[string]uint8)
		var byValue [][]string
		for range n {
			v := d.int()
			names := d.names()
			if v > 0xFF || len(names) == 0 {
				d.err = true
				break
			}
			for _, name := range names {
				m[rbt.LooseName(name)] = uint8(v)
			}
			if v >= len(byValue) {
				byValue = append(byValue, make([][]string, v+1-len(byValue))...)
			}
			byValue[v] = names
		}
		return m, byValue
	}
	u.scriptValues, u.scripts = values()
	var gcs [][]string
	u.gcValues, gcs = values()
	u.gcNames = make([]string, len(gcs))
	for i, names := range gcs {
		if len(names) > 0 {
			u.gcNames[i] = names[0]
		}
	}
	u.cccValues, _ = values()
	u.binaryNames = make(map[string]int)
	for i := range numBinaryProps {
		for _, name := range d.names() {
			u.binaryNames[rbt.LooseName(name)] = i
		}
	}
	if d.err || len(d.b) != 0 {
		panic("translit: bad ucdData")
	}
	return u
})

// inflate returns the DEFLATE data s decompressed.
func inflate(s string) []byte {
	b, err := io.ReadAll(flate.NewReader(strings.NewReader(s)))
	if err != nil {
		panic("translit: bad generated data: " + err.Error())
	}
	return b
}

// inRanges reports whether c is in the inclusive ranges r.
func inRanges(r []rune, c rune) bool {
	i, found := slices.BinarySearch(r, c)
	return found || i&1 == 1
}

// reader reads the varints of generated data.
type reader struct {
	b   []byte
	err bool
}

func (d *reader) int() int {
	v, n := binary.Uvarint(d.b)
	if n <= 0 {
		d.err = true
		d.b = nil
		return 0
	}
	d.b = d.b[n:]
	return int(v)
}

func (d *reader) sint() int {
	v, n := binary.Varint(d.b)
	if n <= 0 {
		d.err = true
		d.b = nil
		return 0
	}
	d.b = d.b[n:]
	return int(v)
}

func (d *reader) byte() byte {
	if len(d.b) == 0 {
		d.err = true
		return 0
	}
	c := d.b[0]
	d.b = d.b[1:]
	return c
}

func (d *reader) string() string {
	n := d.int()
	if n > len(d.b) {
		d.err = true
		d.b = nil
		return ""
	}
	s := string(d.b[:n])
	d.b = d.b[n:]
	return s
}

// runes reads a length and the code points.
func (d *reader) runes() []rune {
	n := d.int()
	if n > len(d.b) {
		d.err = true
		d.b = nil
		return nil
	}
	r := make([]rune, n)
	for i := range r {
		r[i] = rune(d.int())
	}
	return r
}

// names reads a list of names.
func (d *reader) names() []string {
	n := d.int()
	if n > len(d.b) {
		d.err = true
		d.b = nil
		return nil
	}
	names := make([]string, n)
	for i := range names {
		names[i] = d.string()
	}
	return names
}

// ranges reads inclusive ranges as gaps and spans.
func (d *reader) ranges() []rune {
	n := d.int()
	if 2*n > len(d.b) {
		d.err = true
		d.b = nil
		return nil
	}
	r := make([]rune, 2*n)
	prev := rune(-1)
	for i := 0; i < 2*n; i += 2 {
		r[i] = prev + 1 + rune(d.int())
		r[i+1] = r[i] + rune(d.int())
		prev = r[i+1]
	}
	return r
}

// The script codes of ucdData that the code needs.
const (
	scriptCommon    = 0
	scriptInherited = 1
)

// scriptOf returns the script of c.
func scriptOf(c rune) int { return int(ucd().script.get(c)) }

// scriptName returns the long name of a script, as ICU's uscript_getName.
func scriptName(script uint8) string {
	names := ucd().scripts[script]
	if len(names) > 1 {
		return names[1]
	}
	return names[0]
}

// cccOf returns the canonical combining class of c.
func cccOf(c rune) uint8 {
	if c < 0x300 {
		return 0
	}
	return ucd().ccc.get(c)
}

// caseForm returns the lowercase (0), uppercase (1) or titlecase (2) form of
// c, and false if it is c.
func caseForm(c rune, form int) ([]rune, bool) {
	u := ucd()
	i, found := slices.BinarySearch(u.caseKeys, c)
	if !found {
		return nil, false
	}
	f := u.caseForms[i][form]
	return f, len(f) > 0
}

// caseType returns whether c is cased and whether it is case-ignorable,
// as ICU's ucase_getTypeOrIgnorable.
func caseType(c rune) (cased, ignorable bool) {
	u := ucd()
	return inRanges(u.binary[binaryCased], c), inRanges(u.binary[binaryCI], c)
}
