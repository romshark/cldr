package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/collation"
	"github.com/romshark/cldr/internal/gen"
)

// tables holds the data of package collate.
type tables struct {
	// The blocks of the stages of the tries of [collation.Trie], from the
	// last, which goes in trieData, to the first, which goes last in trieIndex.
	dataBlocks  blocks[[8]uint32]
	midBlocks   blocks[[128]uint16]
	bmpBlocks   blocks[[64]uint16]
	planeBlocks blocks[[17]uint16]

	ce32s    []uint32
	ces      []uint64
	contexts []uint32
	unsafe   []rune
	// unsafeIndex maps the unsafe code points of data sets to their range.
	unsafeIndex map[string][2]int
	// sets holds the data of the root, then of the tailorings.
	sets     []dataSet
	setIndex map[string]int

	reorderings []reordering
	tailorings  []tailoringOut
	locales     []localeOut
	types       []typeOut
}

// A dataSet locates a [collation.Data] in the tables.
type dataSet struct {
	trie                         int // Index in planeBlocks.
	ce32s, ces, contexts, unsafe [2]int
	jamo                         int // Index in ce32s, or -1 for those of the root.
}

type reordering struct {
	codes string
	s     collation.Settings
}

type tailoringOut struct {
	set     int
	options uint32
	reorder int // Index in reorderings, or -1.
}

type localeOut struct {
	id          string
	def         int // Index in tailorings.
	first, n    int // Of types.
	defaultName string
}

type typeOut struct {
	name      string
	tailoring int
}

func newTables() *tables {
	return &tables{setIndex: make(map[string]int), unsafeIndex: make(map[string][2]int)}
}

// blocks holds distinct blocks of a stage of the tries.
type blocks[B comparable] struct {
	list  []B
	index map[B]int
}

// add returns the number of b.
func (s *blocks[B]) add(b B) uint16 {
	n, ok := s.index[b]
	if !ok {
		if s.index == nil {
			s.index = make(map[B]int)
		}
		n = len(s.list)
		s.list = append(s.list, b)
		s.index[b] = n
	}
	return uint16(n)
}

// addTrie adds the trie of all, the value of each code point, and returns its
// index in planeBlocks.
func (t *tables) addTrie(all []uint32) int {
	var planes [17]uint16
	for plane := range planes {
		var bmp [64]uint16
		for hi := range bmp {
			var mid [128]uint16
			for lo := range mid {
				var data [8]uint32
				copy(data[:], all[plane<<16|hi<<10|lo<<3:])
				mid[lo] = t.dataBlocks.add(data)
			}
			bmp[hi] = t.midBlocks.add(mid)
		}
		planes[plane] = t.bmpBlocks.add(bmp)
	}
	return int(t.planeBlocks.add(planes))
}

// trieIndex returns the blocks of the stages of the tries before the last,
// and the start of the first stage of each trie in it. The numbers of the
// blocks of the second stage count blocks of 64 entries from the start.
func (t *tables) trieIndex() (index []uint16, planes []int, err error) {
	for _, b := range t.midBlocks.list {
		index = append(index, b[:]...)
	}
	bmpStart := len(index) / 64
	for _, b := range t.bmpBlocks.list {
		index = append(index, b[:]...)
	}
	for _, b := range t.planeBlocks.list {
		planes = append(planes, len(index))
		for _, n := range b {
			index = append(index, uint16(bmpStart)+n)
		}
	}
	if len(t.dataBlocks.list) > 0xffff || bmpStart+len(t.bmpBlocks.list) > 0xffff {
		return nil, nil, errors.New("too many blocks for 16-bit indexes")
	}
	return index, planes, nil
}

// addSet returns the index of the data set of d.
func (t *tables) addSet(d *collation.Data, jamo int) int {
	trie := t.addTrie(d.Trie.All)
	key := fmt.Sprint(trie, jamo, d.CE32s, d.CEs, d.Contexts)
	if i, ok := t.setIndex[key]; ok {
		return i
	}
	s := dataSet{trie: trie, jamo: jamo}
	s.ce32s = [2]int{len(t.ce32s), len(t.ce32s) + len(d.CE32s)}
	t.ce32s = append(t.ce32s, d.CE32s...)
	s.ces = [2]int{len(t.ces), len(t.ces) + len(d.CEs)}
	t.ces = append(t.ces, d.CEs...)
	s.contexts = [2]int{len(t.contexts), len(t.contexts) + len(d.Contexts)}
	t.contexts = append(t.contexts, d.Contexts...)
	unsafe := string(d.Unsafe)
	var ok bool
	if s.unsafe, ok = t.unsafeIndex[unsafe]; !ok {
		s.unsafe = [2]int{len(t.unsafe), len(t.unsafe) + len(d.Unsafe)}
		t.unsafe = append(t.unsafe, d.Unsafe...)
		t.unsafeIndex[unsafe] = s.unsafe
	}
	t.setIndex[key] = len(t.sets)
	t.sets = append(t.sets, s)
	return len(t.sets) - 1
}

