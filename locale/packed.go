package locale

import (
	"math/bits"
	"strings"

	"github.com/romshark/cldr/internal/localehook"
)

// lsr packs the language, script and region of a language identifier
// as [localehook] describes. A language of 5 to 8 letters doesn't fit,
// so lsr marks it with longLanguage and leaves its slots 0. A [Tag] marks
// an unlisted 3-letter language, such as xyz, the same way, so that every
// language in its lsr is in the tables that [Tag.Language] reads.
type lsr uint64

const (
	languageMask = lsr(localehook.Language)
	scriptMask   = lsr(localehook.Script)
	regionMask   = lsr(localehook.Region)
	longLanguage = lsr(localehook.LongLanguage)
)

// The packed und, Zzzz and ZZ, written out since calls of packLanguage
// and the others would run at init.
const (
	undLanguage = lsr(('u'&31)<<10|('n'&31)<<5|'d'&31) << 35
	zzzzScript  = lsr(('Z'&31)<<15|('z'&31)<<10|('z'&31)<<5|'z'&31) << 15
	zzRegion    = lsr(('Z'&31)<<10 | ('Z'&31)<<5)
)

func packLanguage(s string) lsr { return lsr(packSlots(s, 3)) << 35 }
func packScript(s string) lsr   { return lsr(packSlots(s, 4)) << 15 }
func packRegion(s string) lsr   { return lsr(packSlots(s, 3)) }

// packSlots packs the first n characters of s into slots of 5 bits, with 0
// past the end of s. A space packs as 0 too, so padded subtags pack like others.
func packSlots(s string, n int) uint64 {
	var k uint64
	for i := range n {
		k <<= 5
		if i < len(s) {
			k |= uint64(s[i] & 31)
		}
	}
	return k
}

// appendText appends the language, script and region of l, joined by "-",
// with long for a long language and und for none.
func (l lsr) appendText(b []byte, long string) []byte {
	switch {
	case l&longLanguage != 0:
		b = append(b, long...)
	case l&languageMask == 0:
		b = append(b, "und"...)
	default:
		b = l.appendLanguage(b)
	}
	if l&scriptMask != 0 {
		b = l.appendScript(append(b, '-'))
	}
	if l&regionMask != 0 {
		b = l.appendRegion(append(b, '-'))
	}
	return b
}

// appendLanguage appends the language of l in lowercase.
func (l lsr) appendLanguage(b []byte) []byte {
	return appendSlots(b, uint64(l>>35), 3, 'a', 'a')
}

// appendScript appends the script of l in title case, such as Latn.
func (l lsr) appendScript(b []byte) []byte {
	return appendSlots(b, uint64(l>>15), 4, 'A', 'a')
}

// appendRegion appends the region of l in uppercase.
func (l lsr) appendRegion(b []byte) []byte {
	if l&31 != 0 {
		// Only a 3-digit region fills the last slot, and digits pack as 16 to 25.
		return appendSlots(b, uint64(l), 3, '0'-15, '0'-15)
	}
	return appendSlots(b, uint64(l), 3, 'A', 'A')
}

// appendSlots appends the characters in the low n slots of k up to an empty one.
// A slot of 1 is first for the first character and rest for the others,
// which lets a script be in title case.
func appendSlots(b []byte, k uint64, n int, first, rest byte) []byte {
	base := first - 1
	for shift := 5 * (n - 1); shift >= 0; shift -= 5 {
		c := byte(k >> shift & 31)
		if c == 0 {
			break
		}
		b = append(b, base+c)
		base = rest - 1
	}
	return b
}

// The language, script and region of l are those of a [Tag] with l,
// except that language returns "" for no language.

func (l lsr) language() string {
	if l&languageMask == 0 {
		return ""
	}
	return Tag{lsr: l}.Language()
}

func (l lsr) script() string {
	if l&scriptMask != 0 && !hasScript(l) {
		// Tag.Script reads an unlisted script from rest.
		var b [4]byte
		return string(l.appendScript(b[:0]))
	}
	return Tag{lsr: l}.Script()
}

func (l lsr) region() string { return Tag{lsr: l}.Region() }

// hasScript reports whether CLDR lists the script of l.
func hasScript(l lsr) bool {
	_, ok := scriptEntry(l)
	return ok
}

// slotIndex is a set of 15-bit keys, such as packed languages or regions,
// that ranks them without a search. bits has a bit per key, and ranks holds
// the number of keys before each word of bits.
type slotIndex struct {
	bits  [1 << 15 / 64]uint64
	ranks [1 << 15 / 64]uint16
}

func (x *slotIndex) has(k uint64) bool { return x.bits[k/64]&(1<<(k%64)) != 0 }

// rank returns the number of keys of x less than k.
func (x *slotIndex) rank(k uint64) int {
	w, bit := k/64, uint64(1)<<(k%64)
	return int(x.ranks[w]) + bits.OnesCount64(x.bits[w]&(bit-1))
}

