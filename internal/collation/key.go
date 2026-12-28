package collation

// The bytes of sort keys, and the compression of runs of common weights,
// as in CollationKeys.
const (
	levelSeparatorByte         = 1
	mergeSeparatorByte         = 2
	primaryCompressionLowByte  = 3
	primaryCompressionHighByte = 0xff

	// Up to 33 common secondary weights as 05..25 or 25..45.
	secCommonLow      = CommonByte
	secCommonMiddle   = secCommonLow + 0x20
	secCommonHigh     = secCommonLow + 0x40
	secCommonMaxCount = 0x21

	// Up to 7 common case weights as 1..7 or 7..13 with lowerFirst.
	caseLowerFirstCommonLow      = 1
	caseLowerFirstCommonMiddle   = 7
	caseLowerFirstCommonHigh     = 13
	caseLowerFirstCommonMaxCount = 7

	// Up to 13 common case weights as 3..15 with upperFirst.
	caseUpperFirstCommonLow      = 3
	caseUpperFirstCommonHigh     = 15
	caseUpperFirstCommonMaxCount = 13

	// Up to 97 common tertiary weights as 05..65 or 65..C5 without case bits.
	terOnlyCommonLow      = CommonByte
	terOnlyCommonMiddle   = terOnlyCommonLow + 0x60
	terOnlyCommonHigh     = terOnlyCommonLow + 0xc0
	terOnlyCommonMaxCount = 0x61

	// Up to 33 common tertiary weights as 05..25 or 25..45 with lowerFirst.
	terLowerFirstCommonLow      = CommonByte
	terLowerFirstCommonMiddle   = terLowerFirstCommonLow + 0x20
	terLowerFirstCommonHigh     = terLowerFirstCommonLow + 0x40
	terLowerFirstCommonMaxCount = 0x21

	// Up to 33 common tertiary weights as 85..A5 or A5..C5 with upperFirst.
	terUpperFirstCommonLow      = CommonByte + 0x80
	terUpperFirstCommonMiddle   = terUpperFirstCommonLow + 0x20
	terUpperFirstCommonHigh     = terUpperFirstCommonLow + 0x40
	terUpperFirstCommonMaxCount = 0x21

	// Up to 113 common quaternary weights as 1C..8C or 8C..FC.
	quatCommonLow      = 0x1c
	quatCommonMiddle   = quatCommonLow + 0x70
	quatCommonHigh     = quatCommonLow + 0xe0
	quatCommonMaxCount = 0x71
	// Shifted primary weights have lead bytes below the compression range.
	quatShiftedLimitByte = quatCommonLow - 1
)

// The levels of a sort key.
const (
	primaryLevel = 1 << (iota + 1)
	secondaryLevel
	caseLevel
	tertiaryLevel
	quaternaryLevel
)

// AppendKey appends the sort key of str to dst, as
// RuleBasedCollator::writeSortKey does, without the terminating 0.
func AppendKey(dst []byte, d *Data, s *Settings, str string) []byte {
	numeric := s.Options&Numeric != 0
	if s.Options&CheckFCD != 0 {
		str = d.Norm.fcd(str)
	}
	var it Iterator
	it.Reset(d, str, 0, numeric)
	dst = appendKeyUpToQuaternary(dst, &it, s)
	if s.Strength() == Identical {
		var buf [64]rune
		dst = append(dst, levelSeparatorByte)
		dst = appendIdenticalLevel(dst, d.Norm.AppendNFD(buf[:0], str))
	}
	return dst
}

