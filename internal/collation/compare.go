package collation

import (
	"errors"
	"unicode/utf8"
)

// Strengths, as ICU numbers them.
const (
	Primary    = 0
	Secondary  = 1
	Tertiary   = 2
	Quaternary = 3
	Identical  = 15
)

// Options bits of [Settings], as in CollationSettings.
const (
	CheckFCD          = 1
	Numeric           = 2
	Shifted           = 4
	AlternateMask     = 0xc
	MaxVariableShift  = 4
	MaxVariableMask   = 0x70
	UpperFirst        = 0x100
	CaseFirst         = 0x200
	CaseFirstAndUpper = CaseFirst | UpperFirst
	CaseLevel         = 0x400
	BackwardSecondary = 0x800
	StrengthShift     = 12
	StrengthMask      = 0xf000
)

// The special groups of [Settings.MaxVariable] and [Settings.SetReordering],
// which index [Root.SpecialIndex].
const (
	GroupSpace = iota
	GroupPunct
	GroupSymbol
	GroupCurrency
	GroupDigit
	// numSpecialGroups is MAX_NUM_SPECIAL_REORDER_CODES.
	numSpecialGroups = 8
	// The reserved ranges before and after Latin.
	GroupReservedBeforeLatin = 14
	GroupReservedAfterLatin  = 15
)

// DefaultOptions are tertiary strength with punctuation as the maximum
// variable group.
const DefaultOptions = Tertiary<<StrengthShift | GroupPunct<<MaxVariableShift

// Settings are the options of a collator.
type Settings struct {
	Options     uint32
	VariableTop uint32
	// ReorderTable maps primary lead bytes, or is nil without reordering.
	// It has 0 for lead bytes that ReorderRanges split.
	ReorderTable     *[256]byte
	ReorderRanges    []uint32
	MinHighNoReorder uint32
}

// Strength returns the strength of the options.
func (s *Settings) Strength() int { return int(s.Options >> StrengthShift) }

// SetStrength sets the strength.
func (s *Settings) SetStrength(strength int) {
	s.Options = s.Options&^StrengthMask | uint32(strength)<<StrengthShift
}

// SetFlag sets or clears an option bit.
func (s *Settings) SetFlag(bit uint32, on bool) {
	if on {
		s.Options |= bit
	} else {
		s.Options &^= bit
	}
}

// MaxVariable returns the last group of variable CEs.
func (s *Settings) MaxVariable() int {
	return int(s.Options&MaxVariableMask) >> MaxVariableShift
}

// SetMaxVariable sets the last group of variable CEs.
func (s *Settings) SetMaxVariable(r *Root, group int) {
	s.Options = s.Options&^MaxVariableMask | uint32(group)<<MaxVariableShift
	s.VariableTop = r.LastPrimaryForGroup(group)
}

// SetCaseFirst sets caseFirst off (0), lower (CaseFirst) or upper
// (CaseFirstAndUpper).
func (s *Settings) SetCaseFirst(v uint32) {
	s.Options = s.Options&^CaseFirstAndUpper | v
}

func (s *Settings) tertiaryMask() uint32 {
	// Case bits are part of the tertiary weight if caseFirst is on and
	// caseLevel is off.
	if s.Options&(CaseLevel|CaseFirst) == CaseFirst {
		return CaseAndTertiaryMask
	}
	return OnlyTertiaryMask
}

func (s *Settings) sortsTertiaryUpperCaseFirst() bool {
	return s.Options&(CaseLevel|CaseFirstAndUpper) == CaseFirstAndUpper
}

func (s *Settings) reorder(p uint32) uint32 {
	b := s.ReorderTable[p>>24]
	if b != 0 || p <= NoCEPrimary {
		return uint32(b)<<24 | p&0xffffff
	}
	if p >= s.MinHighNoReorder {
		return p
	}
	// Round up p so that its lower 16 bits are at least any offset, and compare
	// it with the (limit, offset) pairs.
	q := p | 0xffff
	i := 0
	for q >= s.ReorderRanges[i] {
		i++
	}
	return p + s.ReorderRanges[i]<<24
}