// scriptEntry returns the entry of [scriptCodes] for the script of l,
// and reports whether CLDR lists the script.
// The hash has no collisions, so there is nothing to probe.
func scriptEntry(l lsr) (uint32, bool) {
	k := uint32(l>>15) & (1<<20 - 1)
	e := scriptCodes[k*scriptHash>>(32-scriptBits)]
	return e, e>>12 == k && k != 0
}

// The low bits of an entry of [scriptCodes].
const (
	rightToLeft = 1 << 11
	// scriptIndex masks the index in [scripts].
	scriptIndex = rightToLeft - 1
)

// packedID is a [languageID] with its language, script and region packed.
// long holds a language that doesn't fit.
type packedID struct {
	lsr      lsr
	long     string
	variants string
}

func (id languageID) packed() packedID {
	p := packedID{
		lsr:      packScript(id.script) | packRegion(id.region),
		variants: id.variants,
	}
	if len(id.language) > 3 {
		p.lsr |= longLanguage
		p.long = id.language
	} else {
		p.lsr |= packLanguage(id.language)
	}
	return p
}

// unpacked undoes [languageID.packed].
func (id packedID) unpacked() languageID {
	language := id.long
	if language == "" {
		language = id.lsr.language()
	}
	return languageID{language, id.lsr.script(), id.lsr.region(), id.variants}
}

func (id languageID) tag() Tag { return newTag(id.packed(), "", "") }

// newTag returns the tag of id and extensions. If src holds the joined subtags
// after the region, the rest of the tag is a substring of src.
func newTag(id packedID, extensions, src string) Tag {
	if unlistedLanguage(id.lsr) || id.lsr&scriptMask != 0 && !hasScript(id.lsr) {
		return unlistedTag(id, extensions, src)
	}
	t := Tag{lsr: id.lsr}
	switch {
	case id.long == "" && id.variants == "":
		t.rest = extensions
	case id.long == "" && extensions == "":
		t.rest = id.variants
	case id.variants == "" && extensions == "":
		t.rest = id.long
	default:
		var buf [128]byte
		b := buf[:0]
		for _, s := range [...]string{id.long, id.variants, extensions} {
			if s != "" {
				if len(b) > 0 {
					b = append(b, '-')
				}
				b = append(b, s...)
			}
		}
		t.rest = stringFrom(src, b)
	}
	return t
}

// unlistedLanguage reports whether l has a 3-letter language that CLDR doesn't list.
func unlistedLanguage(l lsr) bool {
	k := uint64(l>>35) & (1<<15 - 1)
	return k&31 != 0 && !languageCodes.has(k)
}

// unlistedTag is newTag for an id with a 3-letter language or a script
// that CLDR doesn't list. It keeps such a language in rest like a long one,
// followed by such a script, which lsr holds too.
func unlistedTag(id packedID, extensions, src string) Tag {
	var buf [128]byte
	b := append(buf[:0], id.long...)
	if unlistedLanguage(id.lsr) {
		b = id.lsr.appendLanguage(b)
		id.lsr = id.lsr&^languageMask | longLanguage
	}
	if id.lsr&scriptMask != 0 && !hasScript(id.lsr) {
		b = id.lsr.appendScript(append(b, '-'))
	}
	for _, s := range [...]string{id.variants, extensions} {
		if s != "" {
			b = append(append(b, '-'), s...)
		}
	}
	if len(b) > 0 && b[0] == '-' {
		b = b[1:]
	}
	return Tag{lsr: id.lsr, rest: stringFrom(src, b)}
}

// id returns the language identifier and the extensions of t.
func (t Tag) id() (packedID, string) {
	if t.rest == "" {
		return packedID{lsr: t.lsr}, ""
	}
	long, variants, extensions := t.split()
	return packedID{t.lsr, long, variants}, extensions
}

// cut returns the long language in t.rest, and the subtags of t.rest
// after it and after an unlisted script.
func (t Tag) cut() (long, rest string) {
	// cut inlines, so tags with neither make no call.
	if t.lsr&(longLanguage|scriptMask) == 0 {
		return "", t.rest
	}
	return t.cutPrefix()
}

// cutPrefix is cut for a tag with a long language or a script.
func (t Tag) cutPrefix() (long, rest string) {
	rest = t.rest
	if t.lsr&longLanguage != 0 {
		long, rest, _ = strings.Cut(rest, "-")
	}
	if rest != "" && t.lsr&scriptMask != 0 && !hasScript(t.lsr) {
		_, rest, _ = strings.Cut(rest, "-")
	}
	return long, rest
}

// split returns the long language, the variants and the extensions of t.rest.
func (t Tag) split() (long, variants, extensions string) {
	long, s := t.cut()
	// A singleton starts the extensions.
	for i := 0; i < len(s); {
		n := strings.IndexByte(s[i:], '-')
		if n < 0 {
			n = len(s) - i
		}
		if n == 1 {
			return long, s[:max(i-1, 0)], s[i:]
		}
		i += n + 1
	}
	return long, s, ""
}
