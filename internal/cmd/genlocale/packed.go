package main

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

// packLSR returns the language, script and region packed like the lsr
// of package locale, which holds languages of up to 3 letters.
func packLSR(language, script, region string) uint64 {
	if len(language) > 3 {
		panic(fmt.Sprintf("language %q of more than 3 letters", language))
	}
	return packSlots(packSlots(packSlots(0, language, 3), script, 4), region, 3)
}

// lsrMask returns the masks of package locale of the language, script and region
// that has, for a packed rule.
func lsrMask(has [3]bool) string {
	var masks []string
	for i, name := range [...]string{"languageMask", "scriptMask", "regionMask"} {
		if has[i] {
			masks = append(masks, name)
		}
	}
	if len(masks) == 0 {
		return "0"
	}
	return strings.Join(masks, " | ")
}

// slotWords is the number of words of the bits of a slotIndex.
const slotWords = 1 << 15 / 64

// slotIndex returns a slotIndex of package locale of keys,
// such as the slots of languages, as Go source.
func slotIndex(keys []uint64) string {
	var words [slotWords]uint64
	for _, k := range keys {
		if k >= 1<<15 {
			panic(fmt.Sprintf("slot index key %#x", k))
		}
		words[k/64] |= 1 << (k % 64)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "slotIndex{\nbits: [%d]uint64{", slotWords)
	n := 0
	for w, word := range words {
		if word != 0 {
			if n%4 == 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "%#x: %#x, ", w, word)
			n++
		}
	}
	fmt.Fprintf(&b, "\n},\nranks: [%d]uint16{", slotWords)
	rank, n := 0, 0
	for w, word := range words {
		if rank != 0 {
			if n%8 == 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "%#x: %d, ", w, rank)
			n++
		}
		rank += bits.OnesCount64(word)
	}
	b.WriteString("\n},\n}")
	return b.String()
}

// rank returns the rank of k in a slotIndex of keys: the number of keys less than k.
func rank(keys []uint64, k uint64) int {
	n := 0
	for _, key := range keys {
		if key < k {
			n++
		}
	}
	return n
}

// codeSlots returns codes of up to n characters in n slots of 5 bits.
func codeSlots(codes []string, n int) []uint64 {
	keys := make([]uint64, len(codes))
	for i, c := range codes {
		if len(c) > n {
			panic(fmt.Sprintf("code %q of more than %d characters", c, n))
		}
		keys[i] = packSlots(0, c, n)
	}
	return keys
}

// writeCodeIndexes writes the slot indexes of the languages and the regions
// of package locale, which are in the order of codeSet, and the strings
// of the codes that it finds by their slots alone.
func writeCodeIndexes(writef func(string, ...any), languages, regions []string) {
	keys := codeSlots(languages, 3)
	if !slices.IsSorted(keys) {
		panic("languages not in the order of their slots")
	}
	writef("\n// languageCodes ranks the slots of languages, which are in their order.\n")
	writef("var languageCodes = %s\n", slotIndex(keys))
	writef("\n// regionCodes holds the slots of regions.\n")
	writef("var regionCodes = %s\n", slotIndex(codeSlots(regions, 3)))

	// A pair of letters is at 2*(32*a + b), where a and b are their slots,
	// 1 to 26, and a triple of digits at 3*(100*a + 10*b + c), where a, b and c
	// are the digits. Package locale computes these offsets from slots of 15 bits,
	// so the strings are long enough for any slots, with "-" elsewhere.
	var lower, upper, digits strings.Builder
	for a := range 32 {
		for b := range 32 {
			if a < 1 || a > 26 || b < 1 || b > 26 {
				lower.WriteString("--")
				continue
			}
			lower.WriteString(string(rune('a'-1+a)) + string(rune('a'-1+b)))
		}
	}
	lower.WriteString("--")
	upper.WriteString(strings.ToUpper(lower.String()))
	for i := range 1000 {
		fmt.Fprintf(&digits, "%03d", i)
	}
	digits.WriteString(strings.Repeat("-", 3*(15*111+1)-digits.Len()))
	writef("\n// lowerPairs and upperPairs hold each pair of letters, " +
		"such as aa and AA,\n" +
		"// at 2*(32*a + b), where a and b are the slots of the letters.\n" +
		"// digitTriples holds each triple of digits, such as 000,\n" +
		"// at 3*(100*a + 10*b + c), where a, b and c are the digits.\n" +
		"// Each is long enough for the offset of any slots.\n")
	writef("const (\nlowerPairs = %q\nupperPairs = %q\ndigitTriples = %q\n)\n",
		lower.String(), upper.String(), digits.String())
}

