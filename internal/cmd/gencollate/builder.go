package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/collation"
)

// builder builds the mappings of the root collation or of a tailoring,
// as CollationDataBuilder and CollationBaseDataBuilder do.
type builder struct {
	norm *norm
	// base is the root of a tailoring, or nil for the root.
	base *collation.Data
	// root holds the data that only the builder of the root has.
	root *rootBuilder

	// trie holds the CE32 of each code point.
	trie  []uint32
	ce32s []uint32
	ces   []uint64
	// ce32Index and ceIndex hold the indexes of each value in ce32s and ces.
	ce32Index map[uint32][]int
	ceIndex   map[uint64][]int
	conds     []*cond
	// contextChars holds the code points with BuilderDataTag CE32s of conds.
	contextChars map[rune]bool
	contexts     []uint32
	contextIndex map[string]int
	// era counts the times that the contexts were cleared.
	era int
	// modified reports whether a tailoring has mappings.
	modified bool
	// jamoIndex is the index of the CE32s of the Jamo in ce32s after build,
	// or -1 for those of the base.
	jamoIndex int

	// data is the view of the unfinished data for the iterator.
	data collation.Data
	iter collation.Iterator
}

// A cond is a mapping of a code point with a context, or the mapping
// without context at the head of a list of conds sorted by context:
// by the length of the prefix, the prefix, then the suffix. It is
// ConditionalCE32.
type cond struct {
	prefix, suffix string
	// ce32 is the CE32 of the code point in its context, which has no context
	// itself.
	ce32 uint32
	// defaultCE32 is the CE32 of the contexts with this prefix,
	// which buildContext sets in the first of them.
	defaultCE32 uint32
	// builtCE32 is the CE32 of the built contexts of the list,
	// and era is the era when it was built.
	builtCE32 uint32
	era       int
	// next is the index of the next cond, or -1.
	next int
}

// compareContexts compares the contexts of conds.
func compareContexts(prefix, suffix string, c *cond) int {
	if d := utf8.RuneCountInString(prefix) - utf8.RuneCountInString(c.prefix); d != 0 {
		return d
	}
	if d := strings.Compare(prefix, c.prefix); d != 0 {
		return d
	}
	return strings.Compare(suffix, c.suffix)
}

// rootBuilder holds the data of the root that CollationBaseDataBuilder
// builds besides the mappings.
type rootBuilder struct {
	compressible   [256]bool
	numericPrimary uint32
	// The first and last Han primary weights, and the step between them.
	firstHanPrimary, lastHanPrimary uint32
	hanStep                         int
	// rootElements holds the CEs of the root without case bits.
	rootElements map[uint64]bool
	scriptStarts []uint16
	scriptsIndex map[string]int
	specialIndex [16]int
	// fixed holds the [fixed …] bytes of FractionalUCA.txt.
	fixed map[string]byte
}

const (
	// builderJamoCE32 marks BuilderDataTag CE32s of Jamo.
	builderJamoCE32 = collation.BuilderJamo
	noCE            = 0x101000100
)

func newBuilder(n *norm) *builder {
	b := &builder{
		norm:         n,
		trie:         make([]uint32, 0x110000),
		ce32Index:    make(map[uint32][]int),
		ceIndex:      make(map[uint64][]int),
		contextChars: make(map[rune]bool),
		contextIndex: make(map[string]int),
	}
	// Reserve the first CE32 for U+0000.
	b.appendCE32(0)
	return b
}

// newRootBuilder returns a builder of the root, as
// CollationBaseDataBuilder::init does.
func newRootBuilder(n *norm) *builder {
	b := newBuilder(n)
	r := &rootBuilder{
		numericPrimary: 0x12000000,
		hanStep:        2,
		rootElements:   make(map[uint64]bool),
		scriptStarts:   []uint16{0},
		scriptsIndex:   make(map[string]int),
		fixed:          make(map[string]byte),
	}
	b.root = r
	r.compressible[collation.UnassignedImplicitByte] = true
	// The default is an implicit CE computed from the code point.
	for c := range b.trie {
		b.trie[c] = collation.UnassignedCE32
	}
	// The merge separator has no root element: some code assumes that the
	// first primary weight of the root is the first of spaces.
	b.trie[0xfffe] = collation.MergeSeparatorCE32
	hangul := collation.MakeCE32(collation.HangulTag, 0, 0)
	b.setRange(collation.HangulBase, collation.HangulEnd, hangul)
	// The boundary of the first unassigned code point, the overflow of
	// AlphabeticIndex. Script boundaries start with U+FDD1, and U+FDD0 is the
	// sample character of Zzzz.
	b.add("", "﷑﷐", []uint64{collation.MakeCE(collation.FirstUnassignedPrimary)})
	// A tailoring boundary, but not a mapping, for [first trailing].
	r.rootElements[collation.MakeCE(collation.FirstTrailingPrimary)] = true
	// U+FFFD has the third-highest primary weight, for ill-formed UTF-8,
	// and U+FFFF the highest.
	b.trie[0xfffd] = collation.FFFDCE32
	r.addRootElement(collation.CEFromSimpleCE32(collation.FFFDCE32))
	b.trie[0xffff] = collation.MaxRegularCE32
	r.addRootElement(collation.CEFromSimpleCE32(collation.MaxRegularCE32))
	return b
}

