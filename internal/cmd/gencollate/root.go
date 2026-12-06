package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/collation"
)

// sampleScripts maps the sample characters of FractionalUCA.txt to the
// scripts whose first primary weights they mark, as sampleCharsToScripts of
// genuca does. They are the sample characters of scriptMetadata.json of CLDR.
// Hiragana and Han also mark Hrkt, Hans and Hant.
var sampleScripts = map[rune]string{
	0x004C: "Latn", 0x03A9: "Grek", 0x03E2: "Copt", 0x042F: "Cyrl",
	0x2C00: "Glag", 0x1036B: "Perm", 0x10D3: "Geor", 0x0531: "Armn",
	0x05D0: "Hebr", 0x10900: "Phnx", 0x0800: "Samr", 0x0628: "Arab",
	0x0710: "Syrc", 0x0840: "Mand", 0x078C: "Thaa", 0x07CA: "Nkoo",
	0x2D30: "Tfng", 0x12A0: "Ethi", 0x0905: "Deva", 0x0995: "Beng",
	0x0A15: "Guru", 0x0A95: "Gujr", 0x0B15: "Orya", 0x0B95: "Taml",
	0x0C15: "Telu", 0x0C95: "Knda", 0x0D15: "Mlym", 0x0D85: "Sinh",
	0xABC0: "Mtei", 0xA800: "Sylo", 0xA882: "Saur", 0x11083: "Kthi",
	0x11152: "Mahj", 0x11183: "Shrd", 0x11208: "Khoj", 0x112BE: "Sind",
	0x1128F: "Mult", 0x11315: "Gran", 0x11392: "Tutg", 0x11412: "Newa",
	0x11484: "Tirh", 0x1158E: "Sidd", 0x1160E: "Modi", 0x11680: "Takr",
	0x1190C: "Diak", 0x119CE: "Nand", 0x1180B: "Dogr", 0x11717: "Ahom",
	0x11D10: "Gonm", 0x11D71: "Gong", 0x11DC6: "Tols", 0x1B83: "Sund",
	0x11005: "Brah", 0x10A00: "Khar", 0x11C0E: "Bhks", 0x0E17: "Thai",
	0x0EA5: "Laoo", 0xAA80: "Tavt", 0x0F40: "Tibt", 0x11A0B: "Zanb",
	0x11A5C: "Soyo", 0x11C72: "Marc", 0x1C00: "Lepc", 0xA840: "Phag",
	0x1900: "Limb", 0x1703: "Tglg", 0x1723: "Hano", 0x1743: "Buhd",
	0x1763: "Tagb", 0x1A00: "Bugi", 0x11EE5: "Maka", 0x1BC0: "Batk",
	0xA930: "Rjng", 0xA90A: "Kali", 0x1000: "Mymr", 0x10D12: "Rohg",
	0x11103: "Cakm", 0x1780: "Khmr", 0x1950: "Tale", 0x1980: "Talu",
	0x1A20: "Lana", 0x1E6D5: "Tayo", 0xAA00: "Cham", 0x1B05: "Bali",
	0xA984: "Java", 0x11F1B: "Kawi", 0x1826: "Mong", 0x1C5A: "Olck",
	0x1E5D0: "Onao", 0x13C4: "Cher", 0x104B5: "Osge", 0x14C0: "Cans",
	0x168F: "Ogam", 0x16A0: "Runr", 0x10CA1: "Hung", 0x10C00: "Orkh",
	0xA549: "Vaii", 0xA6A0: "Bamu", 0x16AE6: "Bass", 0x1E802: "Mend",
	0x16E40: "Medf", 0x16EA1: "Berf", 0x10D5D: "Gara", 0x1E909: "Adlm",
	0xAC00: "Hang", 0x304B: "Hira", 0x30AB: "Kana", 0x3105: "Bopo",
	0xA288: "Yiii", 0xA4D0: "Lisu", 0x16F00: "Plrd", 0x118B4: "Wara",
	0x11AC0: "Pauc", 0x16B1C: "Hmng", 0x1E108: "Hmnp", 0x1E290: "Toto",
	0x1E2E1: "Wcho", 0x1E4E6: "Nagm", 0x10280: "Lyci", 0x102A0: "Cari",
	0x10920: "Lydi", 0x10950: "Sidt", 0x10300: "Ital", 0x10330: "Goth",
	0x10414: "Dsrt", 0x10450: "Shaw", 0x1BC20: "Dupl", 0x10480: "Osma",
	0x10500: "Elba", 0x10537: "Aghb", 0x10582: "Vith", 0x105C2: "Todr",
	0x110D0: "Sora", 0x16A4F: "Mroo", 0x16ABC: "Tnsa", 0x11BC4: "Sunu",
	0x1611C: "Gukh", 0x16D45: "Krai", 0x10000: "Linb", 0x10647: "Lina",
	0x10800: "Cprt", 0x12FE5: "Cpmn", 0x10A60: "Sarb", 0x10A95: "Narb",
	0x10B00: "Avst", 0x10873: "Palm", 0x10896: "Nbat", 0x108F4: "Hatr",
	0x10840: "Armi", 0x10B40: "Prti", 0x10B60: "Phli", 0x10B8F: "Phlp",
	0x10FF1: "Elym", 0x10AD8: "Mani", 0x10F19: "Sogo", 0x10F42: "Sogd",
	0x10F7C: "Ougr", 0x10E88: "Yezi", 0x10FBF: "Chrs", 0x10380: "Ugar",
	0x103A0: "Xpeo", 0x12000: "Xsux", 0x13153: "Egyp", 0x109A0: "Merc",
	0x10980: "Mero", 0x14400: "Hluw", 0x18229: "Tang", 0x1B1C4: "Nshu",
	0x18C65: "Kits", 0x18F1A: "Jurc", 0x3EA10: "Seal", 0x5B57: "Hani",
	0xFDD0: "Zzzz",
}