// Compare compares a and b, as RuleBasedCollator::doCompare does.
func Compare(d *Data, s *Settings, a, b string) int {
	if a == b {
		return 0
	}
	numeric := s.Options&Numeric != 0
	if s.Options&CheckFCD != 0 {
		a, b = d.Norm.fcd(a), d.Norm.fcd(b)
	}
	start := equalPrefix(d, a, b, numeric)
	var left, right Iterator
	left.Reset(d, a, start, numeric)
	right.Reset(d, b, start, numeric)
	r, anyVariable := comparePrimary(&left, &right, s)
	if r != 0 {
		return r
	}
	if start > 0 && s.Options&(AlternateMask|BackwardSecondary) != 0 {
		// Below the primary level, the prefix matters: a variable CE at its end
		// shifts the ignorables after it, and backward secondary weights end with
		// those of the prefix.
		left.Reset(d, a, 0, numeric)
		right.Reset(d, b, 0, numeric)
		_, anyVariable = comparePrimary(&left, &right, s)
	}
	r = compareSecondaryToQuaternary(&left, &right, s, anyVariable)
	if r != 0 || s.Strength() < Identical {
		return r
	}
	return compareNFD(d.Norm, d.Norm.fcd(a[start:]), d.Norm.fcd(b[start:]))
}

// equalPrefix returns the length of the prefix of a and b that has the same CEs
// in both, whatever follows it.
func equalPrefix(d *Data, a, b string, numeric bool) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	for i > 0 && (i < len(a) && !utf8.RuneStart(a[i]) ||
		i < len(b) && !utf8.RuneStart(b[i])) {
		i--
	}
	if i == 0 {
		return 0
	}
	unsafe := func(s string) bool {
		if i == len(s) {
			return false
		}
		c, _ := decodeRune(s[i:])
		return d.IsUnsafeBackward(c, numeric)
	}
	if unsafe(a) || unsafe(b) {
		// Back up to the start of the contraction or of the combining sequence.
		for i > 0 {
			c, size := decodeLastRune(a[:i])
			i -= size
			if !d.IsUnsafeBackward(c, numeric) {
				break
			}
		}
	}
	return i
}

// fcd returns s, or its NFD if s isn't FCD.
func (n *Norm) fcd(s string) string {
	if n.IsFCD(s) {
		return s
	}
	return string(n.AppendNFD(nil, s))
}

// compareNFD compares the code points of the NFD of a and b, which must be FCD,
// with U+FFFE first, as compareNFDIter does.
func compareNFD(n *Norm, a, b string) int {
	var left, right nfdIter
	left.s, right.s = a, b
	for {
		l, r := left.next(), right.next()
		if l == r {
			if l < 0 {
				return 0
			}
			continue
		}
		l, r = left.decomposed(n, l), right.decomposed(n, r)
		if l != r {
			if l < r {
				return -1
			}
			return 1
		}
	}
}

type nfdIter struct {
	s      string
	decomp string
}

func (it *nfdIter) next() rune {
	if it.decomp != "" {
		c, n := utf8.DecodeRuneInString(it.decomp)
		it.decomp = it.decomp[n:]
		return c
	}
	if it.s == "" {
		return -1
	}
	c, n := decodeRune(it.s)
	it.s = it.s[n:]
	return c
}

// decomposed returns the first code point of the decomposition of c, which
// next returned, and -2 at the end and -1 for U+FFFE.
func (it *nfdIter) decomposed(n *Norm, c rune) rune {
	switch {
	case c < 0:
		return -2
	case c == 0xfffe:
		return -1
	case it.decomp != "":
		return c
	}
	d := n.Decomposition(c)
	if d == "" {
		return c
	}
	c, size := utf8.DecodeRuneInString(d)
	it.decomp = d[size:]
	return c
}

// comparePrimary compares the primary weights of left and right, as
// CollationCompare does, and reports whether any CE up to the difference is variable.
func comparePrimary(left, right *Iterator, s *Settings) (r int, anyVariable bool) {
	var variableTop uint32
	if s.Options&AlternateMask != 0 {
		// Plus 1, so that "<" works and primary ignorables are out early.
		variableTop = s.VariableTop + 1
	}
	for {
		lp := nextPrimary(left, variableTop, &anyVariable)
		rp := nextPrimary(right, variableTop, &anyVariable)
		if lp != rp {
			if s.ReorderTable != nil {
				lp, rp = s.reorder(lp), s.reorder(rp)
			}
			return cmp32(lp, rp), anyVariable
		}
		if lp == NoCEPrimary {
			return 0, anyVariable
		}
	}
}