// newTailoringBuilder returns a builder of a tailoring of base, as
// CollationDataBuilder::initForTailoring does.
func newTailoringBuilder(n *norm, base *collation.Data) *builder {
	b := newBuilder(n)
	b.base = base
	for c := range b.trie {
		b.trie[c] = collation.FallbackCE32
	}
	// Hangul syllables can only be tailored through their Jamo.
	hangul := collation.MakeCE32(collation.HangulTag, 0, 0)
	b.setRange(collation.HangulBase, collation.HangulEnd, hangul)
	return b
}

func (b *builder) setRange(start, end rune, ce32 uint32) {
	for c := start; c <= end; c++ {
		b.trie[c] = ce32
	}
}

func (b *builder) isCompressibleLeadByte(lead uint32) bool {
	if b.root != nil {
		return b.root.compressible[lead]
	}
	return b.base.Compressible[lead]
}

func (b *builder) isCompressiblePrimary(p uint32) bool {
	return b.isCompressibleLeadByte(p >> 24)
}

// initHanRanges assigns primary weights to the Han characters in ranges, the
// first and last code point of each.
func (b *builder) initHanRanges(ranges []rune) {
	r := b.root
	n := 0
	for i := 0; i < len(ranges); i += 2 {
		n += int(ranges[i+1]-ranges[i]) + 1
	}
	// Leave a gap after each primary weight, and room for tailoring after
	// the last.
	r.hanStep = 2
	numHan := n*r.hanStep + r.hanStep + 2
	// The second bytes aren't compressible.
	const perLeadByte = 254 * 254
	numLeadBytes := (numHan + perLeadByte - 1) / perLeadByte
	p := uint32(collation.UnassignedImplicitByte-numLeadBytes)<<24 | 0x20200
	r.firstHanPrimary = p
	for i := 0; i < len(ranges); i += 2 {
		p = b.setPrimaryRangeAndReturnNext(ranges[i], ranges[i+1], p, r.hanStep)
	}
	// One past the last, which is harmless for tailoring.
	r.lastHanPrimary = p
}

// maybeSetPrimaryRange sets an OffsetTag CE32 for the code points from start
// to end if the range is long enough for the trie to compress it.
func (b *builder) maybeSetPrimaryRange(start, end rune, primary uint32, step int) bool {
	// ICU takes ranges that span 3 blocks of 32 code points of UTrie2, or 1 or
	// 2 blocks with at least 4 code points on either side.
	blockDelta := end>>5 - start>>5
	if 2 <= step && step <= 0x7f &&
		(blockDelta >= 3 || blockDelta > 0 && start&0x1f <= 0x1c && end&0x1f >= 3) {
		dataCE := uint64(primary)<<32 | uint64(start)<<8 | uint64(step)
		if b.isCompressiblePrimary(primary) {
			dataCE |= 0x80
		}
		index := b.addCE(dataCE)
		b.setRange(start, end, collation.MakeCE32(collation.OffsetTag, index, 0))
		return true
	}
	return false
}

func (b *builder) setPrimaryRangeAndReturnNext(
	start, end rune, primary uint32, step int,
) uint32 {
	compressible := b.isCompressiblePrimary(primary)
	if b.maybeSetPrimaryRange(start, end, primary, step) {
		offset := int(end-start+1) * step
		return collation.IncThreeBytePrimaryByOffset(primary, compressible, offset)
	}
	for c := start; c <= end; c++ {
		b.trie[c] = collation.MakeLongPrimaryCE32(primary)
		primary = collation.IncThreeBytePrimaryByOffset(primary, compressible, step)
	}
	return primary
}

func (b *builder) ce32FromOffsetCE32(fromBase bool, c rune, ce32 uint32) uint32 {
	i := collation.Index(ce32)
	dataCE := b.ces
	if fromBase {
		dataCE = b.base.CEs
	}
	return collation.MakeLongPrimaryCE32(collation.PrimaryFromOffsetData(c, dataCE[i]))
}

func (b *builder) longPrimaryIfSingleCE(c rune) uint32 {
	if ce32 := b.trie[c]; collation.HasTag(ce32, collation.LongPrimaryTag) {
		return ce32 &^ 0xff
	}
	return 0
}

// singleCE returns the CE of c if it has one, as getSingleCE does.
func (b *builder) singleCE(c rune) (uint64, error) {
	fromBase := false
	ce32 := b.trie[c]
	if ce32 == collation.FallbackCE32 {
		fromBase = true
		ce32 = b.base.CE32(c)
	}
	for collation.IsSpecialCE32(ce32) {
		switch collation.Tag(ce32) {
		case collation.LongPrimaryTag, collation.LongSecondaryTag:
			return collation.CEFromCE32(ce32), nil
		case collation.Expansion32Tag, collation.ExpansionTag:
			if collation.Length(ce32) != 1 {
				return 0, fmt.Errorf("U+%04X has more than one CE", c)
			}
			i := collation.Index(ce32)
			switch {
			case collation.Tag(ce32) == collation.ExpansionTag && fromBase:
				return b.base.CEs[i], nil
			case collation.Tag(ce32) == collation.ExpansionTag:
				return b.ces[i], nil
			case fromBase:
				ce32 = b.base.CE32s[i]
			default:
				ce32 = b.ce32s[i]
			}
		case collation.DigitTag:
			ce32 = b.ce32s[collation.Index(ce32)]
		case collation.U0000Tag:
			if fromBase {
				ce32 = b.base.CE32s[0]
			} else {
				ce32 = b.ce32s[0]
			}
		case collation.OffsetTag:
			ce32 = b.ce32FromOffsetCE32(fromBase, c, ce32)
		case collation.ImplicitTag:
			return collation.UnassignedCE(c), nil
		default:
			return 0, fmt.Errorf("U+%04X has no single CE", c)
		}
	}
	return collation.CEFromSimpleCE32(ce32), nil
}