// appendKeyUpToQuaternary appends the levels of the sort key before the
// identical level, as CollationKeys::writeSortKeyUpToQuaternary does.
func appendKeyUpToQuaternary(dst []byte, it *Iterator, s *Settings) []byte {
	options := s.Options
	var levels uint32
	switch s.Strength() {
	case Primary:
		levels = primaryLevel
	case Secondary:
		levels = primaryLevel | secondaryLevel
	case Tertiary:
		levels = primaryLevel | secondaryLevel | tertiaryLevel
	default:
		levels = primaryLevel | secondaryLevel | tertiaryLevel | quaternaryLevel
	}
	if options&CaseLevel != 0 {
		levels |= caseLevel
	}
	var variableTop uint32
	if options&AlternateMask != 0 {
		// Plus 1, so that "<" works and primary ignorables are out early.
		variableTop = s.VariableTop + 1
	}
	tertiaryMask := s.tertiaryMask()
	var secBuf, caseBuf, terBuf, quatBuf [64]byte
	secondaries, cases := secBuf[:0], caseBuf[:0]
	tertiaries, quaternaries := terBuf[:0], quatBuf[:0]
	// The last primary weight with a compressible lead byte, or 0.
	var prevReorderedPrimary uint32
	var commonCases, commonSecondaries, commonTertiaries, commonQuaternaries int
	var prevSecondary uint32
	secSegmentStart := 0
	for {
		it.clearCEsIfNoneRemaining()
		ce := it.Next()
		p := uint32(ce >> 32)
		if p < variableTop && p > MergeSeparatorPrimary {
			// Shift the variable CE to the quaternary level, and ignore the primary
			// ignorables after it.
			if commonQuaternaries != 0 {
				commonQuaternaries--
				for commonQuaternaries >= quatCommonMaxCount {
					quaternaries = append(quaternaries, quatCommonMiddle)
					commonQuaternaries -= quatCommonMaxCount
				}
				// Shifted primary weights are below the common weight.
				quaternaries = append(quaternaries,
					byte(quatCommonLow+commonQuaternaries))
				commonQuaternaries = 0
			}
			for {
				if levels&quaternaryLevel != 0 {
					if s.ReorderTable != nil {
						p = s.reorder(p)
					}
					if p>>24 >= quatShiftedLimitByte {
						quaternaries = append(quaternaries, quatShiftedLimitByte)
					}
					quaternaries = appendWeight32(quaternaries, p)
				}
				for {
					ce = it.Next()
					p = uint32(ce >> 32)
					if p != 0 {
						break
					}
				}
				if p >= variableTop || p <= MergeSeparatorPrimary {
					break
				}
			}
		}
		// At NoCE, write no primary weight but end the compression of all levels.
		if p > NoCEPrimary && levels&primaryLevel != 0 {
			// Test the primary weight before reordering for compressibility.
			compressible := it.data.IsCompressiblePrimary(p)
			if s.ReorderTable != nil {
				p = s.reorder(p)
			}
			p1 := p >> 24
			if !compressible || p1 != prevReorderedPrimary>>24 {
				if prevReorderedPrimary != 0 {
					if p < prevReorderedPrimary {
						// No terminator at the end of the level or merged segment.
						if p1 > mergeSeparatorByte {
							dst = append(dst, primaryCompressionLowByte)
						}
					} else {
						dst = append(dst, primaryCompressionHighByte)
					}
				}
				dst = append(dst, byte(p1))
				if compressible {
					prevReorderedPrimary = p
				} else {
					prevReorderedPrimary = 0
				}
			}
			if p2 := byte(p >> 16); p2 != 0 {
				dst = append(dst, p2)
				if p3 := byte(p >> 8); p3 != 0 {
					dst = append(dst, p3)
					if p4 := byte(p); p4 != 0 {
						dst = append(dst, p4)
					}
				}
			}
		}
		lower32 := uint32(ce)
		if lower32 == 0 {
			// Completely ignorable.
			continue
		}

		if levels&secondaryLevel != 0 {
			sec := lower32 >> 16
			backward := options&BackwardSecondary != 0
			switch {
			case sec == 0:
				// Secondary ignorable.
			case sec == CommonWeight16 && (!backward || p != MergeSeparatorPrimary):
				commonSecondaries++
			case !backward:
				if commonSecondaries != 0 {
					commonSecondaries--
					for commonSecondaries >= secCommonMaxCount {
						secondaries = append(secondaries, secCommonMiddle)
						commonSecondaries -= secCommonMaxCount
					}
					b := secCommonHigh - commonSecondaries
					if sec < CommonWeight16 {
						b = secCommonLow + commonSecondaries
					}
					secondaries = append(secondaries, byte(b))
					commonSecondaries = 0
				}
				secondaries = appendWeight16(secondaries, sec)
			default:
				if commonSecondaries != 0 {
					commonSecondaries--
					// Append the weights reversed, as the level will be reversed again.
					remainder := commonSecondaries % secCommonMaxCount
					b := secCommonHigh - remainder
					if prevSecondary < CommonWeight16 {
						b = secCommonLow + remainder
					}
					secondaries = append(secondaries, byte(b))
					for commonSecondaries -= remainder; commonSecondaries > 0; {
						secondaries = append(secondaries, secCommonMiddle)
						commonSecondaries -= secCommonMaxCount
					}
				}
				if 0 < p && p <= MergeSeparatorPrimary {
					// Reverse the segment that the merge separator or the end closes.
					seg := secondaries[secSegmentStart:]
					for i, j := 0, len(seg)-1; i < j; i, j = i+1, j-1 {
						seg[i], seg[j] = seg[j], seg[i]
					}
					b := byte(mergeSeparatorByte)
					if p == NoCEPrimary {
						b = levelSeparatorByte
					}
					secondaries = append(secondaries, b)
					prevSecondary = 0
					secSegmentStart = len(secondaries)
				} else {
					secondaries = appendReverseWeight16(secondaries, sec)
					prevSecondary = sec
				}
			}
		}

		if levels&caseLevel != 0 {
			// With primary strength, ignore the case weights of primary
			// ignorables, otherwise those of secondary ignorables.
			ignore := lower32 <= 0xffff
			if s.Strength() == Primary {
				ignore = p == 0
			}
			if !ignore {
				// The case bits and the tertiary lead byte.
				c := lower32 >> 8 & 0xff
				if c&0xc0 == 0 && c > levelSeparatorByte {
					commonCases++
				} else {
					if options&UpperFirst == 0 {
						// Compress common weights to nibbles 1..7..13, with mixed 14 and
						// upper 15. Only common weights in the level need no bytes,
						// as the levels above tell lengths apart.
						if commonCases != 0 &&
							(c > levelSeparatorByte || len(cases) > 0) {
							commonCases--
							for commonCases >= caseLowerFirstCommonMaxCount {
								cases = append(cases, caseLowerFirstCommonMiddle<<4)
								commonCases -= caseLowerFirstCommonMaxCount
							}
							b := caseLowerFirstCommonHigh - commonCases
							if c <= levelSeparatorByte {
								b = caseLowerFirstCommonLow + commonCases
							}
							cases = append(cases, byte(b<<4))
							commonCases = 0
						}
						if c > levelSeparatorByte {
							c = (caseLowerFirstCommonHigh + c>>6) << 4
						}
					} else {
						// Compress common weights to nibbles 3..15, with mixed 2 and
						// upper 1. They only go up from the low value, as the common
						// weight is the highest. ICU repeats the low value instead of
						// the high one, which sorts runs of 14 and more too low.
						if commonCases != 0 {
							commonCases--
							for commonCases >= caseUpperFirstCommonMaxCount {
								cases = append(cases, caseUpperFirstCommonHigh<<4)
								commonCases -= caseUpperFirstCommonMaxCount
							}
							cases = append(cases,
								byte((caseUpperFirstCommonLow+commonCases)<<4))
							commonCases = 0
						}
						if c > levelSeparatorByte {
							c = (caseUpperFirstCommonLow - c>>6) << 4
						}
					}
					// c is the separator 01 or a nibble shifted left.
					cases = append(cases, byte(c))
				}
			}
		}

		if levels&tertiaryLevel != 0 {
			t := lower32 & tertiaryMask
			switch {
			case t == CommonWeight16:
				commonTertiaries++
			case tertiaryMask&0x8000 == 0:
				// Without case bits, move lead bytes 06..3F to C6..FF for a large
				// range of common weights.
				if commonTertiaries != 0 {
					commonTertiaries--
					for commonTertiaries >= terOnlyCommonMaxCount {
						tertiaries = append(tertiaries, terOnlyCommonMiddle)
						commonTertiaries -= terOnlyCommonMaxCount
					}
					b := terOnlyCommonHigh - commonTertiaries
					if t < CommonWeight16 {
						b = terOnlyCommonLow + commonTertiaries
					}
					tertiaries = append(tertiaries, byte(b))
					commonTertiaries = 0
				}
				if t > CommonWeight16 {
					t += 0xc000
				}
				tertiaries = appendWeight16(tertiaries, t)
			case options&UpperFirst == 0:
				// With lowerFirst, move lead bytes 06..BF to 46..FF for the range of
				// common weights.
				if commonTertiaries != 0 {
					commonTertiaries--
					for commonTertiaries >= terLowerFirstCommonMaxCount {
						tertiaries = append(tertiaries, terLowerFirstCommonMiddle)
						commonTertiaries -= terLowerFirstCommonMaxCount
					}
					b := terLowerFirstCommonHigh - commonTertiaries
					if t < CommonWeight16 {
						b = terLowerFirstCommonLow + commonTertiaries
					}
					tertiaries = append(tertiaries, byte(b))
					commonTertiaries = 0
				}
				if t > CommonWeight16 {
					t += 0x4000
				}
				tertiaries = appendWeight16(tertiaries, t)
			default:
				// With upperFirst, keep the uppercase of tertiary CEs (0.0.ut) above
				// that of primary and secondary CEs:
				//
				//	separator      01 -> 01
				//	lowercase  02..04 -> 82..84, with uncased
				//	common         05 -> 85..C5, for compression
				//	lowercase  06..3F -> C6..FF
				//	mixed case 42..7F -> 42..7F
				//	uppercase  82..BF -> 02..3F
				//	tertiary   86..BF -> C6..FF
				switch {
				case t <= NoCEWeight16:
					// A separator.
				case lower32 > 0xffff:
					// Invert the case bits of primary and secondary CEs.
					t ^= 0xc000
					if t < terUpperFirstCommonHigh<<8 {
						t -= 0x4000
					}
				default:
					t += 0x4000
				}
				if commonTertiaries != 0 {
					commonTertiaries--
					for commonTertiaries >= terUpperFirstCommonMaxCount {
						tertiaries = append(tertiaries, terUpperFirstCommonMiddle)
						commonTertiaries -= terUpperFirstCommonMaxCount
					}
					b := terUpperFirstCommonHigh - commonTertiaries
					if t < terUpperFirstCommonLow<<8 {
						b = terUpperFirstCommonLow + commonTertiaries
					}
					tertiaries = append(tertiaries, byte(b))
					commonTertiaries = 0
				}
				tertiaries = appendWeight16(tertiaries, t)
			}
		}

		if levels&quaternaryLevel != 0 {
			q := lower32 & 0xffff
			switch {
			case q&0xc0 == 0 && q > NoCEWeight16:
				commonQuaternaries++
			case q == NoCEWeight16 && options&AlternateMask == 0 &&
				len(quaternaries) == 0:
				// Without shifting, only common weights need no bytes: the tertiary
				// level has as many weights, and higher ones compare greater anyway.
				quaternaries = append(quaternaries, levelSeparatorByte)
			default:
				if q == NoCEWeight16 {
					q = levelSeparatorByte
				} else {
					q = 0xfc + q>>6&3
				}
				if commonQuaternaries != 0 {
					commonQuaternaries--
					for commonQuaternaries >= quatCommonMaxCount {
						quaternaries = append(quaternaries, quatCommonMiddle)
						commonQuaternaries -= quatCommonMaxCount
					}
					b := quatCommonHigh - commonQuaternaries
					if q < quatCommonLow {
						b = quatCommonLow + commonQuaternaries
					}
					quaternaries = append(quaternaries, byte(b))
					commonQuaternaries = 0
				}
				quaternaries = append(quaternaries, byte(q))
			}
		}

		if lower32>>24 == levelSeparatorByte {
			// NoCE.
			break
		}
	}

	// Each level ends with the separator of NoCE, which the levels after the
	// primary level drop.
	if levels&secondaryLevel != 0 {
		dst = append(dst, levelSeparatorByte)
		dst = append(dst, secondaries[:len(secondaries)-1]...)
	}
	if levels&caseLevel != 0 {
		dst = append(dst, levelSeparatorByte)
		// Write pairs of nibbles as bytes.
		var b byte
		for _, c := range cases[:len(cases)-1] {
			if b == 0 {
				b = c
			} else {
				dst = append(dst, b|c>>4)
				b = 0
			}
		}
		if b != 0 {
			dst = append(dst, b)
		}
	}
	if levels&tertiaryLevel != 0 {
		dst = append(dst, levelSeparatorByte)
		dst = append(dst, tertiaries[:len(tertiaries)-1]...)
	}
	if levels&quaternaryLevel != 0 {
		dst = append(dst, levelSeparatorByte)
		dst = append(dst, quaternaries[:len(quaternaries)-1]...)
	}
	return dst
}

