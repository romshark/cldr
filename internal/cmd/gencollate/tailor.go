package main

import (
	"errors"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/collation"
)

// A tailor builds a tailoring of the root from rules, as CollationBuilder
// does: it inserts the strings of the rules into a list of nodes around the
// root CEs, then assigns weights to the tailored nodes.
type tailor struct {
	norm     *norm
	base     *collation.Data
	elements rootElements
	b        *builder
	// settings are those of the rules, and reorderCodes the codes of their
	// [reorder].
	settings     collation.Settings
	reorderCodes []string
	// variableTop is that of the root.
	variableTop uint32
	// ces holds the CEs of the last reset or relation, with a temporary CE
	// for a node at the end.
	ces []uint64
	// rootPrimaryIndexes holds the indexes of the nodes of root primary
	// weights, sorted by weight. The others follow them in lists.
	rootPrimaryIndexes []int
	nodes              []uint64
	optimizeSet        map[rune]bool
	iter               collation.Iterator
}

// A node is weight32 or weight16<<48, the index of the previous node<<28,
// the index of the next node<<8, flags and the strength.
const (
	maxNodeIndex = 0xfffff
	hasBefore2   = 0x40
	hasBefore3   = 0x20
	isTailored   = 8
)

func nodeFromWeight32(w uint32) uint64 { return uint64(w) << 32 }
func nodeFromWeight16(w uint32) uint64 { return uint64(w) << 48 }
func nodeFromPrevious(i int) uint64    { return uint64(i) << 28 }
func nodeFromNext(i int) uint64        { return uint64(i) << 8 }
func weight32FromNode(n uint64) uint32 { return uint32(n >> 32) }
func weight16FromNode(n uint64) uint32 { return uint32(n>>48) & 0xffff }
func previousIndex(n uint64) int       { return int(n>>28) & maxNodeIndex }
func nextIndex(n uint64) int           { return int(n>>8) & maxNodeIndex }
func strengthFromNode(n uint64) int    { return int(n & 3) }
func hasAnyBefore(n uint64) bool       { return n&(hasBefore2|hasBefore3) != 0 }
func isTailoredNode(n uint64) bool     { return n&isTailored != 0 }

func changeNodePrevious(n uint64, i int) uint64 {
	return n&0xffff00000fffffff | nodeFromPrevious(i)
}

func changeNodeNext(n uint64, i int) uint64 {
	return n&0xfffffffff00000ff | nodeFromNext(i)
}

// Temporary CEs stand for nodes until makeTailoredCEs assigns weights. Their
// secondary bytes are 06..45, which no real CE of a tailoring has.
func tempCE(index, strength int) uint64 {
	return 0x4040000006002000 +
		uint64(index&0xfe000)<<43 +
		uint64(index&0x1fc0)<<42 +
		uint64(index&0x3f)<<24 +
		uint64(strength)<<8
}

func indexFromTempCE(ce uint64) int {
	ce -= 0x4040000006002000
	return int(ce>>43)&0xfe000 | int(ce>>42)&0x1fc0 | int(ce>>24)&0x3f
}

func strengthFromTempCE(ce uint64) int { return int(ce>>8) & 3 }

func isTempCE(ce uint64) bool {
	sec := uint32(ce) >> 24
	return 6 <= sec && sec <= 0x45
}

func indexFromTempCE32(ce32 uint32) int {
	ce32 -= 0x40400620
	return int(ce32>>11)&0xfe000 | int(ce32>>10)&0x1fc0 | int(ce32>>8)&0x3f
}

func isTempCE32(ce32 uint32) bool {
	// Not a long primary or long secondary CE32.
	return ce32&0xff >= 2 && 6 <= ce32>>8&0xff && ce32>>8&0xff <= 0x45
}

// ceStrength returns the strength of the first nonzero weight of ce,
// or Identical for 0.
func ceStrength(ce uint64) int {
	switch {
	case isTempCE(ce):
		return strengthFromTempCE(ce)
	case ce&0xff00000000000000 != 0:
		return collation.Primary
	case uint32(ce)&0xff000000 != 0:
		return collation.Secondary
	case ce != 0:
		return collation.Tertiary
	}
	return collation.Identical
}

func newTailor(root *rootCollation) *tailor {
	t := &tailor{
		norm:        root.norm,
		base:        root.data,
		elements:    root.elements,
		b:           newTailoringBuilder(root.norm, root.data),
		optimizeSet: make(map[rune]bool),
	}
	t.settings.Options = collation.DefaultOptions
	t.settings.VariableTop = t.base.LastPrimaryForGroup(collation.GroupPunct)
	t.variableTop = t.settings.VariableTop
	return t
}