func (b *builder) appendCE32(ce32 uint32) int {
	i := len(b.ce32s)
	b.ce32s = append(b.ce32s, ce32)
	b.ce32Index[ce32] = append(b.ce32Index[ce32], i)
	return i
}

func (b *builder) appendCE(ce uint64) int {
	i := len(b.ces)
	b.ces = append(b.ces, ce)
	b.ceIndex[ce] = append(b.ceIndex[ce], i)
	return i
}

// addCE returns the index of ce in the CEs, adding it if needed.
func (b *builder) addCE(ce uint64) int {
	if i := b.ceIndex[ce]; len(i) > 0 {
		return i[0]
	}
	return checkIndex(b.appendCE(ce))
}

// addCE32 returns the index of ce32 in the CE32s, adding it if needed.
func (b *builder) addCE32(ce32 uint32) int {
	if i := b.ce32Index[ce32]; len(i) > 0 {
		return i[0]
	}
	return checkIndex(b.appendCE32(ce32))
}

func checkIndex(i int) int {
	if i > collation.MaxIndex {
		panic("gencollate: too much data")
	}
	return i
}

func (b *builder) addCond(prefix, suffix string, ce32 uint32) int {
	i := checkIndex(len(b.conds))
	b.conds = append(b.conds, &cond{
		prefix:      prefix,
		suffix:      suffix,
		ce32:        ce32,
		defaultCE32: collation.NoCE32,
		builtCE32:   collation.NoCE32,
		era:         -1,
		next:        -1,
	})
	return i
}

func isBuilderContextCE32(ce32 uint32) bool {
	return collation.HasTag(ce32, collation.BuilderDataTag) && ce32&builderJamoCE32 == 0
}

func makeBuilderContextCE32(index int) uint32 {
	return collation.MakeCE32(collation.BuilderDataTag, index, 0)
}

func (b *builder) condForCE32(ce32 uint32) *cond { return b.conds[collation.Index(ce32)] }

// add maps prefix|s to ces.
func (b *builder) add(prefix, s string, ces []uint64) {
	b.addMapping(prefix, s, b.encodeCEs(ces))
}

// addMapping maps prefix|s to ce32, as CollationDataBuilder::addCE32 does.
func (b *builder) addMapping(prefix, s string, ce32 uint32) {
	b.modified = true
	c, n := utf8.DecodeRuneInString(s)
	old := b.trie[c]
	hasContext := prefix != "" || len(s) > n
	if old == collation.FallbackCE32 {
		// The first tailoring of c copies the mappings of the base with contexts,
		// if c has those or gets one.
		baseCE32 := b.base.FinalCE32(b.base.CE32(c))
		if hasContext || collation.HasContext(baseCE32) {
			old = b.copyFromBaseCE32(c, baseCE32, true)
			b.trie[c] = old
		}
	}
	if !hasContext {
		if !isBuilderContextCE32(old) {
			b.trie[c] = ce32
		} else {
			cnd := b.condForCE32(old)
			cnd.builtCE32 = collation.NoCE32
			cnd.ce32 = ce32
		}
		return
	}
	var cnd *cond
	if !isBuilderContextCE32(old) {
		// Replace the CE32 with a list that starts with it.
		index := b.addCond("", "", old)
		b.trie[c] = makeBuilderContextCE32(index)
		b.contextChars[c] = true
		cnd = b.conds[index]
	} else {
		cnd = b.condForCE32(old)
		cnd.builtCE32 = collation.NoCE32
	}
	suffix := s[n:]
	for {
		next := cnd.next
		if next < 0 {
			cnd.next = b.addCond(prefix, suffix, ce32)
			return
		}
		nextCond := b.conds[next]
		switch d := compareContexts(prefix, suffix, nextCond); {
		case d < 0:
			index := b.addCond(prefix, suffix, ce32)
			cnd.next = index
			b.conds[index].next = next
			return
		case d == 0:
			nextCond.ce32 = ce32
			return
		}
		cnd = nextCond
	}
}

// encodeOneCEAsCE32 returns the CE32 of ce, or NoCE32 if it has none.
func encodeOneCEAsCE32(ce uint64) uint32 {
	p := uint32(ce >> 32)
	lower32 := uint32(ce)
	t := uint32(ce & 0xffff)
	switch {
	case ce&0xffff00ff00ff == 0:
		// ppppsstt
		return p | lower32>>16 | t>>8
	case ce&0xffffffffff == collation.CommonSecAndTerCE:
		return collation.MakeLongPrimaryCE32(p)
	case p == 0 && t&0xff == 0:
		return collation.MakeLongSecondaryCE32(lower32)
	}
	return collation.NoCE32
}

func (b *builder) encodeOneCE(ce uint64) uint32 {
	if ce32 := encodeOneCEAsCE32(ce); ce32 != collation.NoCE32 {
		return ce32
	}
	return collation.MakeCE32(collation.ExpansionTag, b.addCE(ce), 1)
}