// addTailoring returns the index of a tailoring of the data set.
func (t *tables) addTailoring(set int, tr *tailor) int {
	reorder := -1
	if tr.settings.ReorderTable != nil {
		codes := strings.Join(tr.reorderCodes, " ")
		reorder = slices.IndexFunc(t.reorderings, func(r reordering) bool {
			return r.codes == codes
		})
		if reorder < 0 {
			reorder = len(t.reorderings)
			t.reorderings = append(t.reorderings, reordering{codes, tr.settings})
		}
	}
	out := tailoringOut{set: set, options: tr.settings.Options, reorder: reorder}
	if i := slices.Index(t.tailorings, out); i >= 0 {
		return i
	}
	t.tailorings = append(t.tailorings, out)
	return len(t.tailorings) - 1
}

// collect builds the tables of the root and the collations of c.
func collect(root *rootCollation, c *cldrCollations) (*tables, error) {
	t := newTables()
	t.addSet(root.data, root.jamoIndex)
	t.addTailoring(0, newTailor(root))
	// The tailoring of each locale with rules and type.
	built := make(map[[2]string]int)
	for _, locale := range slices.Sorted(maps.Keys(c.rules)) {
		for _, typ := range slices.Sorted(maps.Keys(c.rules[locale])) {
			if strings.HasPrefix(typ, "private-") {
				// Other types import the private ones.
				continue
			}
			tr := newTailor(root)
			d, err := tr.build(c.rules[locale][typ], c.lookupRules)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", locale, typ, err)
			}
			set := 0
			if d != nil {
				set = t.addSet(d, tr.b.jamoIndex)
			}
			built[[2]string{locale, typ}] = t.addTailoring(set, tr)
		}
	}
	// The locales whose data differs from that of their parent by truncation.
	ids := slices.Collect(maps.Keys(c.rules))
	for l := range c.defaults {
		ids = append(ids, l)
	}
	ids = append(ids, "nb", "nn", "yue", "yue_Hant", "yue_CN", "yue_Hans", "yue_Hans_CN")
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		var chain []string
		for l := id; l != ""; l = collationParent(l) {
			chain = append(chain, l)
		}
		resolve := func(typ string) (int, bool) {
			for _, l := range chain {
				if i, ok := built[[2]string{l, typ}]; ok {
					return i, true
				}
			}
			return 0, false
		}
		def := "standard"
		for _, l := range chain {
			if d, ok := c.defaults[l]; ok {
				def = d
				break
			}
		}
		lo := localeOut{id: id, first: len(t.types), defaultName: def}
		var ok bool
		if lo.def, ok = resolve(def); !ok {
			lo.def, _ = resolve("standard")
		}
		names := make(map[string]bool)
		for _, l := range chain {
			for typ := range c.rules[l] {
				names[typ] = true
			}
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			if i, ok := resolve(name); ok {
				t.types = append(t.types, typeOut{name, i})
			}
		}
		lo.n = len(t.types) - lo.first
		t.locales = append(t.locales, lo)
	}
	return t, nil
}

// generate writes the tables of package pkgName to path.
func generate(path, pkgName string) error {
	root, err := buildRoot()
	if err != nil {
		return err
	}
	c, err := loadCLDR(inputFS, "collation")
	if err != nil {
		return err
	}
	t, err := collect(root, c)
	if err != nil {
		return err
	}
	fcd := t.addTrie(root.norm.FCD.All)
	var b bytes.Buffer
	if err := t.write(&b, pkgName, root, fcd); err != nil {
		return err
	}
	return gen.WriteSource(path, b.Bytes())
}