// The entries of the scriptCodes of package locale hold the key, the slots
// of a script, the rightToLeft bit and the index of the script in scripts.
const (
	scriptKeyShift    = 12
	scriptRightToLeft = 1 << 11
)

// writeScriptCodes writes scriptCodes, the hash table of package locale
// of scripts, in the order of codeSet, marking those of rightToLeft.
// Its hash has no collisions, so that each script is in the slot it hashes to.
func writeScriptCodes(writef func(string, ...any), scripts, rightToLeft []string) {
	if len(scripts) >= scriptRightToLeft {
		panic("too many scripts")
	}
	keys := make([]uint32, len(scripts))
	for i, k := range codeSlots(scripts, 4) {
		keys[i] = uint32(k)
	}
	bits, m := scriptHash(keys)
	entries := make([]uint32, 1<<bits)
	for i, k := range keys {
		e := k<<scriptKeyShift | uint32(i)
		if slices.Contains(rightToLeft, scripts[i]) {
			e |= scriptRightToLeft
		}
		entries[k*m>>(32-bits)] = e
	}
	for _, s := range rightToLeft {
		if !slices.Contains(scripts, s) {
			panic(fmt.Sprintf("right-to-left script %q not valid", s))
		}
	}
	writef("\n// scriptCodes finds the scripts by their slots k, each in the entry\n" +
		"// k*scriptHash>>(32-scriptBits): k<<12 | rightToLeft | the index in scripts.\n")
	writef("const (\nscriptHash = %#x\nscriptBits = %d\n)\n", m, bits)
	writef("\nvar scriptCodes = [1 << scriptBits]uint32{")
	n := 0
	for h, e := range entries {
		if e != 0 {
			if n%4 == 0 {
				writef("\n")
			}
			writef("%d: %#x, ", h, e)
			n++
		}
	}
	writef("\n}\n")
}

// scriptHash returns the number of bits of a hash k*m>>(32-bits) and its
// multiplier m, so that the hashes of keys don't collide. It starts from
// 8 slots per key and tries 2 million multipliers for each number of bits.
func scriptHash(keys []uint32) (bits int, m uint32) {
	for bits = 1; 1<<bits < 8*len(keys); bits++ {
	}
	for ; bits <= 16; bits++ {
		seen := make([]bool, 1<<bits)
	next:
		for m = 0x9e3779b1; m < 0x9e3779b1+2<<21; m += 2 {
			clear(seen)
			for _, k := range keys {
				h := k * m >> (32 - bits)
				if seen[h] {
					continue next
				}
				seen[h] = true
			}
			return bits, m
		}
	}
	panic("no hash of scripts without collisions")
}

// packedRule returns the packedRule of package locale of r as Go source.
func packedRule(r rule) string {
	// A territory alias with more than one region leaves them to aliasRules.
	to := r.to
	if r.regions != nil {
		to.region = ""
	}
	return fmt.Sprintf("{%#x, %#x, %s, %t}",
		packLSR(r.from.language, r.from.script, r.from.region),
		packLSR(to.language, to.script, to.region),
		lsrMask([3]bool{r.from.language != "", r.from.script != "", r.from.region != ""}),
		r.regions != nil)
}

// writePairs writes name, the sorted pairs of packed identifiers of pairs,
// such as the likely subtags of und-AF.
func writePairs(writef func(string, ...any), name, doc string, pairs [][2]languageID) {
	type pair struct {
		k, v    uint64
		comment string
	}
	packed := make([]pair, len(pairs))
	for i, p := range pairs {
		k, ok := packID(p[0])
		v, ok2 := packID(p[1])
		if !ok || !ok2 {
			panic(fmt.Sprintf("%s: %s, %s, which don't pack", name, p[0], p[1]))
		}
		packed[i] = pair{k, v, fmt.Sprintf("%s: %s", p[0], p[1])}
	}
	slices.SortFunc(packed, func(a, b pair) int { return cmp.Compare(a.k, b.k) })
	writef("\n%s\nvar %s = [...][2]lsr{\n", doc, name)
	for _, p := range packed {
		writef("{%#x, %#x}, // %s\n", p.k, p.v, p.comment)
	}
	writef("}\n")
}