// encodeCEs returns the CE32 of ces.
func (b *builder) encodeCEs(ces []uint64) uint32 {
	if b.root != nil {
		b.root.addRootElements(ces)
	}
	switch len(ces) {
	case 0:
		// A completely ignorable CE instead of none.
		return encodeOneCEAsCE32(0)
	case 1:
		return b.encodeOneCE(ces[0])
	case 2:
		ce0, ce1 := ces[0], ces[1]
		p0 := uint32(ce0 >> 32)
		if ce0&0xffffffffff00ff == collation.CommonSecondaryCE &&
			ce1&0xffffffff00ffffff == collation.CommonTertiaryCE && p0 != 0 {
			return p0 | (uint32(ce0)&0xff00)<<8 | uint32(ce1>>16) |
				collation.SpecialCE32LowByte | collation.LatinExpansionTag
		}
	}
	if len(ces) > collation.MaxExpansionLength {
		panic("gencollate: expansion too long")
	}
	ce32s := make([]uint32, len(ces))
	for i, ce := range ces {
		if ce32s[i] = encodeOneCEAsCE32(ce); ce32s[i] == collation.NoCE32 {
			return b.encodeExpansion(ces)
		}
	}
	return b.encodeExpansion32(ce32s)
}

func (b *builder) encodeExpansion(ces []uint64) uint32 {
	for _, i := range b.ceIndex[ces[0]] {
		if i+len(ces) <= len(b.ces) && slices.Equal(b.ces[i:i+len(ces)], ces) {
			return collation.MakeCE32(collation.ExpansionTag, checkIndex(i), len(ces))
		}
	}
	i := checkIndex(len(b.ces))
	for _, ce := range ces {
		b.appendCE(ce)
	}
	return collation.MakeCE32(collation.ExpansionTag, i, len(ces))
}

func (b *builder) encodeExpansion32(ce32s []uint32) uint32 {
	for _, i := range b.ce32Index[ce32s[0]] {
		if i+len(ce32s) <= len(b.ce32s) && slices.Equal(b.ce32s[i:i+len(ce32s)], ce32s) {
			return collation.MakeCE32(collation.Expansion32Tag, checkIndex(i), len(ce32s))
		}
	}
	i := checkIndex(len(b.ce32s))
	for _, ce32 := range ce32s {
		b.appendCE32(ce32)
	}
	return collation.MakeCE32(collation.Expansion32Tag, i, len(ce32s))
}

// copyFromBaseCE32 copies the data of ce32, the final CE32 of c in the base,
// and returns the CE32 of the copy. Without context, it copies the default
// CE32 of a prefix or contraction CE32.
func (b *builder) copyFromBaseCE32(c rune, ce32 uint32, withContext bool) uint32 {
	if !collation.IsSpecialCE32(ce32) {
		return ce32
	}
	base := b.base
	switch collation.Tag(ce32) {
	case collation.LongPrimaryTag, collation.LongSecondaryTag,
		collation.LatinExpansionTag:
	case collation.Expansion32Tag:
		i := collation.Index(ce32)
		ce32 = b.encodeExpansion32(base.CE32s[i : i+collation.Length(ce32)])
	case collation.ExpansionTag:
		i := collation.Index(ce32)
		ce32 = b.encodeExpansion(base.CEs[i : i+collation.Length(ce32)])
	case collation.PrefixTag:
		// Flatten the prefixes and their contractions into a list of conds.
		i := collation.Index(ce32)
		ce32 = base.Contexts[i]
		if !withContext {
			return b.copyFromBaseCE32(c, ce32, false)
		}
		head := &cond{next: -1}
		var index int
		if collation.HasTag(ce32, collation.ContractionTag) {
			index = b.copyContractionsFromBaseCE32("", c, ce32, head)
		} else {
			index = b.addCond("", "", b.copyFromBaseCE32(c, ce32, true))
			head.next = index
		}
		cnd := b.conds[index]
		keys, ce32s := collation.ContextStrings(base.Contexts, i+1)
		for j, key := range keys {
			prefix := reverse(key)
			if ce32 := ce32s[j]; collation.HasTag(ce32, collation.ContractionTag) {
				index = b.copyContractionsFromBaseCE32(prefix, c, ce32, cnd)
			} else {
				index = b.addCond(prefix, "", b.copyFromBaseCE32(c, ce32, true))
				cnd.next = index
			}
			cnd = b.conds[index]
		}
		ce32 = makeBuilderContextCE32(head.next)
		b.contextChars[c] = true
	case collation.ContractionTag:
		if !withContext {
			return b.copyFromBaseCE32(c, base.Contexts[collation.Index(ce32)], false)
		}
		head := &cond{next: -1}
		b.copyContractionsFromBaseCE32("", c, ce32, head)
		ce32 = makeBuilderContextCE32(head.next)
		b.contextChars[c] = true
	case collation.HangulTag:
		panic("gencollate: tailoring of a Hangul syllable")
	case collation.OffsetTag:
		ce32 = b.ce32FromOffsetCE32(true, c, ce32)
	case collation.ImplicitTag:
		ce32 = b.encodeOneCE(collation.UnassignedCE(c))
	default:
		panic(fmt.Sprintf("gencollate: unexpected CE32 %#x of U+%04X", ce32, c))
	}
	return ce32
}

