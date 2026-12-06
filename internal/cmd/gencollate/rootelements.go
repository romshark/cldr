package main

import (
	"maps"
	"slices"

	"github.com/romshark/cldr/internal/collation"
)

// rootElements holds the CEs of the root in the compact table of
// CollationRootElements, for the weights around a tailoring position.
//
// The header holds the indexes of the first tertiary, secondary and primary
// unit, the common secondary and tertiary weights and the boundaries of
// the [fixed …] bytes. Each primary unit is a primary weight, or the end of
// a range of primary weights with the step in its low bits. The units after
// it with secTerDeltaFlag hold the secondary and tertiary weights of the CEs
// with that primary weight, besides the common ones.
type rootElements []uint32

const (
	primarySentinel = 0xffffff00
	secTerDeltaFlag = 0x80
	primaryStepMask = 0x7f
)

const (
	ixFirstTertiaryIndex = iota
	ixFirstSecondaryIndex
	ixFirstPrimaryIndex
	ixCommonSecAndTerCE
	ixSecTerBoundaries
	ixCount
)

// buildRootElements returns the table of the root elements, as
// buildRootElementsTable and genuca do.
func (r *rootBuilder) buildRootElements() rootElements {
	ces := slices.Sorted(maps.Keys(r.rootElements))
	ces = append(ces, collation.MakeCE(primarySentinel))
	table := make(rootElements, ixCount)
	// nextHanPrimary is 0xffffffff after the last Han range.
	nextHanPrimary := r.firstHanPrimary
	var prevPrimary uint32
	needCommonSecTerUnit := false
	hasDeltaUnit := false
	for i := 0; i < len(ces); i++ {
		ce := ces[i]
		p := uint32(ce >> 32)
		secTer := uint32(ce) & collation.OnlySecTerMask
		if (p != prevPrimary || secTer > collation.CommonSecAndTerCE) &&
			needCommonSecTerUnit {
			// The last primary had low weights but not the common ones. Insert
			// them, so that tailoring goes before or after them, not across.
			table = append(table, collation.CommonSecAndTerCE|secTerDeltaFlag)
		}
		if p != prevPrimary {
			var end int
			switch {
			case p >= nextHanPrimary:
				// Han primary weights and ranges, without the CEs with common
				// weights that addRootElement omitted.
				hanStep := uint32(r.hanStep)
				if p == nextHanPrimary {
					table = append(table, p)
					if p < r.lastHanPrimary {
						nextHanPrimary = collation.IncThreeBytePrimaryByOffset(
							p, false, r.hanStep)
					} else {
						nextHanPrimary = 0xffffffff
					}
					break
				}
				table = append(table, nextHanPrimary)
				switch {
				case nextHanPrimary == r.lastHanPrimary:
					nextHanPrimary = 0xffffffff
					table = append(table, p)
				case p < r.lastHanPrimary:
					table = append(table, p|hanStep)
					nextHanPrimary = collation.IncThreeBytePrimaryByOffset(
						p, false, r.hanStep)
				case p == r.lastHanPrimary:
					table = append(table, p|hanStep)
					nextHanPrimary = 0xffffffff
				default:
					table = append(table, r.lastHanPrimary|hanStep, p)
					nextHanPrimary = 0xffffffff
				}
			case prevPrimary != 0 && !hasDeltaUnit &&
				secTer == collation.CommonSecAndTerCE:
				// Try to combine the previous primary and the next ones with only
				// common weights into a range.
				var ok bool
				table, end, ok = r.appendRootElementsRange(
					table, ces, prevPrimary, p, i+1)
				if ok {
					ce = ces[end]
					p = uint32(ce >> 32)
					secTer = uint32(ce) & collation.OnlySecTerMask
					i = end
				} else {
					table = append(table, p)
				}
			default:
				table = append(table, p)
			}
			prevPrimary = p
			needCommonSecTerUnit = false
			hasDeltaUnit = false
		}
		if secTer != collation.CommonSecAndTerCE || needCommonSecTerUnit {
			if secTer < collation.CommonSecAndTerCE {
				needCommonSecTerUnit = p != 0
			} else if secTer == collation.CommonSecAndTerCE {
				needCommonSecTerUnit = false
			}
			table = append(table, secTer|secTerDeltaFlag)
			hasDeltaUnit = true
		}
	}

	i := ixCount
	table[ixFirstTertiaryIndex] = uint32(i)
	for table[i]&0xffff0000 == 0 {
		i++
	}
	table[ixFirstSecondaryIndex] = uint32(i)
	for table[i]&secTerDeltaFlag != 0 {
		i++
	}
	table[ixFirstPrimaryIndex] = uint32(i)
	table[ixCommonSecAndTerCE] = collation.CommonSecAndTerCE
	table[ixSecTerBoundaries] = uint32(r.fixed["[fixed last secondary common byte"])<<24 |
		uint32(r.fixed["[fixed first ignorable secondary byte"])<<16 |
		uint32(r.fixed["[fixed first ignorable tertiary byte"])
	return table
}