// compareSecondaryToQuaternary compares the other weights of left and right,
// whose CEs [comparePrimary] has read, as CollationCompare does.
func compareSecondaryToQuaternary(
	left, right *Iterator, s *Settings, anyVariable bool,
) int {
	options, strength := s.Options, s.Strength()
	if strength >= Secondary {
		if options&BackwardSecondary == 0 {
			if r := compareSecondary(left, right); r != 0 {
				return r
			}
		} else if r := compareBackwardSecondary(left, right); r != 0 {
			return r
		}
	}
	if options&CaseLevel != 0 {
		if r := compareCaseLevel(left, right, strength, options); r != 0 {
			return r
		}
	}
	if strength <= Secondary {
		return 0
	}
	tertiaryMask := s.tertiaryMask()
	li, ri := 0, 0
	var anyQuaternaries uint32
	for {
		var lLower32, lt uint32
		for lt == 0 {
			lLower32 = uint32(left.CE(li))
			li++
			anyQuaternaries |= lLower32
			lt = lLower32 & tertiaryMask
		}
		var rLower32, rt uint32
		for rt == 0 {
			rLower32 = uint32(right.CE(ri))
			ri++
			anyQuaternaries |= rLower32
			rt = rLower32 & tertiaryMask
		}
		if lt != rt {
			if s.sortsTertiaryUpperCaseFirst() {
				// Keep NoCE below real weights, and keep the uppercase of tertiary
				// CEs (0.0.ut) above that of primary and secondary CEs.
				lt = upperFirst(lt, lLower32)
				rt = upperFirst(rt, rLower32)
			}
			return cmp32(lt, rt)
		}
		if lt == NoCEWeight16 {
			break
		}
	}
	if strength <= Tertiary {
		return 0
	}
	if !anyVariable && anyQuaternaries&0xc0 == 0 {
		return 0
	}
	li, ri = 0, 0
	for {
		lq := quaternary(left, &li)
		rq := quaternary(right, &ri)
		if lq != rq {
			if s.ReorderTable != nil {
				lq, rq = s.reorder(lq), s.reorder(rq)
			}
			return cmp32(lq, rq)
		}
		if lq == NoCEPrimary {
			return 0
		}
	}
}

// nextPrimary returns the next primary weight that isn't ignorable,
// and stores variable CEs with only their primary weight.
func nextPrimary(it *Iterator, variableTop uint32, anyVariable *bool) uint32 {
	for {
		ce := it.Next()
		p := uint32(ce >> 32)
		if p < variableTop && p > MergeSeparatorPrimary {
			// Shift the variable CE to the quaternary level, and ignore the primary
			// ignorables after it.
			*anyVariable = true
			for {
				it.SetCurrentCE(ce & 0xffffffff00000000)
				for {
					ce = it.Next()
					p = uint32(ce >> 32)
					if p != 0 {
						break
					}
					it.SetCurrentCE(0)
				}
				if p >= variableTop || p <= MergeSeparatorPrimary {
					break
				}
			}
		}
		if p != 0 {
			return p
		}
	}
}

func compareSecondary(left, right *Iterator) int {
	li, ri := 0, 0
	for {
		var ls, rs uint32
		for ls == 0 {
			ls = uint32(left.CE(li)) >> 16
			li++
		}
		for rs == 0 {
			rs = uint32(right.CE(ri)) >> 16
			ri++
		}
		if ls != rs {
			return cmp32(ls, rs)
		}
		if ls == NoCEWeight16 {
			return 0
		}
	}
}

// compareBackwardSecondary compares the secondary weights backwards within
// the segments between merge separators.
func compareBackwardSecondary(left, right *Iterator) int {
	ls, rs := 0, 0
	for {
		var p uint32
		ll := ls
		for {
			p = uint32(left.CE(ll) >> 32)
			if p <= MergeSeparatorPrimary && p != 0 {
				break
			}
			ll++
		}
		rl := rs
		for {
			p = uint32(right.CE(rl) >> 32)
			if p <= MergeSeparatorPrimary && p != 0 {
				break
			}
			rl++
		}
		li, ri := ll, rl
		for {
			var lsec, rsec uint32
			for lsec == 0 && li > ls {
				li--
				lsec = uint32(left.CE(li)) >> 16
			}
			for rsec == 0 && ri > rs {
				ri--
				rsec = uint32(right.CE(ri)) >> 16
			}
			if lsec != rsec {
				return cmp32(lsec, rsec)
			}
			if lsec == 0 {
				break
			}
		}
		// Both strings have as many merge separators, or the primary weights
		// would differ.
		if p == NoCEPrimary {
			return 0
		}
		ls, rs = ll+1, rl+1
	}
}