func (t *tables) write(
	b *bytes.Buffer, pkgName string, root *rootCollation, fcd int,
) error {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	writeInts := func(name, typ string, n int, at func(i int) string) {
		writef("var %s = [...]%s{", name, typ)
		for i := range n {
			if i%16 == 0 {
				writef("\n")
			} else {
				writef(" ")
			}
			writef("%s,", at(i))
		}
		writef("\n}\n\n")
	}
	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gencollate. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: 49\n\n")
	writef("package %s\n\n", pkgName)

	index, planes, err := t.trieIndex()
	if err != nil {
		return err
	}
	writeInts("trieIndex", "uint16", len(index), func(i int) string {
		return fmt.Sprintf("%#x", index[i])
	})
	data := t.dataBlocks.list
	writeInts("trieData", "uint32", 8*len(data), func(i int) string {
		return fmt.Sprintf("%#x", data[i/8][i%8])
	})
	writeInts("ce32s", "uint32", len(t.ce32s), func(i int) string {
		return fmt.Sprintf("%#x", t.ce32s[i])
	})
	writeInts("ces", "uint64", len(t.ces), func(i int) string {
		return fmt.Sprintf("%#x", t.ces[i])
	})
	writeInts("contexts", "uint32", len(t.contexts), func(i int) string {
		return fmt.Sprintf("%#x", t.contexts[i])
	})
	writeInts("unsafe", "rune", len(t.unsafe), func(i int) string {
		return fmt.Sprintf("%#x", t.unsafe[i])
	})

	r := root.data.Root
	n := r.Norm
	writef("// fcdTrie is the start of the trie of [collation.Norm.FCD].\n")
	writef("const fcdTrie = %d\n\n", planes[fcd])
	writeInts("decomposed", "rune", len(n.Decomposed), func(i int) string {
		return fmt.Sprintf("%#x", n.Decomposed[i])
	})
	writeInts("decompIndex", "uint16", len(n.DecompIndex), func(i int) string {
		return strconv.Itoa(int(n.DecompIndex[i]))
	})
	writef("const decomp = %s\n\n", gen.LongString(n.Decomp))

	writef("const numericPrimary = %#x\n\n", r.NumericPrimary)
	writef("var compressible = [256]bool{")
	for i, ok := range r.Compressible {
		if ok {
			writef("%#x: true, ", i)
		}
	}
	writef("}\n\n")
	writeInts("scriptStarts", "uint16", len(r.ScriptStarts), func(i int) string {
		return fmt.Sprintf("%#x", r.ScriptStarts[i])
	})
	writeInts("scripts", "string", len(r.Scripts), func(i int) string {
		return fmt.Sprintf("%q", r.Scripts[i])
	})
	writeInts("scriptIndexes", "uint8", len(r.ScriptIndexes), func(i int) string {
		return strconv.Itoa(int(r.ScriptIndexes[i]))
	})
	writef("var specialIndex = [16]uint8{")
	for i, v := range r.SpecialIndex {
		if v != 0 {
			writef("%d: %d, ", i, v)
		}
	}
	writef("}\n\n")

	writef("var dataSets = [...]dataSet{\n")
	for _, s := range t.sets {
		writef("\t{trie: %d, ce32s: [2]uint32{%d, %d}, ces: [2]uint32{%d, %d}, "+
			"contexts: [2]uint32{%d, %d}, unsafe: [2]uint16{%d, %d}, jamo: %d},\n",
			planes[s.trie], s.ce32s[0], s.ce32s[1], s.ces[0], s.ces[1],
			s.contexts[0], s.contexts[1], s.unsafe[0], s.unsafe[1], s.jamo)
	}
	writef("}\n\n")

	writef("var reorderings = [...]reordering{\n")
	for _, ro := range t.reorderings {
		writef("\t{ // %s\n\t\ttable: [256]byte{", ro.codes)
		for i, v := range ro.s.ReorderTable {
			if i%16 == 0 {
				writef("\n\t\t\t")
			} else {
				writef(" ")
			}
			writef("%#02x,", v)
		}
		writef("\n\t\t},\n\t\tranges: []uint32{")
		for i, v := range ro.s.ReorderRanges {
			if i > 0 {
				writef(", ")
			}
			writef("%#x", v)
		}
		writef("},\n\t\tminHighNoReorder: %#x,\n\t},\n", ro.s.MinHighNoReorder)
	}
	writef("}\n\n")

	writef("var tailorings = [...]tailoring{\n")
	for _, tr := range t.tailorings {
		writef("\t{set: %d, options: %#x, reorder: %d},\n",
			tr.set, tr.options, tr.reorder)
	}
	writef("}\n\n")

	writeInts("localeIDs", "string", len(t.locales), func(i int) string {
		return fmt.Sprintf("%q", t.locales[i].id)
	})
	writef("var locales = [...]localeData{\n")
	for _, l := range t.locales {
		writef("\t{def: %d, first: %d, n: %d}, // %s, %s\n", l.def, l.first, l.n, l.id,
			l.defaultName)
	}
	writef("}\n\n")
	writef("var types = [...]typeData{\n")
	for _, ty := range t.types {
		writef("\t{%q, %d},\n", ty.name, ty.tailoring)
	}
	writef("}\n")
	return nil
}