// copyContractionsFromBaseCE32 appends the contractions of ce32 after prefix
// to the list after cnd and returns the index of the last cond.
func (b *builder) copyContractionsFromBaseCE32(prefix string, c rune, ce32 uint32,
	cnd *cond,
) int {
	i := collation.Index(ce32)
	index := -1
	if ce32&collation.ContractSingleCPNoMatch == 0 {
		// Without the flag, the default CE32 isn't the fallback to a shorter
		// prefix.
		index = b.addCond(prefix, "", b.copyFromBaseCE32(c, b.base.Contexts[i], true))
		cnd.next = index
		cnd = b.conds[index]
	}
	keys, ce32s := collation.ContextStrings(b.base.Contexts, i+1)
	for j, suffix := range keys {
		index = b.addCond(prefix, suffix, b.copyFromBaseCE32(c, ce32s[j], true))
		cnd.next = index
		cnd = b.conds[index]
	}
	return index
}

// A ceModifier changes CEs when copying a builder, and returns noCE for those
// it doesn't change.
type ceModifier interface {
	modifyCE32(ce32 uint32) uint64
	modifyCE(ce uint64) uint64
}

// copyFrom copies the mappings of src, changed by m.
func (b *builder) copyFrom(src *builder, m ceModifier) {
	for c, ce32 := range src.trie {
		if ce32 == collation.UnassignedCE32 || ce32 == collation.FallbackCE32 {
			continue
		}
		// Copy each range of equal CE32s once, as utrie2_enum does.
		if c > 0 && src.trie[c-1] == ce32 {
			b.trie[c] = b.trie[c-1]
		} else {
			b.trie[c] = b.copyCE32(src, ce32, m)
		}
		if isBuilderContextCE32(b.trie[c]) {
			b.contextChars[rune(c)] = true
		}
	}
}

func (b *builder) copyCE32(src *builder, ce32 uint32, m ceModifier) uint32 {
	if !collation.IsSpecialCE32(ce32) {
		if ce := m.modifyCE32(ce32); ce != noCE {
			ce32 = b.encodeOneCE(ce)
		}
		return ce32
	}
	switch collation.Tag(ce32) {
	case collation.Expansion32Tag:
		i, n := collation.Index(ce32), collation.Length(ce32)
		srcCE32s := src.ce32s[i : i+n]
		var modified []uint64
		for j, ce32 := range srcCE32s {
			var ce uint64 = noCE
			if !collation.IsSpecialCE32(ce32) {
				ce = m.modifyCE32(ce32)
			}
			if ce == noCE {
				if modified != nil {
					modified[j] = collation.CEFromCE32(ce32)
				}
				continue
			}
			if modified == nil {
				modified = make([]uint64, n)
				for k := range j {
					modified[k] = collation.CEFromCE32(srcCE32s[k])
				}
			}
			modified[j] = ce
		}
		if modified != nil {
			return b.encodeCEs(modified)
		}
		return b.encodeExpansion32(srcCE32s)
	case collation.ExpansionTag:
		i, n := collation.Index(ce32), collation.Length(ce32)
		srcCEs := src.ces[i : i+n]
		var modified []uint64
		for j, srcCE := range srcCEs {
			ce := m.modifyCE(srcCE)
			if ce == noCE {
				if modified != nil {
					modified[j] = srcCE
				}
				continue
			}
			if modified == nil {
				modified = make([]uint64, n)
				copy(modified, srcCEs[:j])
			}
			modified[j] = ce
		}
		if modified != nil {
			return b.encodeCEs(modified)
		}
		return b.encodeExpansion(srcCEs)
	case collation.BuilderDataTag:
		// Copy the list of conds.
		cnd := src.condForCE32(ce32)
		destIndex := b.addCond(cnd.prefix, cnd.suffix, b.copyCE32(src, cnd.ce32, m))
		ce32 = makeBuilderContextCE32(destIndex)
		for cnd.next >= 0 {
			cnd = src.conds[cnd.next]
			prev := b.conds[destIndex]
			destIndex = b.addCond(cnd.prefix, cnd.suffix, b.copyCE32(src, cnd.ce32, m))
			prev.next = destIndex
		}
	}
	// Long CEs, Latin expansions and Hangul syllables stay as they are.
	return ce32
}

// optimize copies the mappings of the base for the code points of set,
// so that they don't fall back.
func (b *builder) optimize(set []rune) {
	b.modified = true
	for _, c := range set {
		if b.trie[c] == collation.FallbackCE32 {
			ce32 := b.base.FinalCE32(b.base.CE32(c))
			b.trie[c] = b.copyFromBaseCE32(c, ce32, true)
		}
	}
}

// suppressContractions removes the contexts of the code points of set.
func (b *builder) suppressContractions(set []rune) {
	b.modified = true
	for _, c := range set {
		ce32 := b.trie[c]
		if ce32 == collation.FallbackCE32 {
			ce32 = b.base.FinalCE32(b.base.CE32(c))
			if collation.HasContext(ce32) {
				b.trie[c] = b.copyFromBaseCE32(c, ce32, false)
			}
		} else if isBuilderContextCE32(ce32) {
			b.trie[c] = b.condForCE32(ce32).ce32
			delete(b.contextChars, c)
		}
	}
}

// jamoCP returns the Jamo at index j of JamoCE32s.
func jamoCP(j int) rune {
	switch {
	case j < collation.JamoLCount:
		return collation.JamoLBase + rune(j)
	case j < collation.JamoLCount+collation.JamoVCount:
		return collation.JamoVBase + rune(j-collation.JamoLCount)
	}
	// The T index 0 has no Jamo.
	return collation.JamoTBase + 1 + rune(j-collation.JamoLCount-collation.JamoVCount)
}

