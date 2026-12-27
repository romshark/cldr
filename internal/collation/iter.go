package collation

import "unicode/utf8"

// Iterator returns the CEs of a text, as CollationIterator and
// UTF8CollationIterator do. The text must be FCD unless the data needs no
// normalization, as with ICU's default of normalization off.
type Iterator struct {
	data    *Data
	s       string
	pos     int
	numeric bool
	// n counts the CEs, the first in buf and the others in more. Without
	// a slice of buf, an Iterator can stay on the stack.
	n int
	// cesIndex is the index of the next CE to return.
	cesIndex int
	skipped  *skippedState
	more     []uint64
	buf      [40]uint64
}

// Reset starts an iterator over s from the byte offset pos. Prefixes may match
// text before pos.
func (it *Iterator) Reset(d *Data, s string, pos int, numeric bool) {
	it.data, it.s, it.pos, it.numeric = d, s, pos, numeric
	it.clearCEs()
	if it.skipped != nil {
		it.skipped.clear()
	}
}

func (it *Iterator) clearCEs() {
	it.n, it.cesIndex = 0, 0
	it.more = it.more[:0]
}

func (it *Iterator) clearCEsIfNoneRemaining() {
	if it.cesIndex == it.n {
		it.clearCEs()
	}
}

// CE returns the CE at index i, which [Iterator.Next] returned.
func (it *Iterator) CE(i int) uint64 {
	if i < len(it.buf) {
		return it.buf[i]
	}
	return it.more[i-len(it.buf)]
}

// SetCurrentCE replaces the CE that [Iterator.Next] returned last.
func (it *Iterator) SetCurrentCE(ce uint64) {
	if i := it.cesIndex - 1; i < len(it.buf) {
		it.buf[i] = ce
	} else {
		it.more[i-len(it.buf)] = ce
	}
}

func (it *Iterator) appendCE(ce uint64) {
	if it.n < len(it.buf) {
		it.buf[it.n] = ce
	} else {
		it.more = append(it.more, ce)
	}
	it.n++
}

// Next returns the next CE, or NoCE at the end.
func (it *Iterator) Next() uint64 {
	if it.cesIndex < it.n {
		ce := it.CE(it.cesIndex)
		it.cesIndex++
		return ce
	}
	c, ce32 := it.nextCE32()
	t := ce32 & 0xff
	if t < SpecialCE32LowByte {
		return it.add(CEFromSimpleCE32(ce32))
	}
	d := it.data
	if t == SpecialCE32LowByte {
		if c < 0 {
			return it.add(NoCE)
		}
		d = d.Base
		ce32 = d.CE32(c)
		t = ce32 & 0xff
		if t < SpecialCE32LowByte {
			return it.add(CEFromSimpleCE32(ce32))
		}
	}
	if t == LongPrimaryCE32LowByte {
		return it.add(uint64(ce32-t)<<32 | CommonSecAndTerCE)
	}
	it.appendCEs(d, c, ce32)
	ce := it.CE(it.cesIndex)
	it.cesIndex++
	return ce
}

func (it *Iterator) add(ce uint64) uint64 {
	it.appendCE(ce)
	it.cesIndex++
	return ce
}

// FetchAll appends the CEs before NoCE to ces.
func (it *Iterator) FetchAll(ces []uint64) []uint64 {
	for it.Next() != NoCE {
		it.cesIndex = it.n
	}
	for i := range it.n - 1 {
		ces = append(ces, it.CE(i))
	}
	return ces
}

// FetchCEs appends the nonzero CEs of s from the byte offset start to ces,
// without numeric collation, as DataBuilderCollationIterator does. Prefixes
// may match text before start.
func (it *Iterator) FetchCEs(d *Data, s string, start int, ces []uint64) []uint64 {
	it.Reset(d, s, start, false)
	for {
		c := it.nextCodePoint()
		if c < 0 {
			return ces
		}
		it.clearCEs()
		d := it.data
		ce32 := d.CE32(c)
		if ce32 == FallbackCE32 {
			d = d.Base
			ce32 = d.CE32(c)
		}
		it.appendCEs(d, c, ce32)
		for i := range it.n {
			if ce := it.CE(i); ce != 0 {
				ces = append(ces, ce)
			}
		}
	}
}

// nextCE32 returns the next code point and its CE32, or -1 and FallbackCE32
// at the end. Ill-formed UTF-8 is U+FFFD.
func (it *Iterator) nextCE32() (rune, uint32) {
	c := it.nextCodePoint()
	if c < 0 {
		return -1, FallbackCE32
	}
	return c, it.data.CE32(c)
}

