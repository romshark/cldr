package translit

import (
	"compress/flate"
	"encoding/binary"
	"io"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/rbt"
)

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

// decompositions maps code points to strings of code points, each ending
// at its ends.
type decompositions struct {
	keys  []rune
	ends  []uint16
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
	start := uint16(0)
	if i > 0 {
		start = d.ends[i-1]
	}
	return d.runes[start:d.ends[i]]
}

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

// The scripts Common and Inherited, which gentranslit puts first.
const (
	scriptCommon    = 0
	scriptInherited = 1
)

// findName returns the value of name in values, at the index of its loose
// name in t.
func findName(t *phash.Table, values []uint8, name string) (uint8, bool) {
	var buf [32]byte
	i, ok := phash.Find(t, rbt.AppendLooseName(buf[:0], name))
	if !ok {
		return 0, false
	}
	return values[i], true
}

// scriptValue returns the script of the name of a script, such as Greek or Grek.
func scriptValue(name string) (uint8, bool) {
	return findName(&scriptNames, scriptNamesValues[:], name)
}

// scriptOf returns the script of c.
func scriptOf(c rune) int { return int(scriptRuns.get(c)) }

// scriptName returns the long name of a script, as ICU's uscript_getName.
func scriptName(script uint8) string { return scriptLongNames[script] }

// cccOf returns the canonical combining class of c.
func cccOf(c rune) uint8 {
	if c < 0x300 {
		return 0
	}
	return cccRuns.get(c)
}

// caseForm returns the lowercase (0), uppercase (1) or titlecase (2) form of
// c, and false if it is c.
func caseForm(c rune, form int) ([]rune, bool) {
	i, found := slices.BinarySearch(caseKeys, c)
	if !found {
		return nil, false
	}
	k := 3*i + form
	start := uint16(0)
	if k > 0 {
		start = caseEnds[k-1]
	}
	f := caseRunes[start:caseEnds[k]]
	return f, len(f) > 0
}

// caseType returns whether c is cased and whether it is case-ignorable,
// as ICU's ucase_getTypeOrIgnorable.
func caseType(c rune) (cased, ignorable bool) {
	return inRanges(binaryRanges[binaryCased], c), inRanges(binaryRanges[binaryCI], c)
}