// build returns the data of the tailoring of rules, or nil if it has only
// settings, as parseAndBuild does.
func (t *tailor) build(rules string, importRules func(locale, typ string) (string, error),
) (*collation.Data, error) {
	p := &ruleParser{t: t, importRules: importRules}
	if err := p.parse(rules); err != nil {
		return nil, err
	}
	if !t.b.modified {
		return nil, nil
	}
	if err := t.makeTailoredCEs(); err != nil {
		return nil, err
	}
	t.closeOverComposites()
	t.finalizeCEs()
	for c := rune(0); c <= 0xff; c++ {
		if c < 0x80 || c >= 0xc0 {
			t.optimizeSet[c] = true
		}
	}
	for c := range t.optimizeSet {
		if collation.HangulBase <= c && c <= collation.HangulEnd {
			delete(t.optimizeSet, c)
		}
	}
	t.b.optimize(slices.Sorted(maps.Keys(t.optimizeSet)))
	return t.b.build(), nil
}

func (t *tailor) optimize(set []rune) {
	for _, c := range set {
		t.optimizeSet[c] = true
	}
}

func (t *tailor) addReset(strength int, s string) error {
	if r := []rune(s); r[0] == posLead {
		ce, err := t.specialResetPosition(int(r[1] - posBase))
		if err != nil {
			return err
		}
		t.ces = append(t.ces[:0], ce)
	} else {
		t.ces = t.b.getCEs("", t.norm.nfd(s), t.ces[:0])
		if len(t.ces) > collation.MaxExpansionLength {
			return errors.New(
				"reset position maps to too many collation elements (more than 31)")
		}
	}
	if strength == collation.Identical {
		// A simple reset at the position.
		return nil
	}
	// &[before n]: insert a node before the position.
	index, err := t.findOrInsertNodeForCEs(strength)
	if err != nil {
		return err
	}
	node := t.nodes[index]
	// Find the node at the strength of the reset.
	for strengthFromNode(node) > strength {
		index = previousIndex(node)
		node = t.nodes[index]
	}
	switch {
	case strengthFromNode(node) == strength && isTailoredNode(node):
		// Reset before a tailored node: insert after its previous one.
		index = previousIndex(node)
	case strength == collation.Primary:
		p := weight32FromNode(node)
		switch {
		case p == 0:
			return errors.New("reset primary-before ignorable not possible")
		case p <= t.elements.firstPrimary():
			return errors.New("reset primary-before first non-ignorable not supported")
		case p == collation.FirstTrailingPrimary:
			return errors.New("reset primary-before [first trailing] not supported")
		}
		p = t.elements.primaryBefore(p, t.base.IsCompressiblePrimary(p))
		index = t.findOrInsertNodeForPrimary(p)
		// Go to the end of the list of the primary weight.
		for {
			next := nextIndex(t.nodes[index])
			if next == 0 {
				break
			}
			index = next
		}
	default:
		// &[before 2] or &[before 3].
		index = t.findCommonNode(index, collation.Secondary)
		if strength >= collation.Tertiary {
			index = t.findCommonNode(index, collation.Tertiary)
		}
		node = t.nodes[index]
		if strengthFromNode(node) == strength {
			// The node of a root CE with a weight at this strength.
			weight16 := weight16FromNode(node)
			if weight16 == 0 {
				if strength == collation.Secondary {
					return errors.New(
						"reset secondary-before secondary ignorable not possible")
				}
				return errors.New(
					"reset tertiary-before completely ignorable not possible")
			}
			weight16 = t.weight16Before(node, strength)
			// Find the root weight before, which may be the common weight.
			var prevWeight16 uint32
			prev := previousIndex(node)
			for i := prev; ; i = previousIndex(node) {
				node = t.nodes[i]
				if s := strengthFromNode(node); s < strength {
					prevWeight16 = collation.CommonWeight16
					break
				} else if s == strength && !isTailoredNode(node) {
					prevWeight16 = weight16FromNode(node)
					break
				}
			}
			if prevWeight16 == weight16 {
				// The weight before is in the list: insert after its node.
				index = prev
			} else {
				node = nodeFromWeight16(weight16) | uint64(strength)
				index = t.insertNodeBetween(prev, index, node)
			}
		} else {
			// The weight is implied: find or insert a node for the weight before.
			weight16 := t.weight16Before(node, strength)
			index = t.findOrInsertWeakNode(index, weight16, strength)
		}
		// The position is now the node before, at the strength of the CE.
		strength = ceStrength(t.ces[len(t.ces)-1])
	}
	t.ces[len(t.ces)-1] = tempCE(index, strength)
	return nil
}