// jamoCE32s returns the CE32s of the Jamo, or nil if the tailoring has none.
func (b *builder) jamoCE32s() []uint32 {
	anyAssigned := b.base == nil
	needCopy := false
	jamo := make([]uint32, collation.JamoCE32sLength)
	for j := range jamo {
		c := jamoCP(j)
		fromBase := false
		ce32 := b.trie[c]
		anyAssigned = anyAssigned || collation.IsAssignedCE32(ce32)
		if ce32 == collation.FallbackCE32 {
			fromBase = true
			ce32 = b.base.CE32(c)
		}
		if collation.IsSpecialCE32(ce32) {
			switch collation.Tag(ce32) {
			case collation.LongPrimaryTag, collation.LongSecondaryTag,
				collation.LatinExpansionTag:
			case collation.Expansion32Tag, collation.ExpansionTag, collation.PrefixTag,
				collation.ContractionTag, collation.ImplicitTag:
				if fromBase {
					// Copy them only if another Jamo is tailored.
					ce32 = collation.FallbackCE32
					needCopy = true
				}
			case collation.OffsetTag:
				ce32 = b.ce32FromOffsetCE32(fromBase, c, ce32)
			default:
				panic(fmt.Sprintf("gencollate: unexpected CE32 %#x of U+%04X", ce32, c))
			}
		}
		jamo[j] = ce32
	}
	if !anyAssigned {
		return nil
	}
	if needCopy {
		for j, ce32 := range jamo {
			if ce32 == collation.FallbackCE32 {
				c := jamoCP(j)
				jamo[j] = b.copyFromBaseCE32(c, b.base.CE32(c), true)
			}
		}
	}
	return jamo
}

// setDigitTags sets DigitTag CE32s for the decimal digits.
func (b *builder) setDigitTags() {
	for _, c := range slices.Sorted(maps.Keys(b.norm.digits)) {
		ce32 := b.trie[c]
		if ce32 != collation.FallbackCE32 && ce32 != collation.UnassignedCE32 {
			index := b.addCE32(ce32)
			digit := int(b.norm.digits[c])
			b.trie[c] = collation.MakeCE32(collation.DigitTag, index, digit)
		}
	}
}

// build returns the data of the builder, as buildMappings does.
func (b *builder) build() *collation.Data {
	b.buildContexts()
	d := &collation.Data{Base: b.base}
	if jamo := b.jamoCE32s(); jamo != nil {
		jamoIndex := len(b.ce32s)
		for _, ce32 := range jamo {
			b.appendCE32(ce32)
		}
		// HangulNoSpecialJamo saves the iterator from the recursion for blocks
		// of 588 syllables with the same Jamo L, if no Jamo V or T is special.
		anyVTSpecial := false
		for _, ce32 := range jamo[collation.JamoLCount:] {
			anyVTSpecial = anyVTSpecial || collation.IsSpecialCE32(ce32)
		}
		c := rune(collation.HangulBase)
		for i := range collation.JamoLCount {
			ce32 := collation.MakeCE32(collation.HangulTag, 0, 0)
			if !anyVTSpecial && !collation.IsSpecialCE32(jamo[i]) {
				ce32 |= collation.HangulNoSpecialJamo
			}
			b.setRange(c, c+collation.JamoVTCount-1, ce32)
			c += collation.JamoVTCount
		}
		end := jamoIndex + collation.JamoCE32sLength
		d.JamoCE32s = b.ce32s[jamoIndex:end:end]
		b.jamoIndex = jamoIndex
	} else {
		b.jamoIndex = -1
		for c := rune(collation.HangulBase); c <= collation.HangulEnd; c++ {
			b.trie[c] = b.base.CE32(c)
		}
		d.JamoCE32s = b.base.JamoCE32s
	}
	b.setDigitTags()
	// Move the CE32 of U+0000 to CE32s[0].
	b.ce32s[0] = b.trie[0]
	b.trie[0] = collation.MakeCE32(collation.U0000Tag, 0, 0)

	d.Trie = collation.Trie{All: b.trie}
	d.CE32s = b.ce32s
	d.CEs = b.ces
	d.Contexts = b.contexts
	d.Unsafe = b.unsafeBackward(d)
	if b.base != nil {
		d.Root = b.base.Root
	} else {
		d.Root = b.root.build(b)
	}
	return d
}

// unsafeBackward returns the code points with lccc 0 that continue the
// contractions of d or its base, as the unsafeBackwardSet of ICU has them.
func (b *builder) unsafeBackward(d *collation.Data) []rune {
	set := make(map[rune]bool)
	if b.base != nil {
		for _, c := range b.base.Unsafe {
			set[c] = true
		}
	}
	var add func(ce32 uint32)
	add = func(ce32 uint32) {
		switch {
		case collation.HasTag(ce32, collation.PrefixTag):
			i := collation.Index(ce32)
			add(d.Contexts[i])
			_, ce32s := collation.ContextStrings(d.Contexts, i+1)
			for _, ce32 := range ce32s {
				add(ce32)
			}
		case collation.HasTag(ce32, collation.ContractionTag):
			suffixes, _ := collation.ContextStrings(d.Contexts, collation.Index(ce32)+1)
			for _, s := range suffixes {
				for _, c := range s {
					if b.norm.FCD16(c) <= 0xff {
						set[c] = true
					}
				}
			}
		}
	}
	for _, ce32 := range b.trie {
		add(ce32)
	}
	return slices.Sorted(maps.Keys(set))
}