// appendRootElementsRange appends the end of the range of primary weights
// that starts with prevPrimary and p and continues from ces[i], if it has
// more than two, and returns the index of its last CE.
func (r *rootBuilder) appendRootElementsRange(table rootElements, ces []uint64,
	prevPrimary, p uint32, i int,
) (rootElements, int, bool) {
	if i >= len(ces) || p&prevPrimary&0xff0000 == 0 {
		// No ranges of single-byte primary weights.
		return table, 0, false
	}
	compressible := r.compressible[p>>24]
	// The lead bytes of compressible primary weights must match.
	if (compressible || r.compressible[prevPrimary>>24]) &&
		p&0xff000000 != prevPrimary&0xff000000 {
		return table, 0, false
	}
	twoBytes := p&0xff00 == 0
	if twoBytes != (prevPrimary&0xff00 == 0) {
		return table, 0, false
	}
	var step int
	if twoBytes {
		step = diffTwoBytePrimaries(prevPrimary, p, compressible)
	} else {
		step = diffThreeBytePrimaries(prevPrimary, p, compressible)
	}
	if step > primaryStepMask {
		return table, 0, false
	}
	// Find more than two CEs with primary weights that increase by step and
	// with common weights on all but the last.
	end := 0
	for {
		prevPrimary = p
		var next uint32
		if twoBytes {
			next = collation.IncTwoBytePrimaryByOffset(p, compressible, step)
		} else {
			next = collation.IncThreeBytePrimaryByOffset(p, compressible, step)
		}
		ce := ces[i]
		p = uint32(ce >> 32)
		secTer := uint32(ce) & collation.OnlySecTerMask
		if p != next || p&0xff000000 != prevPrimary&0xff000000 &&
			(compressible || r.compressible[p>>24]) {
			p = prevPrimary
			break
		}
		end = i
		i++
		if secTer != collation.CommonSecAndTerCE || i >= len(ces) {
			break
		}
	}
	if end == 0 {
		return table, 0, false
	}
	return append(table, p|uint32(step)), end, true
}

func (t rootElements) tertiaryBoundary() uint32 {
	return t[ixSecTerBoundaries] << 8 & 0xff00
}

func (t rootElements) firstTertiaryCE() uint32 {
	return t[t[ixFirstTertiaryIndex]] &^ secTerDeltaFlag
}

func (t rootElements) lastTertiaryCE() uint32 {
	return t[t[ixFirstSecondaryIndex]-1] &^ secTerDeltaFlag
}

func (t rootElements) lastCommonSecondary() uint32 {
	return t[ixSecTerBoundaries] >> 16 & 0xff00
}

func (t rootElements) secondaryBoundary() uint32 {
	return t[ixSecTerBoundaries] >> 8 & 0xff00
}

func (t rootElements) firstSecondaryCE() uint32 {
	return t[t[ixFirstSecondaryIndex]] &^ secTerDeltaFlag
}

func (t rootElements) lastSecondaryCE() uint32 {
	return t[t[ixFirstPrimaryIndex]-1] &^ secTerDeltaFlag
}