func (it *Iterator) nextCodePoint() rune {
	if it.pos >= len(it.s) {
		return -1
	}
	if b := it.s[it.pos]; b < utf8.RuneSelf {
		it.pos++
		return rune(b)
	}
	c, n := decodeRune(it.s[it.pos:])
	it.pos += n
	return c
}

func (it *Iterator) previousCodePoint() rune {
	if it.pos <= 0 {
		return -1
	}
	c, n := decodeLastRune(it.s[:it.pos])
	it.pos -= n
	return c
}

func (it *Iterator) forward(n int) {
	for ; n > 0 && it.pos < len(it.s); n-- {
		_, size := decodeRune(it.s[it.pos:])
		it.pos += size
	}
}

func (it *Iterator) backward(n int) {
	for ; n > 0 && it.pos > 0; n-- {
		_, size := decodeLastRune(it.s[:it.pos])
		it.pos -= size
	}
}

// dataCE32 returns the CE32 of c in the tailoring, which may fall back.
func (it *Iterator) dataCE32(c rune) uint32 { return it.data.CE32(c) }

// appendCEs appends the CEs of ce32, the CE32 of c in d, or of a Jamo if c < 0.
func (it *Iterator) appendCEs(d *Data, c rune, ce32 uint32) {
	for IsSpecialCE32(ce32) {
		switch Tag(ce32) {
		case FallbackTag, reservedTag3, LeadSurrogateTag:
			panic("collation: invalid CE32")
		case LongPrimaryTag:
			it.appendCE(uint64(ce32&0xffffff00)<<32 | CommonSecAndTerCE)
			return
		case LongSecondaryTag:
			it.appendCE(uint64(ce32 & 0xffffff00))
			return
		case LatinExpansionTag:
			it.appendCE(LatinCE0(ce32))
			it.appendCE(LatinCE1(ce32))
			return
		case Expansion32Tag:
			i, n := Index(ce32), Length(ce32)
			for _, ce32 := range d.CE32s[i : i+n] {
				it.appendCE(CEFromCE32(ce32))
			}
			return
		case ExpansionTag:
			i, n := Index(ce32), Length(ce32)
			for _, ce := range d.CEs[i : i+n] {
				it.appendCE(ce)
			}
			return
		case BuilderDataTag:
			if ce32&BuilderJamo != 0 {
				c = rune(Index(ce32))
			}
			ce32 = it.data.Builder(c, ce32)
			if ce32 == FallbackCE32 {
				d = it.data.Base
				ce32 = d.CE32(c)
			}
		case PrefixTag:
			it.backward(1)
			ce32 = it.ce32FromPrefix(d, ce32)
			it.forward(1)
		case ContractionTag:
			defaultCE32 := d.Contexts[Index(ce32)]
			var next rune
			if it.skipped == nil || it.skipped.isEmpty() {
				next = it.nextCodePoint()
				if next < 0 {
					ce32 = defaultCE32
					break
				}
				if ce32&ContractNextCCC != 0 && !d.Norm.MayHaveLCCC(next) {
					// Every suffix starts with lccc != 0, but next has lccc == 0.
					it.backward(1)
					ce32 = defaultCE32
					break
				}
			} else {
				next = it.nextSkippedCodePoint()
				if next < 0 {
					ce32 = defaultCE32
					break
				}
				if ce32&ContractNextCCC != 0 && !d.Norm.MayHaveLCCC(next) {
					it.backwardSkipped(1)
					ce32 = defaultCE32
					break
				}
			}
			ce32 = it.ce32FromContraction(d, ce32, Index(ce32)+1, defaultCE32, next)
			if ce32 == NoCE32 {
				// The CEs of a discontiguous contraction and of the skipped marks
				// are in ces already.
				return
			}
		case DigitTag:
			if it.numeric {
				it.appendNumericCEs(ce32)
				return
			}
			ce32 = d.CE32s[Index(ce32)]
		case U0000Tag:
			ce32 = d.CE32s[0]
		case HangulTag:
			jamo := d.JamoCE32s
			c -= HangulBase
			t := c % JamoTCount
			c /= JamoTCount
			v := c % JamoVCount
			c /= JamoVCount
			if ce32&HangulNoSpecialJamo != 0 {
				it.appendCE(CEFromCE32(jamo[c]))
				it.appendCE(CEFromCE32(jamo[JamoLCount+v]))
				if t != 0 {
					it.appendCE(CEFromCE32(jamo[39+t]))
				}
				return
			}
			it.appendCEs(d, -1, jamo[c])
			it.appendCEs(d, -1, jamo[JamoLCount+v])
			if t == 0 {
				return
			}
			// 39 = JamoLCount + JamoVCount - 1, since T=0 has no CE32.
			ce32 = jamo[39+t]
			c = -1
		case OffsetTag:
			it.appendCE(d.CEFromOffsetCE32(c, ce32))
			return
		case ImplicitTag:
			it.appendCE(UnassignedCE(c))
			return
		}
	}
	it.appendCE(CEFromSimpleCE32(ce32))
}