// weight16Before returns the root weight at level before that of the node,
// or BeforeWeight16 if a stronger node is tailored.
func (t *tailor) weight16Before(node uint64, level int) uint32 {
	var ter uint32 = collation.CommonWeight16
	if strengthFromNode(node) == collation.Tertiary {
		ter = weight16FromNode(node)
	}
	for strengthFromNode(node) > collation.Secondary {
		node = t.nodes[previousIndex(node)]
	}
	if isTailoredNode(node) {
		return collation.BeforeWeight16
	}
	var sec uint32 = collation.CommonWeight16
	if strengthFromNode(node) == collation.Secondary {
		sec = weight16FromNode(node)
	}
	for strengthFromNode(node) > collation.Primary {
		node = t.nodes[previousIndex(node)]
	}
	if isTailoredNode(node) {
		return collation.BeforeWeight16
	}
	p := weight32FromNode(node)
	if level == collation.Secondary {
		return t.elements.secondaryBefore(p, sec)
	}
	return t.elements.tertiaryBefore(p, sec, ter)
}

func (t *tailor) specialResetPosition(pos int) (uint64, error) {
	var ce uint64
	strength := collation.Primary
	isBoundary := false
	switch pos {
	case firstTertiaryIgnorable, lastTertiaryIgnorable:
		// No tailoring before or after completely ignorable CEs.
		return 0, nil
	case firstSecondaryIgnorable:
		index := t.findOrInsertNodeForRootCE(0, collation.Tertiary)
		if index = nextIndex(t.nodes[index]); index != 0 {
			node := t.nodes[index]
			if isTailoredNode(node) && strengthFromNode(node) == collation.Tertiary {
				return tempCE(index, collation.Tertiary), nil
			}
		}
		return uint64(t.elements.firstTertiaryCE()), nil
	case lastSecondaryIgnorable:
		ce = uint64(t.elements.lastTertiaryCE())
		strength = collation.Tertiary
	case firstPrimaryIgnorable:
		index := t.findOrInsertNodeForRootCE(0, collation.Secondary)
		node := t.nodes[index]
		for {
			if index = nextIndex(node); index == 0 {
				break
			}
			node = t.nodes[index]
			strength = strengthFromNode(node)
			if strength < collation.Secondary {
				break
			}
			if strength == collation.Secondary {
				if !isTailoredNode(node) {
					break
				}
				if node&hasBefore3 != 0 {
					index = nextIndex(t.nodes[nextIndex(node)])
				}
				return tempCE(index, collation.Secondary), nil
			}
		}
		ce = uint64(t.elements.firstSecondaryCE())
		strength = collation.Secondary
	case lastPrimaryIgnorable:
		ce = uint64(t.elements.lastSecondaryCE())
		strength = collation.Secondary
	case firstVariable:
		ce = t.elements.firstPrimaryCE()
		isBoundary = true
	case lastVariable:
		ce = t.elements.lastCEWithPrimaryBefore(t.variableTop + 1)
	case firstRegular:
		ce = t.elements.firstCEWithPrimaryAtLeast(t.variableTop + 1)
		isBoundary = true
	case lastRegular:
		// The last regular CE before Han, which needs no gap.
		i := t.base.ScriptIndex("Hani")
		ce = t.elements.firstCEWithPrimaryAtLeast(uint32(t.base.ScriptStarts[i]) << 16)
	case firstImplicit:
		var err error
		if ce, err = rootSingleCE(t.base, 0x4e00); err != nil {
			return 0, err
		}
	case lastImplicit:
		return 0, errors.New("reset to [last implicit] not supported")
	case firstTrailing:
		ce = collation.MakeCE(collation.FirstTrailingPrimary)
		isBoundary = true
	case lastTrailing:
		return 0, errors.New("LDML forbids tailoring to U+FFFF")
	}
	index := t.findOrInsertNodeForRootCE(ce, strength)
	node := t.nodes[index]
	if pos&1 == 0 {
		// A [first …] position.
		if !hasAnyBefore(node) && isBoundary {
			// Insert after the boundary, which has no mapping itself.
			if index = nextIndex(node); index != 0 {
				ce = tempCE(index, strength)
			} else {
				p := uint32(ce >> 32)
				pIndex := t.elements.findPrimary(p)
				p = t.elements.primaryAfter(p, pIndex, t.base.IsCompressiblePrimary(p))
				ce = collation.MakeCE(p)
				index = t.findOrInsertNodeForRootCE(ce, collation.Primary)
				node = t.nodes[index]
			}
		}
		if hasAnyBefore(node) {
			// Skip the nodes of [before 2] and [before 3].
			if node&hasBefore2 != 0 {
				index = nextIndex(t.nodes[nextIndex(node)])
				node = t.nodes[index]
			}
			if node&hasBefore3 != 0 {
				index = nextIndex(t.nodes[nextIndex(node)])
			}
			ce = tempCE(index, strength)
		}
	} else {
		// A [last …] position: the last node at or below the strength.
		for {
			next := nextIndex(node)
			if next == 0 {
				break
			}
			nextNode := t.nodes[next]
			if strengthFromNode(nextNode) < strength {
				break
			}
			index = next
			node = nextNode
		}
		if isTailoredNode(node) {
			ce = tempCE(index, strength)
		}
	}
	return ce, nil
}