func (t rootElements) firstPrimary() uint32 { return t[t[ixFirstPrimaryIndex]] }

func (t rootElements) firstPrimaryCE() uint64 {
	return collation.MakeCE(t.firstPrimary())
}

// lastCEWithPrimaryBefore returns the last root CE with a primary weight
// below p.
func (t rootElements) lastCEWithPrimaryBefore(p uint32) uint64 {
	if p == 0 {
		return 0
	}
	i := t.findP(p)
	q := t[i]
	var secTer uint32
	if p == q&0xffffff00 {
		// p is a root primary weight, not in a range.
		secTer = t[i-1]
		if secTer&secTerDeltaFlag == 0 {
			p = secTer & 0xffffff00
			secTer = collation.CommonSecAndTerCE
		} else {
			// The last weights of the previous primary weight.
			for i -= 2; ; i-- {
				if p = t[i]; p&secTerDeltaFlag == 0 {
					p &= 0xffffff00
					break
				}
			}
		}
	} else {
		// The last weights of t[i], the previous primary weight.
		p = q & 0xffffff00
		secTer = collation.CommonSecAndTerCE
		for {
			i++
			if q = t[i]; q&secTerDeltaFlag == 0 {
				break
			}
			secTer = q
		}
	}
	return uint64(p)<<32 | uint64(secTer&^secTerDeltaFlag)
}

// firstCEWithPrimaryAtLeast returns the first root CE with a primary weight
// of at least p.
func (t rootElements) firstCEWithPrimaryAtLeast(p uint32) uint64 {
	if p == 0 {
		return 0
	}
	i := t.findP(p)
	if p != t[i]&0xffffff00 {
		for {
			i++
			if p = t[i]; p&secTerDeltaFlag == 0 {
				break
			}
		}
	}
	return uint64(p)<<32 | collation.CommonSecAndTerCE
}

// primaryBefore returns the root primary weight before p.
func (t rootElements) primaryBefore(p uint32, compressible bool) uint32 {
	i := t.findPrimary(p)
	q := t[i]
	var step int
	if p == q&0xffffff00 {
		step = int(q & primaryStepMask)
		if step == 0 {
			// p doesn't end a range.
			for {
				i--
				if p = t[i]; p&secTerDeltaFlag == 0 {
					return p & 0xffffff00
				}
			}
		}
	} else {
		// p is in a range after its start.
		step = int(t[i+1] & primaryStepMask)
	}
	if p&0xffff == 0 {
		return collation.DecTwoBytePrimaryByOneStep(p, compressible, step)
	}
	return collation.DecThreeBytePrimaryByOneStep(p, compressible, step)
}

// secondaryBefore returns the root secondary weight before s with the
// primary weight p.
func (t rootElements) secondaryBefore(p, s uint32) uint32 {
	var i int
	var prev, sec uint32
	if p == 0 {
		i = int(t[ixFirstSecondaryIndex])
		prev = 0
		sec = t[i] >> 16
	} else {
		i = t.findPrimary(p) + 1
		prev = collation.BeforeWeight16
		sec = t.firstSecTerForPrimary(i) >> 16
	}
	for s > sec {
		prev = sec
		sec = t[i] >> 16
		i++
	}
	return prev
}

// tertiaryBefore returns the root tertiary weight before t with the primary
// and secondary weights p and s.
func (t rootElements) tertiaryBefore(p, s, ter uint32) uint32 {
	var i int
	var prev, secTer uint32
	if p == 0 {
		if s == 0 {
			i = int(t[ixFirstTertiaryIndex])
			prev = 0
		} else {
			i = int(t[ixFirstSecondaryIndex])
			prev = collation.BeforeWeight16
		}
		secTer = t[i] &^ secTerDeltaFlag
	} else {
		i = t.findPrimary(p) + 1
		prev = collation.BeforeWeight16
		secTer = t.firstSecTerForPrimary(i)
	}
	st := s<<16 | ter
	for st > secTer {
		if secTer>>16 == s {
			prev = secTer
		}
		secTer = t[i] &^ secTerDeltaFlag
		i++
	}
	return prev & 0xffff
}