func (b *builder) clearContexts() {
	b.contexts = nil
	clear(b.contextIndex)
	b.era++
}

// buildContexts builds all contexts from scratch, without abandoned lists.
func (b *builder) buildContexts() {
	b.clearContexts()
	for _, c := range slices.Sorted(maps.Keys(b.contextChars)) {
		ce32 := b.trie[c]
		if !isBuilderContextCE32(ce32) {
			panic(fmt.Sprintf("gencollate: no contexts for U+%04X", c))
		}
		b.trie[c] = b.buildContext(b.condForCE32(ce32))
	}
}

// buildContext returns the CE32 of the prefixes and contractions of the list
// that starts with head.
func (b *builder) buildContext(head *cond) uint32 {
	prefixes := make(map[string]uint32)
	// The outer loop goes from one prefix to the next. For each prefix it finds
	// the conds with that prefix, firstCond to lastCond, and makes a trie of
	// their suffixes if there is more than one.
	for cnd := head; ; cnd = b.conds[cnd.next] {
		prefix := cnd.prefix
		firstCond := cnd
		var lastCond *cond
		for {
			lastCond = cnd
			// Clear the defaultCE32 left over from building an earlier
			// version of the list, which may have had another first cond
			// with this prefix.
			cnd.defaultCE32 = collation.NoCE32
			if cnd.next < 0 {
				break
			}
			if cnd = b.conds[cnd.next]; cnd.prefix != prefix {
				break
			}
		}
		var ce32 uint32
		if lastCond.suffix == "" {
			// One prefix without contractions.
			ce32 = lastCond.ce32
		} else {
			suffixes := make(map[string]uint32)
			// The CE32 of the empty suffix, stored before the trie.
			var emptySuffixCE32 uint32
			var flags uint32
			cnd = firstCond
			if firstCond.suffix == "" {
				// The CE32 of prefix|c, if no suffix matches.
				emptySuffixCE32 = firstCond.ce32
				cnd = b.conds[firstCond.next]
			} else {
				// Without prefix|c, a mismatch of the suffixes falls back
				// to the mappings with the next-longest prefix, and in the end
				// to those without prefix. With ch, p|cd and p|ce, the text
				// pch has the contraction ch.
				flags |= collation.ContractSingleCPNoMatch
				for c := head; ; c = b.conds[c.next] {
					n := utf8.RuneCountInString(prefix)
					if utf8.RuneCountInString(c.prefix) == n {
						break
					}
					if c.defaultCE32 != collation.NoCE32 &&
						strings.HasSuffix(prefix, c.prefix) {
						emptySuffixCE32 = c.defaultCE32
					}
				}
			}
			// The iterator skips the trie if every suffix starts with lccc != 0
			// and the next code point has lccc == 0.
			flags |= collation.ContractNextCCC
			for {
				first, _ := utf8.DecodeRuneInString(cnd.suffix)
				if b.norm.fcd16(first) <= 0xff {
					flags &^= collation.ContractNextCCC
				}
				last, _ := utf8.DecodeLastRuneInString(cnd.suffix)
				if b.norm.fcd16(last) > 0xff {
					// Discontiguous contractions may follow.
					flags |= collation.ContractTrailingCCC
				}
				suffixes[cnd.suffix] = cnd.ce32
				if cnd == lastCond {
					break
				}
				cnd = b.conds[cnd.next]
			}
			index := b.addContextTrie(emptySuffixCE32, suffixes)
			ce32 = collation.MakeCE32(collation.ContractionTag, index, 0) | flags
		}
		cnd = lastCond
		firstCond.defaultCE32 = ce32
		if prefix == "" {
			if cnd.next < 0 {
				// Only contractions.
				return ce32
			}
		} else {
			prefixes[reverse(prefix)] = ce32
			if cnd.next < 0 {
				break
			}
		}
	}
	index := b.addContextTrie(head.defaultCE32, prefixes)
	return collation.MakeCE32(collation.PrefixTag, index, 0)
}

// addContextTrie returns the index of the default CE32 and the trie of m in
// the contexts, adding them if needed.
func (b *builder) addContextTrie(defaultCE32 uint32, m map[string]uint32) int {
	entry, ok := collation.AppendContextTrie([]uint32{defaultCE32}, m)
	if !ok {
		panic("gencollate: context trie too large")
	}
	key := fmt.Sprint(entry)
	if i, ok := b.contextIndex[key]; ok {
		return i
	}
	i := len(b.contexts)
	if i+len(entry) > collation.MaxIndex {
		panic("gencollate: too many contexts")
	}
	b.contexts = append(b.contexts, entry...)
	b.contextIndex[key] = i
	return i
}

// view updates the data that the iterator reads.
func (b *builder) view() *collation.Data {
	d := &b.data
	if d.Builder == nil {
		d.Builder = b.builderCE32
		d.Base = b.base
		if b.base != nil {
			d.Root = b.base.Root
		} else {
			d.Root = &collation.Root{Norm: b.norm.Norm}
		}
		d.JamoCE32s = make([]uint32, collation.JamoCE32sLength)
		for j := range d.JamoCE32s {
			d.JamoCE32s[j] = builderJamoCE32 |
				collation.MakeCE32(collation.BuilderDataTag, int(jamoCP(j)), 0)
		}
	}
	d.Trie = collation.Trie{All: b.trie}
	d.CE32s = b.ce32s
	d.CEs = b.ces
	d.Contexts = b.contexts
	return d
}