// The sample characters of the special groups and of unassigned code points.
var sampleGroups = map[rune]int{
	0x00A0: collation.GroupSpace,
	0x201C: collation.GroupPunct,
	0x263A: collation.GroupSymbol,
	0x20AC: collation.GroupCurrency,
	0x0034: collation.GroupDigit,
}

// parseFractionalUCA adds the mappings of FractionalUCA.txt to the root
// builder b, as parseFractionalUCA of genuca does, with Han characters in
// radical-stroke order.
func parseFractionalUCA(b *builder, data []byte) error {
	r := b.root
	var unified, radicals hanOrder
	var version string
	var maxCodePoint rune
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	for lineNum := 1; sc.Scan(); lineNum++ {
		line := strings.TrimPrefix(sc.Text(), "\uFEFF")
		if line == "" || line[0] == '#' {
			continue
		}
		errorf := func(format string, args ...any) error {
			msg := fmt.Sprintf(format, args...)
			return fmt.Errorf("FractionalUCA.txt:%d: %s", lineNum, msg)
		}
		if line[0] == '[' {
			switch {
			case strings.HasPrefix(line, "[UCA version = "):
				version = strings.TrimPrefix(line, "[UCA version = ")
				version = strings.TrimSuffix(version, "]")
			case strings.HasPrefix(line, "[Unified_Ideograph "):
				for f := range strings.FieldsSeq(strings.TrimSuffix(
					line[len("[Unified_Ideograph "):], "]")) {
					lo, hi, _ := strings.Cut(f, "..")
					if hi == "" {
						hi = lo
					}
					first, err1 := strconv.ParseUint(lo, 16, 32)
					last, err2 := strconv.ParseUint(hi, 16, 32)
					if err1 != nil || err2 != nil {
						return errorf("range %q", f)
					}
					unified.add(rune(first), rune(last))
				}
			case line == "[radical end]":
				if !radicals.sameSet(&unified) {
					return errorf(
						"some of [Unified_Ideograph] missing from [radical] lines")
				}
				b.initHanRanges(radicals.ranges)
			case strings.HasPrefix(line, "[radical "):
				// Read the Han characters and ranges between : and ].
				_, list, ok1 := strings.Cut(line, ":")
				list, _, ok2 := strings.Cut(list, "]")
				if !ok1 || !ok2 || list == "" {
					return errorf("no Han characters listed between : and ]")
				}
				for list != "" {
					start, n := utf8.DecodeRuneInString(list)
					list = list[n:]
					end := start
					if strings.HasPrefix(list, "-") {
						end, n = utf8.DecodeRuneInString(list[1:])
						list = list[1+n:]
					}
					if radicals.containsSome(start, end) {
						return errorf(
							"U+%04X..U+%04X occur twice in the radical-stroke order",
							start, end)
					}
					if !unified.contains(start, end) {
						return errorf("U+%04X..U+%04X aren't Unified_Ideograph",
							start, end)
					}
					radicals.add(start, end)
				}
			case strings.HasPrefix(line, "[top_byte"):
				if strings.Contains(line, "COMPRESS") {
					f := strings.Fields(line)
					lead, err := strconv.ParseUint(f[1], 16, 8)
					if err != nil {
						return errorf("lead byte %q", f[1])
					}
					r.compressible[lead] = true
				}
			case strings.HasPrefix(line, "[fixed "):
				i := strings.LastIndexByte(line, ' ')
				v, err := strconv.ParseUint(strings.TrimSuffix(line[i+1:], "]"), 16, 8)
				if err != nil {
					return errorf("byte %q", line[i+1:])
				}
				r.fixed[line[:i]] = byte(v)
			}
			continue
		}

		// Read the prefix, the string and the CEs.
		head, rest, ok := strings.Cut(line, ";")
		if !ok {
			return errorf("no code point")
		}
		var prefix []rune
		if p, s, ok := strings.Cut(head, "|"); ok {
			var err error
			if prefix, err = parseCodePoints(p); err != nil {
				return errorf("prefix: %v", err)
			}
			head = s
		}
		s, err := parseCodePoints(head)
		if err != nil || len(s) == 0 {
			return errorf("code points %q", head)
		}
		rest, _, _ = strings.Cut(rest, "#")
		var ces []uint64
		for {
			rest = strings.TrimLeft(rest, " \t")
			if rest == "" {
				break
			}
			if len(ces) == collation.MaxExpansionLength {
				return errorf("too many CEs")
			}
			var ce uint64
			if ce, rest, err = b.parseCE(rest); err != nil {
				return errorf("%v", err)
			}
			ces = append(ces, ce)
		}
		if len(ces) == 0 {
			return errorf("no CEs")
		}
		if len(s) != 1 || s[0] != 0xfffe {
			if err := r.checkWeights(ces); err != nil {
				fmt.Fprintf(os.Stderr, "gencollate: FractionalUCA.txt:%d: skipped: %v\n",
					lineNum, err)
				continue
			}
		}

		p := uint32(ces[0] >> 32)
		if len(s) > 1 && s[0] == 0xfdd0 {
			// Contractions with U+FDD0 are only root elements.
			r.addRootElements(ces)
			if len(s) == 2 && len(ces) == 1 {
				switch s[1] {
				case 0x34:
					// The lead byte of numeric collation.
					r.numericPrimary = p
				case 0xff21:
					g := collation.GroupReservedBeforeLatin
					r.specialIndex[g] = r.addScriptStart(p)
				case 0xff3a:
					g := collation.GroupReservedAfterLatin
					r.specialIndex[g] = r.addScriptStart(p)
				}
			}
			continue
		}
		c := s[0]
		maxCodePoint = max(maxCodePoint, c)
		// The builder maps U+FFFD..U+FFFF to special CEs.
		if 0xfffd <= c && c <= 0xffff {
			continue
		}
		if len(s) >= 2 && c == 0xfdd1 {
			// The first primary weight of a script or group.
			c2 := s[1]
			if c2 == 0xfdd0 {
				// The first primary weight of unassigned code points. The limit
				// of their range is the first trailing primary weight.
				start := r.addScriptStart(collation.FirstUnassignedPrimary)
				r.scriptsIndex["Zzzz"] = start
				r.scriptStarts = append(r.scriptStarts,
					uint16(collation.FirstTrailingPrimary>>16&0xff00))
				continue
			}
			if g, ok := sampleGroups[c2]; ok {
				r.specialIndex[g] = r.addScriptStart(p)
			} else if script, ok := sampleScripts[c2]; ok {
				i := r.addScriptStart(p)
				r.scriptsIndex[script] = i
				switch script {
				case "Hira":
					r.scriptsIndex["Hrkt"] = i
				case "Hani":
					r.scriptsIndex["Hans"] = i
					r.scriptsIndex["Hant"] = i
				}
			} else {
				return errorf("unknown script of the sample character U+%04X", c2)
			}
		}
		if 0xe0000000 <= p && p < 0xf0000000 {
			return errorf("unexpected implicit or trailing primary weight")
		}
		b.add(string(prefix), string(s), ces)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if version == "" {
		return errors.New("FractionalUCA.txt: no UCA version")
	}
	if r.fixed["[fixed secondary common byte"] != collation.CommonByte ||
		r.fixed["[fixed tertiary common byte"] != collation.CommonByte {
		return errors.New("FractionalUCA.txt: unexpected common bytes")
	}
	b.setPrimaryRanges(maxCodePoint)
	return nil
}

// setPrimaryRanges replaces the CE32s of code points up to maxCodePoint+1
// whose single primary weights of 3 bytes increase by the same step
// with OffsetTag CE32s. It starts at U+0180, after the common Latin letters.
func (b *builder) setPrimaryRanges(maxCodePoint rune) {
	first, last := rune(-1), rune(-1)
	var firstPrimary, lastPrimary uint32
	step := -1
	for c := rune(0x180); c <= maxCodePoint+1; c++ {
		// 0 continues the range, 1 ends it and starts another,
		// -1 ends it without starting another.
		action := -1
		p := b.longPrimaryIfSingleCE(c)
		if p != 0 {
			action = 1
			if first >= 0 && c == last+1 && p > lastPrimary {
				d := diffThreeBytePrimaries(lastPrimary, p, b.isCompressiblePrimary(p))
				if first == last && d >= 2 || step == d {
					step = d
					last, lastPrimary = c, p
					action = 0
				}
			}
		}
		if action != 0 && first >= 0 {
			b.maybeSetPrimaryRange(first, last, firstPrimary, step)
			first, step = -1, -1
		}
		if action > 0 {
			first, last = c, c
			firstPrimary, lastPrimary = p, p
		}
	}
}

// parseCE parses a CE such as [0A 86, 05, 17] or [U+4E00, 10]
// at the start of s and returns the rest of s.
func (b *builder) parseCE(s string) (uint64, string, error) {
	if !strings.HasPrefix(s, "[") {
		return 0, s, fmt.Errorf("CE %q", s)
	}
	s = s[1:]
	if strings.HasPrefix(s, "U+") {
		// The CE of a code point, with another secondary or tertiary weight.
		i := 2
		for i < len(s) && isHex(s[i]) {
			i++
		}
		c, err := strconv.ParseUint(s[2:i], 16, 32)
		if err != nil || c > utf8.MaxRune {
			return 0, s, fmt.Errorf("code point %q", s)
		}
		ce, err := b.singleCE(rune(c))
		if err != nil {
			return 0, s, err
		}
		s = s[i:]
		if strings.HasPrefix(s, "]") {
			return ce, s[1:], nil
		}
		if !strings.HasPrefix(s, ",") {
			return 0, s, fmt.Errorf("CE %q", s)
		}
		w, s, err := parseWeight(strings.TrimLeft(s[1:], " \t"), ",]", 2)
		if err != nil {
			return 0, s, err
		}
		if s[0] == ']' {
			// [U+4E00, 10] sets the tertiary weight.
			return ce&0xffffffffffff0000 | uint64(w>>16), s[1:], nil
		}
		// [U+9F9C, 70, 20] sets the secondary and tertiary weights.
		ce = ce&0xffffffff00000000 | uint64(w)
		w, s, err = parseWeight(strings.TrimLeft(s[1:], " \t"), "]", 2)
		if err != nil {
			return 0, s, err
		}
		return ce | uint64(w>>16), s[1:], nil
	}
	p, s, err := parseWeight(s, ",", 4)
	if err != nil {
		return 0, s, err
	}
	sec, s, err := parseWeight(strings.TrimLeft(s[1:], " \t"), ",", 2)
	if err != nil {
		return 0, s, err
	}
	ter, s, err := parseWeight(strings.TrimLeft(s[1:], " \t"), "]", 2)
	if err != nil {
		return 0, s, err
	}
	return uint64(p)<<32 | uint64(sec) | uint64(ter>>16), s[1:], nil
}

// parseWeight parses a weight of up to maxBytes hexadecimal bytes separated by
// spaces, followed by one of separators, and returns it left-aligned in 32 bits
// with the rest of s, which starts with the separator.
func parseWeight(s, separators string, maxBytes int) (uint32, string, error) {
	var w uint32
	n := 0
	for len(s) >= 2 && isHex(s[0]) && isHex(s[1]) {
		v, _ := strconv.ParseUint(s[:2], 16, 8)
		if n == maxBytes || n != 0 && v <= 1 {
			// Too many bytes, or 00 or 01 inside a weight.
			return 0, s, fmt.Errorf("weight %q", s)
		}
		w = w<<8 | uint32(v)
		n++
		s = s[2:]
		if !strings.HasPrefix(s, " ") {
			break
		}
		s = s[1:]
	}
	if s == "" || !strings.ContainsRune(separators, rune(s[0])) {
		return 0, s, fmt.Errorf("weight %q", s)
	}
	for ; n < 4; n++ {
		w <<= 8
	}
	return w, s, nil
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'A' <= c && c <= 'F' || 'a' <= c && c <= 'f'
}

// checkWeights checks the bytes of the weights of ces, as readAnElement
// of genuca does. FractionalUCA.txt shouldn't have such weights.
func (r *rootBuilder) checkWeights(ces []uint64) error {
	for _, ce := range ces {
		compressible := false
		for j := 7; j >= 0; j-- {
			b := byte(ce >> (j * 8))
			if j <= 1 {
				// Tertiary bytes have 6 bits.
				b &= 0x3f
			}
			switch {
			case b == 1:
				return errors.New("weight byte 01")
			case j == 7 && b == 2:
				return errors.New("primary weight lead byte 02")
			case j == 7:
				compressible = r.compressible[b]
			case j == 6 && compressible && (b <= 3 || b == 0xff):
				// Second bytes 03 and FF terminate compression,
				// and 02 isn't used after compressible lead bytes.
				return fmt.Errorf("primary weight second byte %02X", b)
			}
		}
	}
	return nil
}

// hanOrder holds ranges of Han characters in order, as HanOrder of genuca
// does.
type hanOrder struct {
	// ranges holds the first and last code point of each range.
	ranges []rune
	set    map[rune]bool
}

func (h *hanOrder) add(start, end rune) {
	if n := len(h.ranges); n > 0 && h.ranges[n-1]+1 == start {
		h.ranges[n-1] = end
	} else {
		h.ranges = append(h.ranges, start, end)
	}
	if h.set == nil {
		h.set = make(map[rune]bool)
	}
	for c := start; c <= end; c++ {
		h.set[c] = true
	}
}

func (h *hanOrder) contains(start, end rune) bool {
	for c := start; c <= end; c++ {
		if !h.set[c] {
			return false
		}
	}
	return true
}

func (h *hanOrder) containsSome(start, end rune) bool {
	for c := start; c <= end; c++ {
		if h.set[c] {
			return true
		}
	}
	return false
}

func (h *hanOrder) sameSet(o *hanOrder) bool {
	if len(h.set) != len(o.set) {
		return false
	}
	for c := range h.set {
		if !o.set[c] {
			return false
		}
	}
	return true
}