// rootSingleCE returns the CE of c in the root, which must have one.
func rootSingleCE(d *collation.Data, c rune) (uint64, error) {
	ce32 := d.CE32(c)
	switch {
	case !collation.IsSpecialCE32(ce32):
		return collation.CEFromSimpleCE32(ce32), nil
	case collation.HasTag(ce32, collation.LongPrimaryTag),
		collation.HasTag(ce32, collation.LongSecondaryTag):
		return collation.CEFromCE32(ce32), nil
	case collation.HasTag(ce32, collation.OffsetTag):
		return d.CEFromOffsetCE32(c, ce32), nil
	}
	return 0, errors.New("no single CE")
}

func (t *tailor) addRelation(strength int, prefix, s, extension string) error {
	var nfdPrefix string
	if prefix != "" {
		nfdPrefix = t.norm.nfd(prefix)
	}
	nfdString := t.norm.nfd(s)
	if r := []rune(nfdString); len(r) >= 2 {
		if c := r[0]; isJamoL(c) || isJamoV(c) {
			return errors.New(
				"contractions starting with conjoining Jamo L or V not supported")
		}
		if c := r[len(r)-1]; isJamoL(c) || isJamoV(c) && isJamoL(r[len(r)-2]) {
			return errors.New(
				"contractions ending with conjoining Jamo L or L+V not supported")
		}
	}
	if strength != collation.Identical {
		index, err := t.findOrInsertNodeForCEs(strength)
		if err != nil {
			return err
		}
		ce := t.ces[len(t.ces)-1]
		if strength == collation.Primary && !isTempCE(ce) && ce>>32 == 0 {
			return errors.New("tailoring primary after ignorables not supported")
		}
		if strength == collation.Quaternary && ce == 0 {
			return errors.New(
				"tailoring quaternary after tertiary ignorables not supported")
		}
		index = t.insertTailoredNodeAfter(index, strength)
		// The CE of the relation, at the strength of the relation, or weaker if
		// its position is a weaker CE.
		t.ces[len(t.ces)-1] = tempCE(index, min(strength, ceStrength(ce)))
	}
	t.setCaseBits(nfdString)
	cesBeforeExtension := len(t.ces)
	if extension != "" {
		t.ces = t.b.getCEs("", t.norm.nfd(extension), t.ces)
		if len(t.ces) > collation.MaxExpansionLength {
			return errors.New(
				"extension string adds too many collation elements (more than 31 total)")
		}
	}
	ce32 := uint32(collation.UnassignedCE32)
	if (prefix != nfdPrefix || s != nfdString) &&
		!t.ignorePrefix(prefix) && !t.ignoreString(s) {
		// Map the string as written too, which may contract differently.
		ce32 = t.addIfDifferent(prefix, s, t.ces, ce32)
	}
	if _, err := t.addWithClosure(nfdPrefix, nfdString, t.ces, ce32); err != nil {
		return err
	}
	t.ces = t.ces[:cesBeforeExtension]
	return nil
}

func isJamoL(c rune) bool {
	return collation.JamoLBase <= c && c < collation.JamoLBase+collation.JamoLCount
}

func isJamoV(c rune) bool {
	return collation.JamoVBase <= c && c < collation.JamoVBase+collation.JamoVCount
}

// findOrInsertNodeForCEs returns the node of the last CE at or above
// strength, dropping the CEs after it.
func (t *tailor) findOrInsertNodeForCEs(strength int) (int, error) {
	var ce uint64
	for ; ; t.ces = t.ces[:len(t.ces)-1] {
		if len(t.ces) == 0 {
			t.ces = append(t.ces, 0)
			ce = 0
			break
		}
		ce = t.ces[len(t.ces)-1]
		if ceStrength(ce) <= strength {
			break
		}
	}
	if isTempCE(ce) {
		return indexFromTempCE(ce), nil
	}
	if byte(ce>>56) == collation.UnassignedImplicitByte {
		return 0, errors.New(
			"tailoring relative to an unassigned code point not supported")
	}
	return t.findOrInsertNodeForRootCE(ce, strength), nil
}