func appendWeight16(b []byte, w uint32) []byte {
	b = append(b, byte(w>>8))
	if byte(w) != 0 {
		b = append(b, byte(w))
	}
	return b
}

func appendReverseWeight16(b []byte, w uint32) []byte {
	if byte(w) == 0 {
		return append(b, byte(w>>8))
	}
	return append(b, byte(w), byte(w>>8))
}

func appendWeight32(b []byte, w uint32) []byte {
	b = append(b, byte(w>>24))
	if byte(w>>16) != 0 {
		b = append(b, byte(w>>16))
		if byte(w>>8) != 0 {
			b = append(b, byte(w>>8))
			if byte(w) != 0 {
				b = append(b, byte(w))
			}
		}
	}
	return b
}

// The parameters of BOCSU, the Binary Ordered Compression Scheme for Unicode,
// which encodes the differences between code points in the identical level.
const (
	slopeMin       = 3
	slopeMax       = 0xff
	slopeMiddle    = 0x81
	slopeTailCount = slopeMax - slopeMin + 1
	// The lead bytes of differences of each length, in each direction.
	slopeSingle = 80
	slopeLead2  = 42
	slopeLead3  = 3

	slopeReachPos1 = slopeSingle
	slopeReachNeg1 = -slopeSingle
	slopeReachPos2 = slopeLead2*slopeTailCount + slopeLead2 - 1
	slopeReachNeg2 = -slopeReachPos2 - 1
	slopeReachPos3 = slopeLead3*slopeTailCount*slopeTailCount +
		(slopeLead3-1)*slopeTailCount + slopeTailCount - 1
	slopeReachNeg3 = -slopeReachPos3 - 1

	slopeStartPos2 = slopeMiddle + slopeSingle + 1
	slopeStartPos3 = slopeStartPos2 + slopeLead2
	slopeStartNeg2 = slopeMiddle + slopeReachNeg1
	slopeStartNeg3 = slopeStartNeg2 - slopeLead2
)

