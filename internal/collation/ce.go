// Package collation holds the parts of the collation algorithm of ICU 79 that
// package collate and gencollate share: collation elements (CEs), their 32-bit
// forms in tables (CE32s), the iterator that maps text to CEs and the comparison
// of CEs. Names in comments, such as CollationIterator, are those of ICU.
//
// A CE has a 32-bit primary weight, a 16-bit secondary weight, 2 case bits
// and a 14-bit tertiary weight. Weights compare as unsigned integers and are
// left-aligned, so that a primary weight of one byte b is b<<24.
package collation

// Special weights and weight bytes.
const (
	MergeSeparatorPrimary = 0x02000000 // U+FFFE
	MergeSeparatorCE32    = 0x02000505
	CommonByte            = 5
	CommonWeight16        = 0x0500
	CommonSecondaryCE     = 0x05000000
	CommonTertiaryCE      = 0x0500
	CommonSecAndTerCE     = 0x05000500
	// BeforeWeight16 is the lower limit of secondary and tertiary weights that
	// tailorings put before any of the root.
	BeforeWeight16 = 0x0100

	SecondaryMask         = 0xffff0000
	CaseMask              = 0xc000
	OnlyTertiaryMask      = 0x3f3f
	OnlySecTerMask        = SecondaryMask | OnlyTertiaryMask
	CaseAndTertiaryMask   = CaseMask | OnlyTertiaryMask
	QuaternaryMask        = 0xc0
	CaseAndQuaternaryMask = CaseMask | QuaternaryMask

	UnassignedImplicitByte = 0xfe
	// FirstUnassignedPrimary is the boundary of AlphabeticIndex overflow,
	// with 3 bytes so that it fits into the root elements.
	FirstUnassignedPrimary = 0xfe040200
	TrailWeightByte        = 0xff
	FirstTrailingPrimary   = 0xff020200
	MaxPrimary             = 0xffff0000 // U+FFFF
	MaxRegularCE32         = 0xffff0505
	// FFFDPrimary is the third-highest primary weight, for U+FFFD and
	// ill-formed UTF-8.
	FFFDPrimary = MaxPrimary - 0x20000
	FFFDCE32    = MaxRegularCE32 - 0x20000
)

// NoCE marks the end of the input. Its weights are those of the level separator.
const (
	NoCEPrimary  = 1
	NoCEWeight16 = 0x0100
	NoCE         = 0x101000100
)

// Special CE32s have a low byte of at least SpecialCE32LowByte and a tag in
// their low 4 bits. The case bits 11 of their tertiary weight are impossible.
const (
	SpecialCE32LowByte     = 0xc0
	FallbackCE32           = SpecialCE32LowByte
	LongPrimaryCE32LowByte = SpecialCE32LowByte | LongPrimaryTag
	// UnassignedCE32 computes an implicit CE from the code point.
	UnassignedCE32 = 0xffffffff
	NoCE32         = 1
)

// The tags of special CE32s, with the data in bits 31..8.
const (
	// FallbackTag falls back to the root. It has no data.
	FallbackTag = iota
	// LongPrimaryTag has a primary weight of 3 bytes, with common secondary and
	// tertiary weights.
	LongPrimaryTag
	// LongSecondaryTag has no primary weight, a secondary weight in bits 31..16
	// and a tertiary weight in bits 15..8.
	LongSecondaryTag
	reservedTag3
	// LatinExpansionTag holds the expansion [pp, 05, tt] [00, ss, 05]:
	// pp in bits 31..24, tt in bits 23..16 and ss in bits 15..8.
	LatinExpansionTag
	// Expansion32Tag holds an index into the CE32s in bits 31..13
	// and a length of 1 to 31 in bits 12..8.
	Expansion32Tag
	// ExpansionTag holds an index into the CEs and a length, as Expansion32Tag.
	ExpansionTag
	// BuilderDataTag marks data that only gencollate has: contexts that it
	// hasn't built yet or, if bit 8 is set, a Jamo in bits 31..13.
	BuilderDataTag
	// PrefixTag holds an index into the contexts in bits 31..13.
	PrefixTag
	// ContractionTag holds an index into the contexts in bits 31..13
	// and the Contract flags.
	ContractionTag
	// DigitTag holds an index into the CE32s, for the CE32 without numeric
	// collation, in bits 31..13 and the digit value in bits 11..8.
	DigitTag
	// U0000Tag moves the CE32 of U+0000 to CE32s[0].
	U0000Tag
	// HangulTag computes the CEs of a Hangul syllable from those of its Jamo.
	// Bit 8 is HangulNoSpecialJamo.
	HangulTag
	// LeadSurrogateTag only occurs in ICU's tables for UTF-16.
	LeadSurrogateTag
	// OffsetTag holds an index into the CEs in bits 31..13, for a CE with
	// a primary weight of 3 bytes, a code point in bits 31..8,
	// a compressible flag in bit 7 and a step in bits 6..0. The primary weight
	// of a code point c is the step times c minus that code point after that
	// of the CE.
	OffsetTag
	// ImplicitTag computes an implicit CE from the code point.
	ImplicitTag
)

