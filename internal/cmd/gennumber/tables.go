package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
)

// tables lists the formats and skeleton data of the keys without duplicates,
// by index.
type tables struct {
	formats       []format
	formatIndex   map[format]int
	currencyLists [][]currencyFormatID

	accountingFormats []format
	accountingIndex   map[format]int

	skeletons        []skeletonID
	skeletonIndex    map[skeletonID]int
	symbols          []ModelSymbols
	symbolIndex      map[ModelSymbols]int
	patterns         []string
	patternIndex     map[string]int
	currencyPatterns [][]currencyPatternID
	compactSets      [][]compactEntry
	compactStrings   []string

	ranges     []ranges
	rangeIndex map[ranges]int
}

// currencyFormatID is the index of the format of the currency with the code.
type currencyFormatID struct {
	code   string
	format int
}

// skeletonID is a skeleton with the indexes of its parts in tables.
type skeletonID struct {
	symbols     int
	patterns    [5]int
	compact     [3]int
	currencies  int
	minGrouping int
	zero        rune
}

// currencyPatternID is a currencyPattern with the index of its pattern.
type currencyPatternID struct {
	code           string
	pattern        int
	decimal, group string
}

func newTables() *tables {
	return &tables{
		formatIndex:      make(map[format]int),
		currencyLists:    [][]currencyFormatID{nil},
		accountingIndex:  make(map[format]int),
		skeletonIndex:    make(map[skeletonID]int),
		symbolIndex:      make(map[ModelSymbols]int),
		patternIndex:     make(map[string]int),
		currencyPatterns: [][]currencyPatternID{nil},
		rangeIndex:       make(map[ranges]int),
	}
}

// index returns the index of v in list, which it appends to list and index
// if they lack it.
func index[V comparable](list *[]V, index map[V]int, v V) int {
	i, ok := index[v]
	if !ok {
		i = len(*list)
		index[v] = i
		*list = append(*list, v)
	}
	return i
}

func (t *tables) format(f format) int { return index(&t.formats, t.formatIndex, f) }

func (t *tables) pattern(p string) int { return index(&t.patterns, t.patternIndex, p) }

func (t *tables) rangesOf(r ranges) int { return index(&t.ranges, t.rangeIndex, r) }

// accounting returns 0 if the accounting format of n is its currency format,
// or else 1 plus its index in accountingFormats.
func (t *tables) accounting(n *numbers) int {
	if n.accounting == n.currency {
		return 0
	}
	return index(&t.accountingFormats, t.accountingIndex, n.accounting) + 1
}

// currencies returns the index of formats in currencyLists.
func (t *tables) currencies(formats []currencyFormat) int {
	list := make([]currencyFormatID, len(formats))
	for i, f := range formats {
		list[i] = currencyFormatID{f.code, t.format(f.format)}
	}
	return find(&t.currencyLists, list)
}

// find returns the index of v in list, which it appends to list if it lacks it.
func find[V comparable](list *[][]V, v []V) int {
	i := slices.IndexFunc(*list, func(w []V) bool { return slices.Equal(w, v) })
	if i < 0 {
		i = len(*list)
		*list = append(*list, v)
	}
	return i
}

// skeleton returns the index of s in skeletons, and adds s and its parts if t
// lacks them.
func (t *tables) skeleton(s *skeleton) int {
	id := skeletonID{
		symbols:     index(&t.symbols, t.symbolIndex, s.symbols),
		minGrouping: s.minGrouping,
		zero:        s.zero,
	}
	for i, p := range s.patterns {
		id.patterns[i] = t.pattern(p)
	}
	for i, entries := range s.compact {
		j := slices.IndexFunc(t.compactSets, func(e []compactEntry) bool {
			return slices.Equal(e, entries)
		})
		if j < 0 {
			j = len(t.compactSets)
			t.compactSets = append(t.compactSets, entries)
			for _, e := range entries {
				t.compactStrings = append(t.compactStrings, e.pattern)
			}
		}
		id.compact[i] = j
	}
	var list []currencyPatternID
	for _, c := range s.currencies {
		list = append(list,
			currencyPatternID{c.code, t.pattern(c.pattern), c.decimal, c.group})
	}
	id.currencies = find(&t.currencyPatterns, list)
	return index(&t.skeletons, t.skeletonIndex, id)
}