// builderCE32 returns the CE32 of a BuilderDataTag CE32 for c,
// as getCE32FromBuilderData does.
func (b *builder) builderCE32(c rune, ce32 uint32) uint32 {
	if ce32&builderJamoCE32 != 0 {
		return b.trie[c]
	}
	cnd := b.condForCE32(ce32)
	if cnd.builtCE32 == collation.NoCE32 || cnd.era != b.era {
		// Build the contexts and cache the result.
		cnd.builtCE32 = b.buildContext(cnd)
		cnd.era = b.era
		b.data.Contexts = b.contexts
	}
	return cnd.builtCE32
}

// getCEs appends the CEs of prefix|s to ces.
func (b *builder) getCEs(prefix, s string, ces []uint64) []uint64 {
	return b.iter.FetchCEs(b.view(), prefix+s, len(prefix), ces)
}

// reverse returns s with its code points in reverse order.
func reverse(s string) string {
	r := []rune(s)
	slices.Reverse(r)
	return string(r)
}

func (r *rootBuilder) addRootElements(ces []uint64) {
	for _, ce := range ces {
		r.addRootElement(ce)
	}
}

func (r *rootBuilder) addRootElement(ce uint64) {
	if ce == 0 {
		return
	}
	// Remove the case bits.
	ce &= 0xffffffffffff3fff
	p := uint32(ce >> 32)
	secTer := uint32(ce)
	// buildRootElementsTable adds the Han primary weights with common weights.
	if r.firstHanPrimary <= p && p <= r.lastHanPrimary {
		if secTer < collation.CommonSecAndTerCE {
			panic("gencollate: Han CE with low weights")
		}
		if secTer == collation.CommonSecAndTerCE {
			return
		}
	}
	if secTer != collation.CommonSecAndTerCE {
		s := secTer >> 16
		t := secTer & collation.OnlyTertiaryMask
		const before = collation.BeforeWeight16
		if s != 0 && s <= before || t != 0 && t <= before {
			panic(fmt.Sprintf("gencollate: root CE %016x with low weights", ce))
		}
	}
	if p&0xff != 0 {
		panic(fmt.Sprintf("gencollate: root CE %016x with a 4-byte primary weight", ce))
	}
	r.rootElements[ce] = true
}

// addScriptStart returns the index of the script or group that starts at
// the primary weight p, as CollationBaseDataBuilder::addScriptStart does.
// Scripts must be added in order.
func (r *rootBuilder) addScriptStart(p uint32) int {
	// The first two bytes of a primary weight of 2 to 4 bytes.
	p >>= 16
	lowestP2 := uint32(2)
	if r.compressible[p>>8] {
		lowestP2 = 4
	}
	if p&0xff == lowestP2 {
		// The script starts at a lead byte.
		p &= 0xff00
	}
	n := len(r.scriptStarts)
	if r.scriptStarts[n-1] == uint16(p) {
		// Scripts share the range, as Hira and Kana do.
		return n - 1
	}
	if uint16(p) < r.scriptStarts[n-1] {
		panic("gencollate: script starts out of order")
	}
	r.scriptStarts = append(r.scriptStarts, uint16(p))
	return n
}

// build returns the root data.
func (r *rootBuilder) build(b *builder) *collation.Root {
	root := &collation.Root{
		Norm:           b.norm.Norm,
		NumericPrimary: r.numericPrimary,
		Compressible:   r.compressible,
		ScriptStarts:   r.scriptStarts,
		Scripts:        slices.Sorted(maps.Keys(r.scriptsIndex)),
	}
	for _, code := range root.Scripts {
		root.ScriptIndexes = append(root.ScriptIndexes, uint8(r.scriptsIndex[code]))
	}
	for g, i := range r.specialIndex {
		root.SpecialIndex[g] = uint8(i)
	}
	return root
}

// diffThreeBytePrimaries returns the number of steps from p1 to p2.
func diffThreeBytePrimaries(p1, p2 uint32, compressible bool) int {
	if p1&0xffff0000 == p2&0xffff0000 {
		return int(p2-p1) >> 8
	}
	// Third bytes 02..FF.
	linear1 := int(p1>>8&0xff) - 2
	linear2 := int(p2>>8&0xff) - 2
	var factor int
	if compressible {
		// Second bytes 04..FE.
		linear1 += 254 * (int(p1>>16&0xff) - 4)
		linear2 += 254 * (int(p2>>16&0xff) - 4)
		factor = 251 * 254
	} else {
		// Second bytes 02..FF.
		linear1 += 254 * (int(p1>>16&0xff) - 2)
		linear2 += 254 * (int(p2>>16&0xff) - 2)
		factor = 254 * 254
	}
	linear1 += factor * int(p1>>24)
	linear2 += factor * int(p2>>24)
	return linear2 - linear1
}

// diffTwoBytePrimaries returns the number of steps from p1 to p2.
func diffTwoBytePrimaries(p1, p2 uint32, compressible bool) int {
	if p1&0xff000000 == p2&0xff000000 {
		return int(p2-p1) >> 16
	}
	var linear1, linear2, factor int
	if compressible {
		linear1 = int(p1>>16&0xff) - 4
		linear2 = int(p2>>16&0xff) - 4
		factor = 251
	} else {
		linear1 = int(p1>>16&0xff) - 2
		linear2 = int(p2>>16&0xff) - 2
		factor = 254
	}
	linear1 += factor * int(p1>>24)
	linear2 += factor * int(p2>>24)
	return linear2 - linear1
}