func compareCaseLevel(left, right *Iterator, strength int, options uint32) int {
	li, ri := 0, 0
	for {
		var lc, lLower32, rc uint32
		if strength == Primary {
			// Ignore the case weights of primary ignorables, so that ä isn't
			// greater than a, and of variable CEs, which have only primary weights.
			for {
				ce := left.CE(li)
				li++
				lc = uint32(ce)
				if ce>>32 != 0 && lc != 0 {
					break
				}
			}
			lLower32 = lc
			lc &= CaseMask
			for {
				ce := right.CE(ri)
				ri++
				rc = uint32(ce)
				if ce>>32 != 0 && rc != 0 {
					break
				}
			}
			rc &= CaseMask
		} else {
			// Ignore the case weights of secondary ignorables, turning 0.0.ut into
			// 0.0.0.t, as LDML specifies.
			for lc <= 0xffff {
				lc = uint32(left.CE(li))
				li++
			}
			lLower32 = lc
			lc &= CaseMask
			for rc <= 0xffff {
				rc = uint32(right.CE(ri))
				ri++
			}
			rc &= CaseMask
		}
		if lc != rc {
			if options&UpperFirst == 0 {
				return cmp32(lc, rc)
			}
			return cmp32(rc, lc)
		}
		if lLower32>>16 == NoCEWeight16 {
			return 0
		}
	}
}

func upperFirst(t, lower32 uint32) uint32 {
	if t <= NoCEWeight16 {
		return t
	}
	if lower32 > 0xffff {
		return t ^ 0xc000
	}
	return t + 0x4000
}

// quaternary returns the next quaternary weight from index *i on.
func quaternary(it *Iterator, i *int) uint32 {
	for {
		ce := it.CE(*i)
		*i++
		q := uint32(ce) & 0xffff
		if q <= NoCEWeight16 {
			// A variable primary weight, completely ignorable, or NoCE.
			q = uint32(ce >> 32)
		} else {
			// The quaternary weight of a regular CE is in bits 7..6.
			q |= 0xffffff3f
		}
		if q != 0 {
			return q
		}
	}
}

func cmp32(a, b uint32) int {
	if a < b {
		return -1
	}
	return 1
}

// LastPrimaryForGroup returns the last primary weight of a special group.
func (r *Root) LastPrimaryForGroup(group int) uint32 {
	i := int(r.SpecialIndex[group])
	if i == 0 {
		return 0
	}
	return uint32(r.ScriptStarts[i+1])<<16 - 1
}

// errReorder reports reorder codes that repeat or that need more lead bytes
// than there are.
var errReorder = errors.New("collation: invalid reorder codes")

// SetReordering reorders the groups of codes: script codes such as Latn,
// "others" for the remaining scripts, and the special groups space, punct,
// symbol, currency and digit. It calls makeReorderRanges.
func (s *Settings) SetReordering(r *Root, codes []string) error {
	s.ReorderTable, s.ReorderRanges, s.MinHighNoReorder = nil, nil, 0
	if len(codes) == 0 || len(codes) == 1 && codes[0] == "others" {
		return nil
	}
	ranges, err := r.makeReorderRanges(codes, false)
	if err != nil || len(ranges) == 0 {
		return err
	}
	// ranges has at least two (limit, offset) pairs. The first offset is 0,
	// the last isn't.
	s.MinHighNoReorder = ranges[len(ranges)-1] & 0xffff0000
	// The lead byte permutation has 0 for lead bytes with a range boundary
	// in their middle.
	var table [256]byte
	b := 0
	firstSplit := -1
	for i, pair := range ranges {
		limit1 := int(pair >> 24)
		for b < limit1 {
			table[b] = byte(b + int(pair))
			b++
		}
		if pair&0xff0000 != 0 {
			table[limit1] = 0
			b = limit1 + 1
			if firstSplit < 0 {
				firstSplit = i
			}
		}
	}
	for ; b <= 0xff; b++ {
		table[b] = byte(b)
	}
	s.ReorderTable = &table
	if firstSplit >= 0 {
		s.ReorderRanges = ranges[firstSplit:]
	}
	return nil
}

// scriptIndex returns the index in ScriptStarts of a reorder code, or 0.
func (r *Root) scriptIndex(code string) int {
	if g := specialGroup(code); g >= 0 {
		return int(r.SpecialIndex[g])
	}
	return r.ScriptIndex(code)
}