// ce32FromPrefix matches the text before the current code point against
// the prefixes of the PrefixTag CE32.
func (it *Iterator) ce32FromPrefix(d *Data, ce32 uint32) uint32 {
	i := Index(ce32)
	ce32 = d.Contexts[i]
	trie := NewContextTrie(d.Contexts, i+1)
	lookBehind := 0
	for {
		c := it.previousCodePoint()
		if c < 0 {
			break
		}
		lookBehind++
		r := trie.Next(c)
		if HasValue(r) {
			ce32 = trie.Value()
		}
		if !HasNext(r) {
			break
		}
	}
	it.forward(lookBehind)
	return ce32
}

func (it *Iterator) nextSkippedCodePoint() rune {
	if it.skipped != nil && it.skipped.hasNext() {
		return it.skipped.next()
	}
	c := it.nextCodePoint()
	if it.skipped != nil && !it.skipped.isEmpty() && c >= 0 {
		it.skipped.incBeyond()
	}
	return c
}

func (it *Iterator) backwardSkipped(n int) {
	if it.skipped != nil && !it.skipped.isEmpty() {
		n = it.skipped.backward(n)
	}
	it.backward(n)
}

// ce32FromContraction matches the text after the code point c of
// contractionCE32 against the suffixes of the trie at index i of d.Contexts.
// It returns NoCE32 if it appended the CEs of a discontiguous contraction.
func (it *Iterator) ce32FromContraction(d *Data, contractionCE32 uint32, i int,
	ce32 uint32, c rune,
) uint32 {
	// Code points read after the code point of the contraction,
	// for discontiguous contractions.
	lookAhead := 1
	// Code points read since the last match, at first only c.
	sinceMatch := 1
	suffixes := NewContextTrie(d.Contexts, i)
	if it.skipped != nil && !it.skipped.isEmpty() {
		it.skipped.saveState(&suffixes)
	}
	r := suffixes.Next(c)
	for {
		var next rune
		if HasValue(r) {
			ce32 = suffixes.Value()
			if !HasNext(r) {
				return ce32
			}
			if c = it.nextSkippedCodePoint(); c < 0 {
				return ce32
			}
			if it.skipped != nil && !it.skipped.isEmpty() {
				it.skipped.saveState(&suffixes)
			}
			sinceMatch = 1
		} else if r == NoMatch {
			return it.afterMismatch(d, contractionCE32, &suffixes, ce32, c,
				lookAhead, sinceMatch)
		} else if next = it.nextSkippedCodePoint(); next < 0 {
			return it.afterMismatch(d, contractionCE32, &suffixes, ce32, c,
				lookAhead, sinceMatch)
		} else {
			// A partial match of c isn't "a match in the table", so c may be
			// skipped in a discontiguous contraction if its ccc != 0.
			c = next
			sinceMatch++
		}
		lookAhead++
		r = suffixes.Next(c)
	}
}

// afterMismatch backs up after a mismatch of c, or a partial match at the end
// of the text, and tries a discontiguous contraction.
func (it *Iterator) afterMismatch(d *Data, contractionCE32 uint32, suffixes *ContextTrie,
	ce32 uint32, c rune, lookAhead, sinceMatch int,
) uint32 {
	// A discontiguous contraction extends a match, which needs a suffix that
	// ends with lccc != 0.
	if contractionCE32&ContractTrailingCCC != 0 &&
		(contractionCE32&ContractSingleCPNoMatch == 0 || sinceMatch < lookAhead) {
		// UCA S2.1.1 only processes non-starters right after a match.
		if sinceMatch > 1 {
			// Return to the state after the last match.
			it.backwardSkipped(sinceMatch)
			c = it.nextSkippedCodePoint()
			lookAhead -= sinceMatch - 1
			sinceMatch = 1
		}
		if d.Norm.FCD16(c) > 0xff {
			return it.ce32FromDiscontiguousContraction(d, suffixes, ce32, lookAhead, c)
		}
	}
	it.backwardSkipped(sinceMatch)
	return ce32
}