// Flags of contraction CE32s.
const (
	// ContractSingleCPNoMatch is set if the code point itself has no mapping,
	// which is only possible after a prefix. Discontiguous contractions then
	// can't start with an empty suffix.
	ContractSingleCPNoMatch = 0x100
	// ContractNextCCC is set if every suffix starts with lccc != 0.
	ContractNextCCC = 0x200
	// ContractTrailingCCC is set if any suffix ends with lccc != 0.
	ContractTrailingCCC = 0x400
)

// BuilderJamo is set in BuilderDataTag CE32s of Jamo.
const BuilderJamo = 0x100

// HangulNoSpecialJamo is set in the CE32s of Hangul syllables if none of their
// Jamo has a special CE32.
const HangulNoSpecialJamo = 0x100

// The lengths and indexes of CE32s.
const (
	MaxExpansionLength = 31
	MaxIndex           = 0x7ffff
)

// Hangul syllables and Jamo.
const (
	HangulBase  = 0xac00
	HangulEnd   = 0xd7a3
	JamoLBase   = 0x1100
	JamoVBase   = 0x1161
	JamoTBase   = 0x11a7
	JamoLCount  = 19
	JamoVCount  = 21
	JamoTCount  = 28
	JamoVTCount = JamoVCount * JamoTCount
	// JamoCE32sLength counts the Jamo L, V and T, without T=0.
	JamoCE32sLength = JamoLCount + JamoVCount + JamoTCount - 1
)

// IsSpecialCE32 reports whether ce32 has a tag.
func IsSpecialCE32(ce32 uint32) bool { return ce32&0xff >= SpecialCE32LowByte }

// Tag returns the tag of a special CE32.
func Tag(ce32 uint32) int { return int(ce32 & 0xf) }

// HasTag reports whether ce32 is special with the tag.
func HasTag(ce32 uint32, tag int) bool { return IsSpecialCE32(ce32) && Tag(ce32) == tag }

// IsAssignedCE32 reports whether ce32 neither falls back nor is unassigned.
func IsAssignedCE32(ce32 uint32) bool {
	return ce32 != FallbackCE32 && ce32 != UnassignedCE32
}

// IsSimpleOrLongCE32 reports whether ce32 holds one CE without special data.
func IsSimpleOrLongCE32(ce32 uint32) bool {
	return !IsSpecialCE32(ce32) ||
		Tag(ce32) == LongPrimaryTag || Tag(ce32) == LongSecondaryTag
}

// IsSelfContainedCE32 reports whether ce32 holds its CEs without other data.
func IsSelfContainedCE32(ce32 uint32) bool {
	return IsSimpleOrLongCE32(ce32) || Tag(ce32) == LatinExpansionTag
}

// HasContext reports whether ce32 has a prefix or contractions.
func HasContext(ce32 uint32) bool {
	return IsSpecialCE32(ce32) && (Tag(ce32) == PrefixTag || Tag(ce32) == ContractionTag)
}

// MakeLongPrimaryCE32 returns the CE32 of the primary weight p of 3 bytes.
func MakeLongPrimaryCE32(p uint32) uint32 { return p | LongPrimaryCE32LowByte }

// MakeLongSecondaryCE32 returns the CE32 of a CE without primary weight.
func MakeLongSecondaryCE32(lower32 uint32) uint32 {
	return lower32 | SpecialCE32LowByte | LongSecondaryTag
}

// MakeCE32 returns a special CE32 with a tag, an index and a length.
func MakeCE32(tag, index, length int) uint32 {
	return uint32(index)<<13 | uint32(length)<<8 | SpecialCE32LowByte | uint32(tag)
}

// Index returns the index of a special CE32.
func Index(ce32 uint32) int { return int(ce32 >> 13) }

// Length returns the length of an expansion CE32.
func Length(ce32 uint32) int { return int(ce32>>8) & 31 }

// Digit returns the digit value of a DigitTag CE32.
func Digit(ce32 uint32) byte { return byte(ce32>>8) & 0xf }

// LatinCE0 returns the first CE of a LatinExpansionTag CE32.
func LatinCE0(ce32 uint32) uint64 {
	return uint64(ce32&0xff000000)<<32 | CommonSecondaryCE | uint64(ce32&0xff0000)>>8
}