func specialGroup(code string) int {
	switch code {
	case "space":
		return GroupSpace
	case "punct":
		return GroupPunct
	case "symbol":
		return GroupSymbol
	case "currency":
		return GroupCurrency
	case "digit":
		return GroupDigit
	}
	return -1
}

func (r *Root) makeReorderRanges(codes []string, latinMustMove bool) ([]uint32, error) {
	starts := r.ScriptStarts
	// table maps each group to a new lead byte, with 0xff for "don't care"
	// in the reserved ranges.
	table := make([]byte, len(starts))
	if i := int(r.SpecialIndex[GroupReservedBeforeLatin]); i != 0 {
		table[i] = 0xff
	}
	if i := int(r.SpecialIndex[GroupReservedAfterLatin]); i != 0 {
		table[i] = 0xff
	}
	// The special low and high lead bytes never move.
	lowStart := int(starts[1])
	highLimit := int(starts[len(starts)-1])
	var specials uint32
	for _, c := range codes {
		if g := specialGroup(c); g >= 0 {
			specials |= 1 << g
		}
	}
	// Start with the special groups that the codes don't name.
	for g := range numSpecialGroups {
		if i := int(r.SpecialIndex[g]); i != 0 && specials&(1<<g) == 0 {
			lowStart = r.addLowScriptRange(table, i, lowStart)
		}
	}
	// Skip the reserved range before Latin if Latin comes first,
	// so that it stays.
	skippedReserved := 0
	if specials == 0 && codes[0] == "Latn" && !latinMustMove {
		start := int(starts[r.ScriptIndex("Latn")])
		skippedReserved = start - lowStart
		lowStart = start
	}
	hasReorderToEnd := false
	n := len(codes)
	for i := 0; i < n; {
		code := codes[i]
		i++
		if code == "others" {
			// The remaining codes go to the top.
			hasReorderToEnd = true
			for i < n {
				n--
				code = codes[n]
				if code == "others" {
					return nil, errReorder
				}
				index := r.scriptIndex(code)
				if index == 0 {
					continue
				}
				if table[index] != 0 {
					return nil, errReorder
				}
				highLimit = r.addHighScriptRange(table, index, highLimit)
			}
			break
		}
		index := r.scriptIndex(code)
		if index == 0 {
			continue
		}
		if table[index] != 0 {
			return nil, errReorder
		}
		lowStart = r.addLowScriptRange(table, index, lowStart)
	}
	// The remaining groups go into the middle.
	for i := 1; i < len(starts)-1; i++ {
		if table[i] != 0 {
			continue
		}
		start := int(starts[i])
		if !hasReorderToEnd && start > lowStart {
			// The group need not move.
			lowStart = start
		}
		lowStart = r.addLowScriptRange(table, i, lowStart)
	}
	if lowStart > highLimit {
		if lowStart-skippedReserved&0xff00 <= highLimit {
			return r.makeReorderRanges(codes, true)
		}
		return nil, errReorder
	}
	// Each range is its limit in the upper 16 bits and the signed offset of its
	// lead byte in the lower 16 bits.
	var ranges []uint32
	offset := 0
	for i := 1; ; i++ {
		nextOffset := offset
		for ; i < len(starts)-1; i++ {
			if b := table[i]; b != 0xff {
				nextOffset = int(b) - int(starts[i]>>8)
				if nextOffset != offset {
					break
				}
			}
		}
		if offset != 0 || i < len(starts)-1 {
			ranges = append(ranges, uint32(starts[i])<<16|uint32(offset)&0xffff)
		}
		if i == len(starts)-1 {
			break
		}
		offset = nextOffset
	}
	return ranges, nil
}

func (r *Root) addLowScriptRange(table []byte, index, lowStart int) int {
	start := int(r.ScriptStarts[index])
	if start&0xff < lowStart&0xff {
		lowStart += 0x100
	}
	table[index] = byte(lowStart >> 8)
	limit := int(r.ScriptStarts[index+1])
	return (lowStart&0xff00 + (limit&0xff00 - start&0xff00)) | limit&0xff
}

func (r *Root) addHighScriptRange(table []byte, index, highLimit int) int {
	limit := int(r.ScriptStarts[index+1])
	if limit&0xff > highLimit&0xff {
		highLimit -= 0x100
	}
	start := int(r.ScriptStarts[index])
	highLimit = (highLimit&0xff00 - (limit&0xff00 - start&0xff00)) | start&0xff
	table[index] = byte(highLimit >> 8)
	return highLimit
}