func (t *tailor) findOrInsertNodeForRootCE(ce uint64, strength int) int {
	index := t.findOrInsertNodeForPrimary(uint32(ce >> 32))
	if strength >= collation.Secondary {
		lower32 := uint32(ce)
		index = t.findOrInsertWeakNode(index, lower32>>16, collation.Secondary)
		if strength >= collation.Tertiary {
			weight16 := lower32 & collation.OnlyTertiaryMask
			index = t.findOrInsertWeakNode(index, weight16, collation.Tertiary)
		}
	}
	return index
}

func (t *tailor) findOrInsertNodeForPrimary(p uint32) int {
	i, found := slices.BinarySearchFunc(t.rootPrimaryIndexes, p,
		func(index int, p uint32) int {
			return cmpUint32(weight32FromNode(t.nodes[index]), p)
		})
	if found {
		return t.rootPrimaryIndexes[i]
	}
	index := len(t.nodes)
	t.nodes = append(t.nodes, nodeFromWeight32(p))
	t.rootPrimaryIndexes = slices.Insert(t.rootPrimaryIndexes, i, index)
	return index
}

func cmpUint32(a, b uint32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// findOrInsertWeakNode returns the node of the root weight16 at level in the
// list after the node at index.
func (t *tailor) findOrInsertWeakNode(index int, weight16 uint32, level int) int {
	if weight16 == collation.CommonWeight16 {
		return t.findCommonNode(index, level)
	}
	node := t.nodes[index]
	if weight16 != 0 && weight16 < collation.CommonWeight16 {
		// A weight below common: insert it and a node for the common weight,
		// which is otherwise implied, so that tailoring goes between them.
		hasThisLevelBefore := uint64(hasBefore2)
		if level == collation.Tertiary {
			hasThisLevelBefore = hasBefore3
		}
		if node&hasThisLevelBefore == 0 {
			commonNode := nodeFromWeight16(collation.CommonWeight16) | uint64(level)
			if level == collation.Secondary {
				// Move the flag of a weaker before node to the common node.
				commonNode |= node & hasBefore3
				node &^= hasBefore3
			}
			t.nodes[index] = node | hasThisLevelBefore
			next := nextIndex(node)
			node = nodeFromWeight16(weight16) | uint64(level)
			index = t.insertNodeBetween(index, next, node)
			t.insertNodeBetween(index, next, commonNode)
			return index
		}
	}
	// Find the root weight16 in the list, or where it belongs.
	var next int
	for {
		if next = nextIndex(node); next == 0 {
			break
		}
		node = t.nodes[next]
		if s := strengthFromNode(node); s <= level {
			if s < level {
				break
			}
			if !isTailoredNode(node) {
				w := weight16FromNode(node)
				if w == weight16 {
					return next
				}
				if w > weight16 {
					break
				}
			}
		}
		index = next
	}
	node = nodeFromWeight16(weight16) | uint64(level)
	return t.insertNodeBetween(index, next, node)
}

// insertTailoredNodeAfter inserts a tailored node after the node at index
// and the nodes after it at a weaker strength.
func (t *tailor) insertTailoredNodeAfter(index, strength int) int {
	if strength >= collation.Secondary {
		index = t.findCommonNode(index, collation.Secondary)
		if strength >= collation.Tertiary {
			index = t.findCommonNode(index, collation.Tertiary)
		}
	}
	node := t.nodes[index]
	var next int
	for {
		if next = nextIndex(node); next == 0 {
			break
		}
		node = t.nodes[next]
		if strengthFromNode(node) <= strength {
			break
		}
		index = next
	}
	return t.insertNodeBetween(index, next, isTailored|uint64(strength))
}

func (t *tailor) insertNodeBetween(index, next int, node uint64) int {
	newIndex := len(t.nodes)
	if newIndex > maxNodeIndex {
		panic("gencollate: too many tailoring nodes")
	}
	t.nodes = append(t.nodes, node|nodeFromPrevious(index)|nodeFromNext(next))
	t.nodes[index] = changeNodeNext(t.nodes[index], newIndex)
	if next != 0 {
		t.nodes[next] = changeNodePrevious(t.nodes[next], newIndex)
	}
	return newIndex
}

// findCommonNode returns the node of the common weight at strength after the
// node at index, if it has a node before it, or else index.
func (t *tailor) findCommonNode(index, strength int) int {
	node := t.nodes[index]
	if strengthFromNode(node) >= strength {
		return index
	}
	if strength == collation.Secondary && node&hasBefore2 == 0 ||
		strength == collation.Tertiary && node&hasBefore3 == 0 {
		return index
	}
	index = nextIndex(node)
	node = t.nodes[index]
	// Skip the weight below common and the nodes after it.
	for {
		index = nextIndex(node)
		node = t.nodes[index]
		if !isTailoredNode(node) && strengthFromNode(node) <= strength &&
			weight16FromNode(node) >= collation.CommonWeight16 {
			return index
		}
	}
}

// setCaseBits sets the case bits of the CEs from those of the root CEs of
// nfdString.
func (t *tailor) setCaseBits(nfdString string) {
	numTailoredPrimaries := 0
	for _, ce := range t.ces {
		if ceStrength(ce) == collation.Primary {
			numTailoredPrimaries++
		}
	}
	var cases uint64
	if numTailoredPrimaries > 0 {
		t.iter.Reset(t.base, nfdString, 0, false)
		baseCEs := t.iter.FetchAll(nil)
		var lastCase uint32
		numBasePrimaries := 0
	ces:
		for _, ce := range baseCEs {
			if ce>>32 == 0 {
				continue
			}
			numBasePrimaries++
			c := uint32(ce) >> 14 & 3
			switch {
			case numBasePrimaries < numTailoredPrimaries:
				cases |= uint64(c) << ((numBasePrimaries - 1) * 2)
			case numBasePrimaries == numTailoredPrimaries:
				lastCase = c
			case c != lastCase:
				// The remaining primary CEs mix cases.
				lastCase = 1
				break ces
			}
		}
		if numBasePrimaries >= numTailoredPrimaries {
			cases |= uint64(lastCase) << ((numTailoredPrimaries - 1) * 2)
		}
	}
	for i, ce := range t.ces {
		ce &= 0xffffffffffff3fff
		switch ceStrength(ce) {
		case collation.Primary:
			ce |= (cases & 3) << 14
			cases >>= 2
		case collation.Tertiary:
			// Tertiary CEs have uppercase bits, as in the root.
			ce |= 0x8000
		}
		t.ces[i] = ce
	}
}

func (t *tailor) addWithClosure(nfdPrefix, nfdString string, ces []uint64,
	ce32 uint32,
) (uint32, error) {
	ce32 = t.addIfDifferent(nfdPrefix, nfdString, ces, ce32)
	ce32, err := t.addOnlyClosure(nfdPrefix, nfdString, ces, ce32)
	if err != nil {
		return ce32, err
	}
	return ce32, t.addTailComposites(nfdPrefix, nfdString)
}

// addOnlyClosure maps the strings that are canonically equivalent to
// nfdPrefix|nfdString to ces.
func (t *tailor) addOnlyClosure(nfdPrefix, nfdString string, ces []uint64,
	ce32 uint32,
) (uint32, error) {
	prefixes := []string{""}
	if nfdPrefix != "" {
		var err error
		if prefixes, err = t.norm.canonicalEquivalents(nfdPrefix); err != nil {
			return ce32, err
		}
	}
	strs, err := t.norm.canonicalEquivalents(nfdString)
	if err != nil {
		return ce32, err
	}
	if len(prefixes)*len(strs) > closureLimit {
		return ce32, errors.New("too many canonically equivalent strings")
	}
	for _, prefix := range prefixes {
		if t.ignorePrefix(prefix) {
			continue
		}
		for _, s := range strs {
			if t.ignoreString(s) || prefix == nfdPrefix && s == nfdString {
				continue
			}
			ce32 = t.addIfDifferent(prefix, s, ces, ce32)
		}
	}
	return ce32, nil
}

// addTailComposites maps the strings that compose the last starter of
// nfdString with combining marks after it, as addTailComposites does.
func (t *tailor) addTailComposites(nfdPrefix, nfdString string) error {
	r := []rune(nfdString)
	indexAfterLastStarter := len(r)
	var lastStarter rune
	for {
		if indexAfterLastStarter == 0 {
			// No starter.
			return nil
		}
		lastStarter = r[indexAfterLastStarter-1]
		if t.norm.ccc[lastStarter] == 0 {
			break
		}
		indexAfterLastStarter--
	}
	if isJamoL(lastStarter) {
		return nil
	}
	for _, composite := range t.norm.canonStartSet(lastStarter) {
		decomp := []rune(t.norm.Decomposition(composite))
		newNFDString, newString, ok := t.mergeCompositeIntoString(
			r, indexAfterLastStarter, composite, decomp)
		if !ok {
			continue
		}
		newCEs := t.b.getCEs(nfdPrefix, newNFDString, nil)
		if len(newCEs) > collation.MaxExpansionLength {
			continue
		}
		ce32 := t.addIfDifferent(nfdPrefix, newString, newCEs, collation.UnassignedCE32)
		if ce32 != collation.UnassignedCE32 {
			_, err := t.addOnlyClosure(nfdPrefix, newNFDString, newCEs, ce32)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeCompositeIntoString returns the NFD and the FCD string with composite
// in place of the last starter of nfdString and some of the marks after it,
// if composite combines with all of its own marks.
func (t *tailor) mergeCompositeIntoString(nfdString []rune, indexAfterLastStarter int,
	composite rune, decomp []rune,
) (newNFDString, newString string, ok bool) {
	if len(decomp) == 1 {
		// A singleton.
		return "", "", false
	}
	if slices.Equal(nfdString[indexAfterLastStarter:], decomp[1:]) {
		// The composite's own string, which closure maps.
		return "", "", false
	}
	nfd := slices.Clone(nfdString[:indexAfterLastStarter])
	str := append(slices.Clone(nfdString[:indexAfterLastStarter-1]), composite)
	sourceIndex := indexAfterLastStarter
	decompIndex := 1
	sourceChar := rune(-1)
	var sourceCC, decompCC uint8
	for {
		if sourceChar < 0 {
			if sourceIndex >= len(nfdString) {
				break
			}
			sourceChar = nfdString[sourceIndex]
			sourceCC = t.norm.ccc[sourceChar]
		}
		if decompIndex >= len(decomp) {
			break
		}
		decompChar := decomp[decompIndex]
		decompCC = t.norm.ccc[decompChar]
		switch {
		case decompCC == 0:
			// The composite's marks include a starter.
			return "", "", false
		case sourceCC < decompCC:
			// The composite's mark would have to come after that of nfdString.
			return "", "", false
		case decompCC < sourceCC:
			nfd = append(nfd, decompChar)
			decompIndex++
		case decompChar != sourceChar:
			return "", "", false
		default:
			nfd = append(nfd, decompChar)
			decompIndex++
			sourceIndex++
			sourceChar = -1
		}
	}
	if sourceChar >= 0 {
		// Marks of nfdString remain.
		if sourceCC < decompCC {
			return "", "", false
		}
		nfd = append(nfd, nfdString[sourceIndex:]...)
		str = append(str, nfdString[sourceIndex:]...)
	} else if decompIndex < len(decomp) {
		// Marks of the composite remain.
		nfd = append(nfd, decomp[decompIndex:]...)
	}
	return string(nfd), string(str), true
}

func (t *tailor) ignorePrefix(s string) bool { return !t.norm.IsFCD(s) }

func (t *tailor) ignoreString(s string) bool {
	c, _ := utf8.DecodeRuneInString(s)
	return !t.norm.IsFCD(s) || collation.HangulBase <= c && c <= collation.HangulEnd
}

// closeOverComposites maps the composites to the CEs of their
// decompositions where those differ from their own.
func (t *tailor) closeOverComposites() {
	for _, c := range t.norm.Decomposed {
		ces := t.b.getCEs("", t.norm.decomp[c], t.ces[:0])
		t.ces = ces
		if len(ces) > collation.MaxExpansionLength {
			continue
		}
		t.addIfDifferent("", string(c), ces, collation.UnassignedCE32)
	}
}

// addIfDifferent maps prefix|s to ces unless it maps to them already,
// and returns the CE32 of ces, encoding them if ce32 is UnassignedCE32.
func (t *tailor) addIfDifferent(prefix, s string, ces []uint64, ce32 uint32) uint32 {
	old := t.b.getCEs(prefix, s, nil)
	if !slices.Equal(ces, old) {
		if ce32 == collation.UnassignedCE32 {
			ce32 = t.b.encodeCEs(ces)
		}
		t.b.addMapping(prefix, s, ce32)
	}
	return ce32
}

// makeTailoredCEs replaces the tailored nodes with their CEs.
func (t *tailor) makeTailoredCEs() error {
	for _, i := range t.rootPrimaryIndexes {
		node := t.nodes[i]
		p := weight32FromNode(node)
		var s uint32
		if p != 0 {
			s = collation.CommonWeight16
		}
		ter := s
		var q uint32
		pIsTailored, sIsTailored, tIsTailored := false, false, false
		pIndex := 0
		if p != 0 {
			pIndex = t.elements.findPrimary(p)
		}
		var primaries, secondaries, tertiaries *weights
		next := nextIndex(node)
		for next != 0 {
			i := next
			node = t.nodes[i]
			next = nextIndex(node)
			strength := strengthFromNode(node)
			if strength == collation.Quaternary {
				if q == 3 {
					return errors.New("quaternary tailoring gap too small")
				}
				q++
			} else {
				switch {
				case strength == collation.Tertiary && isTailoredNode(node):
					if !tIsTailored {
						n := countTailoredNodes(t.nodes, next, collation.Tertiary) + 1
						var limit uint32
						switch {
						case ter == 0:
							// Gap at the start of the tertiary CEs.
							ter = t.elements.tertiaryBoundary() - 0x100
							limit = t.elements.firstTertiaryCE() &
								collation.OnlyTertiaryMask
						case !pIsTailored && !sIsTailored:
							limit = t.elements.tertiaryAfter(pIndex, s, ter)
						case ter == collation.BeforeWeight16:
							limit = collation.CommonWeight16
						default:
							limit = t.elements.tertiaryBoundary()
						}
						tertiaries = newTertiaryWeights()
						if !tertiaries.alloc(ter, limit, n) {
							return errors.New("tertiary tailoring gap too small")
						}
						tIsTailored = true
					}
					ter = tertiaries.next()
				case strength == collation.Tertiary:
					ter = weight16FromNode(node)
					tIsTailored = false
				default:
					switch {
					case strength == collation.Secondary && isTailoredNode(node):
						if !sIsTailored {
							n := countTailoredNodes(t.nodes, next, collation.Secondary)
							n++
							var limit uint32
							switch {
							case s == 0:
								// Gap at the start of the secondary CEs.
								s = t.elements.secondaryBoundary() - 0x100
								limit = t.elements.firstSecondaryCE() >> 16
							case !pIsTailored:
								limit = t.elements.secondaryAfter(pIndex, s)
							case s == collation.BeforeWeight16:
								limit = collation.CommonWeight16
							default:
								limit = t.elements.secondaryBoundary()
							}
							if s == collation.CommonWeight16 {
								// Above the range of compressed common weights.
								s = t.elements.lastCommonSecondary()
							}
							secondaries = newSecondaryWeights()
							if !secondaries.alloc(s, limit, n) {
								return errors.New("secondary tailoring gap too small")
							}
							sIsTailored = true
						}
						s = secondaries.next()
					case strength == collation.Secondary:
						s = weight16FromNode(node)
						sIsTailored = false
					default:
						// A tailored primary node.
						if !pIsTailored {
							n := countTailoredNodes(t.nodes, next, collation.Primary) + 1
							compressible := t.base.IsCompressiblePrimary(p)
							limit := t.elements.primaryAfter(p, pIndex, compressible)
							primaries = newPrimaryWeights(compressible)
							if !primaries.alloc(p, limit, n) {
								return errors.New("primary tailoring gap too small")
							}
							pIsTailored = true
						}
						p = primaries.next()
						s = collation.CommonWeight16
						sIsTailored = false
					}
					ter = 0
					if s != 0 {
						ter = collation.CommonWeight16
					}
					tIsTailored = false
				}
				q = 0
			}
			if isTailoredNode(node) {
				t.nodes[i] = uint64(p)<<32 | uint64(s)<<16 | uint64(ter) | uint64(q)<<6
			}
		}
	}
	return nil
}

// countTailoredNodes counts the tailored nodes at strength from index i
// up to a root node at strength or a stronger node.
func countTailoredNodes(nodes []uint64, i, strength int) int {
	n := 0
	for i != 0 {
		node := nodes[i]
		if strengthFromNode(node) < strength {
			break
		}
		if strengthFromNode(node) == strength {
			if !isTailoredNode(node) {
				break
			}
			n++
		}
		i = nextIndex(node)
	}
	return n
}

// ceFinalizer replaces temporary CEs with the CEs of their nodes.
type ceFinalizer []uint64

func (f ceFinalizer) modifyCE32(ce32 uint32) uint64 {
	if isTempCE32(ce32) {
		// The case bits are in the low byte of the CE32.
		return f[indexFromTempCE32(ce32)] | uint64(ce32&0xc0)<<8
	}
	return noCE
}

func (f ceFinalizer) modifyCE(ce uint64) uint64 {
	if isTempCE(ce) {
		return f[indexFromTempCE(ce)] | ce&0xc000
	}
	return noCE
}

// finalizeCEs copies the mappings to a new builder with the final CEs.
func (t *tailor) finalizeCEs() {
	b := newTailoringBuilder(t.norm, t.base)
	b.copyFrom(t.b, ceFinalizer(t.nodes))
	b.modified = t.b.modified
	t.b = b
}