// appendIdenticalLevel appends the identical level of the code points of an
// NFD string, as u_writeIdenticalLevelRun does.
func appendIdenticalLevel(dst []byte, nfd []rune) []byte {
	var prev rune
	for _, c := range nfd {
		if prev < 0x4e00 || prev >= 0xa000 {
			prev = prev&^0x7f - slopeReachNeg1
		} else {
			// Unihan U+4E00..U+9FA5 takes two bytes down from the upper end.
			prev = 0x9fff - slopeReachPos2
		}
		if c == 0xfffe {
			dst = append(dst, mergeSeparatorByte)
			prev = 0
		} else {
			dst = appendDiff(dst, c-prev)
			prev = c
		}
	}
	return dst
}

// appendDiff appends the BOCSU encoding of diff, in -0x10FFFF..0x10FFFF,
// as u_writeDiff does.
func appendDiff(dst []byte, diff rune) []byte {
	tail := func(n *rune) byte {
		// Divide with a nonnegative remainder.
		m := *n % slopeTailCount
		*n /= slopeTailCount
		if m < 0 {
			*n--
			m += slopeTailCount
		}
		return byte(slopeMin + m)
	}
	switch {
	case diff >= slopeReachNeg1 && diff <= slopeReachPos1:
		return append(dst, byte(slopeMiddle+diff))
	case diff > 0 && diff <= slopeReachPos2:
		t := tail(&diff)
		return append(dst, byte(slopeStartPos2+diff), t)
	case diff > 0 && diff <= slopeReachPos3:
		t2 := tail(&diff)
		t1 := tail(&diff)
		return append(dst, byte(slopeStartPos3+diff), t1, t2)
	case diff > 0:
		t3 := tail(&diff)
		t2 := tail(&diff)
		t1 := tail(&diff)
		return append(dst, slopeMax, t1, t2, t3)
	case diff >= slopeReachNeg2:
		t := tail(&diff)
		return append(dst, byte(slopeStartNeg2+diff), t)
	case diff >= slopeReachNeg3:
		t2 := tail(&diff)
		t1 := tail(&diff)
		return append(dst, byte(slopeStartNeg3+diff), t1, t2)
	}
	t3 := tail(&diff)
	t2 := tail(&diff)
	t1 := tail(&diff)
	return append(dst, slopeMin, t1, t2, t3)
}