// maxSkipped limits the marks that a discontiguous contraction skips. Skipped marks
// can start contractions too, which would be quadratic time without a limit.
// In the Stream-Safe Text Format of UAX #15, no text has more than 30 in a row.
const maxSkipped = 30

// ce32FromDiscontiguousContraction follows UCA S2.1.1 to S2.1.3: it extends
// the match with the non-starters after it that aren't blocked, up to maxSkipped.
func (it *Iterator) ce32FromDiscontiguousContraction(d *Data, suffixes *ContextTrie,
	ce32 uint32, lookAhead int, c rune,
) uint32 {
	fcd16 := d.Norm.FCD16(c)
	next := it.nextSkippedCodePoint()
	if next < 0 {
		it.backwardSkipped(1)
		return ce32
	}
	lookAhead++
	prevCC := uint8(fcd16)
	fcd16 = d.Norm.FCD16(next)
	if fcd16 <= 0xff {
		// next is a starter.
		it.backwardSkipped(2)
		return ce32
	}
	// We matched lookAhead-2 code points, read the mismatching c and peeked at
	// next. Return to the state before the mismatch and continue with next.
	if it.skipped == nil || it.skipped.isEmpty() {
		if it.skipped == nil {
			it.skipped = new(skippedState)
		}
		suffixes.Restart()
		if lookAhead > 2 {
			// Replay the partial match.
			it.backward(lookAhead)
			suffixes.Next(it.nextCodePoint())
			for i := 3; i < lookAhead; i++ {
				suffixes.Next(it.nextCodePoint())
			}
			// Skip c, which didn't match, and next, which we try now.
			it.forward(2)
		}
		it.skipped.saveState(suffixes)
	} else {
		it.skipped.resetToState(suffixes)
	}
	it.skipped.setFirstSkipped(c)
	sinceMatch := 2
	c = next
	for {
		matched := false
		// "If C is not blocked from S, find if S + C has a match in the table."
		if prevCC < uint8(fcd16>>8) {
			if r := suffixes.Next(c); HasValue(r) {
				// "If there is a match, replace S by S + C, and remove C."
				ce32 = suffixes.Value()
				sinceMatch = 0
				it.skipped.recordMatch()
				if !HasNext(r) {
					break
				}
				it.skipped.saveState(suffixes)
				matched = true
			}
		}
		if !matched {
			if len(it.skipped.new) == maxSkipped {
				break
			}
			it.skipped.skip(c)
			it.skipped.resetToState(suffixes)
			prevCC = uint8(fcd16)
		}
		if c = it.nextSkippedCodePoint(); c < 0 {
			break
		}
		sinceMatch++
		fcd16 = d.Norm.FCD16(c)
		if fcd16 <= 0xff {
			break
		}
	}
	it.backwardSkipped(sinceMatch)
	top := it.skipped.isEmpty()
	it.skipped.replaceMatch()
	if top && !it.skipped.isEmpty() {
		// We matched after skipping marks, outside of a nested discontiguous
		// contraction. Append the CEs of the contraction, then of the marks
		// it skipped.
		c = -1
		for {
			it.appendCEs(d, c, ce32)
			// The marks fall back to the root, not to the data of the contraction.
			if !it.skipped.hasNext() {
				break
			}
			c = it.skipped.next()
			ce32 = it.dataCE32(c)
			if ce32 == FallbackCE32 {
				d = it.data.Base
				ce32 = d.CE32(c)
			} else {
				d = it.data
			}
		}
		it.skipped.clear()
		ce32 = NoCE32
	}
	return ce32
}

// appendNumericCEs appends the CEs of the digits from that of ce32.
func (it *Iterator) appendNumericCEs(ce32 uint32) {
	var buf [64]byte
	digits := buf[:0]
	for {
		digits = append(digits, Digit(ce32))
		c := it.nextCodePoint()
		if c < 0 {
			break
		}
		ce32 = it.data.CE32(c)
		if ce32 == FallbackCE32 {
			ce32 = it.data.Base.CE32(c)
		}
		if !HasTag(ce32, DigitTag) {
			it.backward(1)
			break
		}
	}
	pos := 0
	for {
		// Skip leading zeros.
		for pos < len(digits)-1 && digits[pos] == 0 {
			pos++
		}
		// At most 254 digits at a time.
		n := min(len(digits)-pos, 254)
		it.appendNumericSegmentCEs(digits[pos : pos+n])
		pos += n
		if pos >= len(digits) {
			break
		}
	}
}