// LatinCE1 returns the second CE of a LatinExpansionTag CE32.
func LatinCE1(ce32 uint32) uint64 { return uint64(ce32&0xff00)<<16 | CommonTertiaryCE }

// CEFromSimpleCE32 returns the CE of a CE32 ppppsstt without tag.
func CEFromSimpleCE32(ce32 uint32) uint64 {
	return uint64(ce32&0xffff0000)<<32 | uint64(ce32&0xff00)<<16 | uint64(ce32&0xff)<<8
}

// CEFromCE32 returns the CE of a simple, long-primary or long-secondary CE32.
func CEFromCE32(ce32 uint32) uint64 {
	t := ce32 & 0xff
	if t < SpecialCE32LowByte {
		return uint64(ce32&0xffff0000)<<32 | uint64(ce32&0xff00)<<16 | uint64(t)<<8
	}
	ce32 -= t
	if t&0xf == LongPrimaryTag {
		return uint64(ce32)<<32 | CommonSecAndTerCE
	}
	return uint64(ce32)
}

// MakeCE returns the CE of the primary weight p with common weights.
func MakeCE(p uint32) uint64 { return uint64(p)<<32 | CommonSecAndTerCE }

// IncTwoBytePrimaryByOffset adds offset to the second byte of a primary weight.
// The second byte of a compressible lead byte skips 02, 03 and FF.
func IncTwoBytePrimaryByOffset(base uint32, compressible bool, offset int) uint32 {
	var p uint32
	if compressible {
		offset += int(base>>16&0xff) - 4
		p = uint32(offset%251+4) << 16
		offset /= 251
	} else {
		offset += int(base>>16&0xff) - 2
		p = uint32(offset%254+2) << 16
		offset /= 254
	}
	return p | (base&0xff000000 + uint32(offset)<<24)
}

// IncThreeBytePrimaryByOffset adds offset to the third byte of a primary weight.
func IncThreeBytePrimaryByOffset(base uint32, compressible bool, offset int) uint32 {
	offset += int(base>>8&0xff) - 2
	p := uint32(offset%254+2) << 8
	offset /= 254
	if compressible {
		offset += int(base>>16&0xff) - 4
		p |= uint32(offset%251+4) << 16
		offset /= 251
	} else {
		offset += int(base>>16&0xff) - 2
		p |= uint32(offset%254+2) << 16
		offset /= 254
	}
	return p | (base&0xff000000 + uint32(offset)<<24)
}

// DecTwoBytePrimaryByOneStep subtracts step from the second byte
// of a primary weight.
func DecTwoBytePrimaryByOneStep(base uint32, compressible bool, step int) uint32 {
	b2 := int(base>>16&0xff) - step
	if compressible {
		if b2 < 4 {
			b2 += 251
			base -= 0x1000000
		}
	} else if b2 < 2 {
		b2 += 254
		base -= 0x1000000
	}
	return base&0xff000000 | uint32(b2)<<16
}

// DecThreeBytePrimaryByOneStep subtracts step from the third byte
// of a primary weight.
func DecThreeBytePrimaryByOneStep(base uint32, compressible bool, step int) uint32 {
	b3 := int(base>>8&0xff) - step
	if b3 >= 2 {
		return base&0xffff0000 | uint32(b3)<<8
	}
	b3 += 254
	b2 := int(base>>16&0xff) - 1
	if compressible {
		if b2 < 4 {
			b2 = 0xfe
			base -= 0x1000000
		}
	} else if b2 < 2 {
		b2 = 0xff
		base -= 0x1000000
	}
	return base&0xff000000 | uint32(b2)<<16 | uint32(b3)<<8
}

// PrimaryFromOffsetData returns the primary weight of c in the range
// of an OffsetTag CE.
func PrimaryFromOffsetData(c rune, dataCE uint64) uint32 {
	lower32 := int32(dataCE)
	offset := (int(c) - int(lower32>>8)) * int(lower32&0x7f)
	return IncThreeBytePrimaryByOffset(uint32(dataCE>>32), lower32&0x80 != 0, offset)
}

// UnassignedPrimary returns the implicit primary weight of an unassigned code
// point, or of [first unassigned] for -1.
func UnassignedPrimary(c rune) uint32 {
	c++
	// The fourth byte has 18 values with gaps of 13.
	p := uint32(2 + c%18*14)
	c /= 18
	p |= uint32(2+c%254) << 8
	c /= 254
	p |= uint32(4+c%251) << 16
	return p | UnassignedImplicitByte<<24
}

// UnassignedCE returns the implicit CE of an unassigned code point.
func UnassignedCE(c rune) uint64 { return MakeCE(UnassignedPrimary(c)) }