// writeRanges writes rangeData, and rangesByID with the index in it that byKey
// gives each key of table.
func (t *tables) writeRanges(
	writef func(string, ...any), table *phash.Table, byKey map[string]int,
) error {
	// Package number keeps the index in rangeData in 6 bits.
	if len(t.ranges) > 1<<6 {
		return fmt.Errorf("%d data of ranges out of range", len(t.ranges))
	}
	writef("// Only ranges use rangesByID and rangeData.\n\n")
	writef("var rangesByID = [...]uint8{\n")
	for j := range table.Len() {
		writef("%d, // %s\n", byKey[table.Key(j)], table.Key(j))
	}
	writef("}\n\n")
	writef("var rangeData = [...]ranges{\n")
	for _, r := range t.ranges {
		writef("{%q, %q, %q},\n", r.pattern, r.approx, r.minus)
	}
	writef("}\n")
	return nil
}

// textLengthBits is the number of low bits of a text of package number
// that hold its length.
const textLengthBits = 8

// writeSkeletons writes the tables of the skeletons.
func (t *tables) writeSkeletons(writef func(string, ...any)) error {
	writef("var skeletons = [...]skeletonData{\n")
	for _, s := range t.skeletons {
		p := s.patterns
		writef("{%d, [5]uint16{%d, %d, %d, %d, %d}, [3]uint16{%d, %d, %d}, "+
			"%d, %d, %+q},\n",
			s.symbols, p[0], p[1], p[2], p[3], p[4],
			s.compact[0], s.compact[1], s.compact[2], s.currencies, s.minGrouping, s.zero)
	}
	writef("}\n\n")

	writef("var skeletonSymbols = [...]symbols{\n")
	for _, s := range t.symbols {
		writef("{\n")
		writef("decimal: %q, group: %q, currencyDecimal: %q, currencyGroup: %q,\n",
			s.Decimal, s.Group, s.CurrencyDecimal, s.CurrencyGroup)
		writef("percent: %q, perMille: %q, plus: %q, minus: %q, approx: %q,\n",
			s.PercentSign, s.PerMille, s.PlusSign, s.MinusSign, s.ApproximatelySign)
		writef("approxMinus: %q, approxPlus: %q,\n",
			s.ApproximatelySign+s.MinusSign, s.ApproximatelySign+s.PlusSign)
		writef("exponential: %q, infinity: %q, nan: %q,\n",
			s.Exponential, s.Infinity, s.NaN)
		writef("},\n")
	}
	writef("}\n\n")

	writef("var skeletonPatterns = [...]string{\n")
	for _, p := range t.patterns {
		writef("%q,\n", p)
	}
	writef("}\n\n")

	writef("var currencyPatterns = [...][]currencyPattern{\n")
	for _, list := range t.currencyPatterns {
		writef("{")
		for _, c := range list {
			writef("{%q, %d, %q, %q},", c.code, c.pattern, c.decimal, c.group)
		}
		writef("},\n")
	}
	writef("}\n\n")

	text, offsets, err := gen.Pack(t.compactStrings)
	if err != nil {
		return err
	}
	// compactPatterns lists the compact patterns, each once.
	var compactPatterns []string
	patternIndex := make(map[string]int)
	for _, s := range t.compactStrings {
		index(&compactPatterns, patternIndex, s)
	}
	writef("const compactText = %s\n\n", gen.LongString(text))
	writef("var compactPatterns = [...]text{\n")
	for _, p := range compactPatterns {
		if len(p) >= 1<<textLengthBits || offsets[p] >= 1<<(32-textLengthBits) {
			return fmt.Errorf("compact pattern %q out of range", p)
		}
		writef("%#x, // %q\n", offsets[p]<<textLengthBits|len(p), p)
	}
	writef("}\n\n")

	writef("var compactEntries = [...]compactEntry{\n")
	var starts []int
	n := 0
	for _, set := range t.compactSets {
		starts = append(starts, n)
		var line strings.Builder
		for _, e := range set {
			fmt.Fprintf(&line, "{%d, %d, %d},",
				e.magnitude, e.plural, patternIndex[e.pattern])
		}
		n += len(set)
		writef("%s\n", line.String())
	}
	writef("}\n\n")
	starts = append(starts, n)
	if n >= 1<<16 {
		return fmt.Errorf("%d compact entries out of range", n)
	}
	writef("var compactSets = [...]uint16{")
	for i, s := range starts {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d, ", s)
	}
	writef("\n}\n")
	return nil
}