func (it *Iterator) appendNumericSegmentCEs(digits []byte) {
	numericPrimary := it.data.NumericPrimary
	if len(digits) <= 7 {
		value := 0
		for _, d := range digits {
			value = value*10 + int(d)
		}
		// Second bytes 2 to 75 are for two-byte primary weights of small numbers,
		// 76 to 115 for three bytes, 116 to 131 for four bytes and 132 to 255
		// for 4 to 127 digit pairs.
		firstByte, numBytes := 2, 74
		if value < numBytes {
			it.appendCE(MakeCE(numericPrimary | uint32(firstByte+value)<<16))
			return
		}
		value -= numBytes
		firstByte += numBytes
		numBytes = 40
		if value < numBytes*254 {
			p := numericPrimary | uint32(firstByte+value/254)<<16 | uint32(2+value%254)<<8
			it.appendCE(MakeCE(p))
			return
		}
		value -= numBytes * 254
		firstByte += numBytes
		numBytes = 16
		if value < numBytes*254*254 {
			p := numericPrimary | uint32(2+value%254)
			value /= 254
			p |= uint32(2+value%254) << 8
			value /= 254
			p |= uint32(firstByte+value%254) << 16
			it.appendCE(MakeCE(p))
			return
		}
	}
	// The second byte 132 to 255 counts the digit pairs, 4 to 127. The pairs
	// follow, without trailing 00 pairs, with the last decremented.
	n := len(digits)
	numPairs := (n + 1) / 2
	p := numericPrimary | uint32(132-4+numPairs)<<16
	for digits[n-1] == 0 && digits[n-2] == 0 {
		n -= 2
	}
	var pair uint32
	var pos int
	if n&1 != 0 {
		pair, pos = uint32(digits[0]), 1
	} else {
		pair, pos = uint32(digits[0])*10+uint32(digits[1]), 2
	}
	pair = 11 + 2*pair
	shift := 8
	for pos < n {
		if shift == 0 {
			// Every 3 pairs start a new CE with the numeric lead byte.
			p |= pair
			it.appendCE(MakeCE(p))
			p = numericPrimary
			shift = 16
		} else {
			p |= pair << shift
			shift -= 8
		}
		pair = 11 + 2*(uint32(digits[pos])*10+uint32(digits[pos+1]))
		pos += 2
	}
	p |= (pair - 1) << shift
	it.appendCE(MakeCE(p))
}

// skippedState holds the combining marks skipped in a discontiguous
// contraction.
type skippedState struct {
	// old holds the marks skipped earlier, which are read again after
	// the contraction.
	old []rune
	// new holds the marks skipped by the current match, read from the text
	// or from old.
	new []rune
	// pos indexes old, or counts the code points read beyond it.
	pos int
	// skipLengthAtMatch is the length of new at the last match.
	skipLengthAtMatch int
	state             int
}

func (s *skippedState) clear() {
	s.old = s.old[:0]
	s.pos = 0
}

func (s *skippedState) isEmpty() bool { return len(s.old) == 0 }
func (s *skippedState) hasNext() bool { return s.pos < len(s.old) }

func (s *skippedState) next() rune {
	c := s.old[s.pos]
	s.pos++
	return c
}

func (s *skippedState) incBeyond() { s.pos++ }

// backward goes back n code points and returns how many of those were beyond
// old, in the text.
func (s *skippedState) backward(n int) int {
	beyond := s.pos - len(s.old)
	if beyond > 0 {
		if beyond >= n {
			s.pos -= n
			return n
		}
		s.pos = len(s.old) - (n - beyond)
		return beyond
	}
	s.pos -= n
	return 0
}

func (s *skippedState) setFirstSkipped(c rune) {
	s.skipLengthAtMatch = 0
	s.new = append(s.new[:0], c)
}

func (s *skippedState) skip(c rune)  { s.new = append(s.new, c) }
func (s *skippedState) recordMatch() { s.skipLengthAtMatch = len(s.new) }

// replaceMatch replaces the consumed marks with the newly skipped ones.
func (s *skippedState) replaceMatch() {
	pos := min(s.pos, len(s.old))
	old := append(append([]rune(nil), s.new[:s.skipLengthAtMatch]...), s.old[pos:]...)
	s.old = old
	s.pos = 0
}

func (s *skippedState) saveState(t *ContextTrie)    { s.state = t.State() }
func (s *skippedState) resetToState(t *ContextTrie) { t.Reset(s.state) }