// primaryAfter returns the root primary weight after p at index i.
func (t rootElements) primaryAfter(p uint32, i int, compressible bool) uint32 {
	i++
	q := t[i]
	if step := int(q & primaryStepMask); q&secTerDeltaFlag == 0 && step != 0 {
		// The next primary weight of the range.
		if p&0xffff == 0 {
			return collation.IncTwoBytePrimaryByOffset(p, compressible, step)
		}
		return collation.IncThreeBytePrimaryByOffset(p, compressible, step)
	}
	for q&secTerDeltaFlag != 0 {
		i++
		q = t[i]
	}
	return q
}

// secondaryAfter returns the root secondary weight after s with the primary
// weight at index i, or 0 for none.
func (t rootElements) secondaryAfter(i int, s uint32) uint32 {
	var secTer, secLimit uint32
	if i == 0 {
		i = int(t[ixFirstSecondaryIndex])
		secTer = t[i]
		// The gap at the end of the secondary CEs.
		secLimit = 0x10000
	} else {
		secTer = t.firstSecTerForPrimary(i + 1)
		// The gap of the secondary weights of primary CEs.
		secLimit = t.secondaryBoundary()
	}
	for {
		if sec := secTer >> 16; sec > s {
			return sec
		}
		i++
		if secTer = t[i]; secTer&secTerDeltaFlag == 0 {
			return secLimit
		}
	}
}

// tertiaryAfter returns the root tertiary weight after ter with the primary
// weight at index i and the secondary weight s.
func (t rootElements) tertiaryAfter(i int, s, ter uint32) uint32 {
	var secTer, terLimit uint32
	if i == 0 {
		if s == 0 {
			i = int(t[ixFirstTertiaryIndex])
			// The gap at the end of the tertiary CEs.
			terLimit = 0x4000
		} else {
			i = int(t[ixFirstSecondaryIndex])
			// The gap of the tertiary weights of secondary CEs.
			terLimit = t.tertiaryBoundary()
		}
		secTer = t[i] &^ secTerDeltaFlag
	} else {
		secTer = t.firstSecTerForPrimary(i + 1)
		terLimit = t.tertiaryBoundary()
	}
	st := s<<16 | ter
	for {
		if secTer > st {
			return secTer & 0xffff
		}
		i++
		secTer = t[i]
		if secTer&secTerDeltaFlag == 0 || secTer>>16 > s {
			return terLimit
		}
		secTer &^= secTerDeltaFlag
	}
}

func (t rootElements) firstSecTerForPrimary(i int) uint32 {
	secTer := t[i]
	if secTer&secTerDeltaFlag == 0 {
		return collation.CommonSecAndTerCE
	}
	secTer &^= secTerDeltaFlag
	if secTer > collation.CommonSecAndTerCE {
		// The common weights are implied.
		return collation.CommonSecAndTerCE
	}
	return secTer
}

// findPrimary returns the index of p, a root primary weight, or of the
// start of its range.
func (t rootElements) findPrimary(p uint32) int { return t.findP(p) }

// findP returns the index of the last primary unit up to p.
func (t rootElements) findP(p uint32) int {
	start := int(t[ixFirstPrimaryIndex])
	limit := len(t) - 1
	for start+1 < limit {
		// t[start] and t[limit] are primary units around p.
		i := (start + limit) / 2
		q := t[i]
		if q&secTerDeltaFlag != 0 {
			// Find the next primary unit, or else the previous one.
			j := i + 1
			for ; j != limit; j++ {
				if q = t[j]; q&secTerDeltaFlag == 0 {
					i = j
					break
				}
			}
			if q&secTerDeltaFlag != 0 {
				for j = i - 1; j != start; j-- {
					if q = t[j]; q&secTerDeltaFlag == 0 {
						i = j
						break
					}
				}
				if q&secTerDeltaFlag != 0 {
					break
				}
			}
		}
		if p < q&0xffffff00 {
			limit = i
		} else {
			start = i
		}
	}
	return start
}
