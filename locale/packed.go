package locale

import (
	"math/bits"
	"strings"

	"github.com/romshark/cldr/internal/localehook"
)

// lsr packs the language, script and region subtags of a language identifier
// as [localehook] describes, in the 3, 4 and 3 slots that [packSlots] fills.
// A language of 5 to 8 letters doesn't fit: lsr marks it with longLanguage
// and keeps it elsewhere, with its slots 0. The lsr of a Tag marks a language
// of 3 letters that CLDR doesn't list too, such as xyz, so that Tag.Language
// finds each language without a call.
type lsr uint64

const (
	languageMask = lsr(localehook.Language)
	scriptMask   = lsr(localehook.Script)
	regionMask   = lsr(localehook.Region)
	longLanguage = lsr(localehook.LongLanguage)
)

// und, Zzzz and ZZ packed, as packLanguage, packScript and packRegion pack them.
const (
	undLanguage = lsr(('u'&31)<<10|('n'&31)<<5|'d'&31) << 35
	zzzzScript  = lsr(('Z'&31)<<15|('z'&31)<<10|('z'&31)<<5|'z'&31) << 15
	zzRegion    = lsr(('Z'&31)<<10 | ('Z'&31)<<5)
)

func packLanguage(s string) lsr { return lsr(packSlots(s, 3)) << 35 }
func packScript(s string) lsr   { return lsr(packSlots(s, 4)) << 15 }
func packRegion(s string) lsr   { return lsr(packSlots(s, 3)) }

// packSlots returns s in n slots of 5 bits, which are 0 past the end of s.
// The last 5 bits of a letter, in either case, or of a digit aren't 0,
// and those of a space are, so padding packs like the end of s.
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

// appendText appends the language, script and region of l, joined by "-".
// The language is long if l marks one, or else und if l has none.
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

// appendLanguage appends the language in the slots of l in lowercase.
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
		// Only a region of 3 digits fills the last slot. A digit has 16 to 25.
		return appendSlots(b, uint64(l), 3, '0'-15, '0'-15)
	}
	return appendSlots(b, uint64(l), 3, 'A', 'A')
}

// appendSlots appends the characters in the n slots that end at bit 0 of k,
// up to the first 0. A slot c holds the character first-1+c,
// or rest-1+c past the first slot.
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

// The methods language, script and region of lsr are those of Tag,
// whose bodies hold the fast paths. language returns "" for no language.

func (l lsr) language() string {
	if l&languageMask == 0 {
		return ""
	}
	return Tag{lsr: l}.Language()
}

func (l lsr) script() string {
	if l&scriptMask != 0 && !hasScript(l) {
		// A Tag keeps such a script in rest, which l lacks.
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

// slotIndex ranks a set of keys of 15 bits, such as the slots of languages
// or regions, without a search: bits has a bit for each key, and ranks holds
// the number of keys before each word of bits.
type slotIndex struct {
	bits  [1 << 15 / 64]uint64
	ranks [1 << 15 / 64]uint16
}

// has reports whether x has k.
func (x *slotIndex) has(k uint64) bool { return x.bits[k/64]&(1<<(k%64)) != 0 }

// rank returns the number of keys of x less than k.
func (x *slotIndex) rank(k uint64) int {
	w, bit := k/64, uint64(1)<<(k%64)
	return int(x.ranks[w]) + bits.OnesCount64(x.bits[w]&(bit-1))
}

// scriptEntry returns the entry of scriptCodes of the script of l,
// and reports whether CLDR lists the script. Each is in the entry it hashes to.
func scriptEntry(l lsr) (uint32, bool) {
	k := uint32(l>>15) & (1<<20 - 1)
	e := scriptCodes[k*scriptHash>>(32-scriptBits)]
	return e, e>>12 == k && k != 0
}

// The bits of the entries of scriptCodes below the slots of the script.
const (
	// rightToLeft marks the scripts written right to left.
	rightToLeft = 1 << 11
	// scriptIndex holds the index of the script in scripts.
	scriptIndex = rightToLeft - 1
)

// packedID is a languageID with its language, script and region in lsr.
// long holds a language that lsr marks instead.
type packedID struct {
	lsr      lsr
	long     string
	variants string
}

// packed returns id packed.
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

// unpacked returns id with its subtags as strings,
// which are those of CLDR if it lists them.
func (id packedID) unpacked() languageID {
	language := id.long
	if language == "" {
		language = id.lsr.language()
	}
	return languageID{language, id.lsr.script(), id.lsr.region(), id.variants}
}

// tag returns the tag of id, without extensions.
func (id languageID) tag() Tag { return newTag(id.packed(), "", "") }

// newTag returns the tag of id with the extensions. If src holds the subtags
// that follow the region, joined, the tag holds them as a substring of src.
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

// unlistedLanguage reports whether l has a language of 3 letters that CLDR doesn't list.
func unlistedLanguage(l lsr) bool {
	k := uint64(l>>35) & (1<<15 - 1)
	return k&31 != 0 && !languageCodes.has(k)
}

// unlistedTag is newTag for id with a language of 3 letters or a script
// that CLDR doesn't list. The tag keeps such a language like a long one,
// and such a script after the language in rest too.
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

// cut returns the language of t.rest that lsr marks, and the subtags
// of t.rest that follow it and a script that CLDR doesn't list.
func (t Tag) cut() (long, rest string) {
	// Inlining spares a call to tags with neither.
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

// split returns the subtags of t.rest: the language that lsr marks,
// the variants and the extensions.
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
