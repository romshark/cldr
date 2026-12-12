package translit

import (
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

// builtin returns the transform implemented in Go with the ID id of the
// registry, or nil.
func builtin(id string) *transform {
	var h handler
	switch strings.ToLower(id) {
	case "any-null":
		h = null{}
	case "any-remove":
		h = remove{}
	case "any-lower":
		h = caseMap(formLower)
	case "any-upper":
		h = caseMap(formUpper)
	case "any-title":
		h = title{}
	case "any-nfd":
		h = normalizer{}
	case "any-nfc":
		h = normalizer{compose: true}
	case "any-nfkd":
		h = normalizer{compat: true}
	case "any-nfkc":
		h = normalizer{compat: true, compose: true}
	case "any-hex", "any-hex/java":
		h = escape{prefix: `\u`, radix: 16, digits: 4, utf16: true}
	case "any-hex/unicode":
		h = escape{prefix: "U+", radix: 16, digits: 4}
	case "any-hex/c":
		h = escape{
			prefix: `\u`, radix: 16, digits: 4,
			supp: &escape{prefix: `\U`, radix: 16, digits: 8},
		}
	case "any-hex/xml":
		h = escape{prefix: "&#x", suffix: ";", radix: 16, digits: 1}
	case "any-hex/xml10":
		h = escape{prefix: "&#", suffix: ";", radix: 10, digits: 1}
	case "any-hex/perl":
		h = escape{prefix: `\x{`, suffix: "}", radix: 16, digits: 1}
	case "hex-any":
		h = unescape(unescapeAny)
	case "hex-any/unicode":
		h = unescape(unescapeAny[:1])
	case "hex-any/java":
		h = unescape(unescapeAny[1:2])
	case "hex-any/c":
		h = unescape(unescapeAny[1:3])
	case "hex-any/xml":
		h = unescape(unescapeAny[3:4])
	case "hex-any/xml10":
		h = unescape(unescapeAny[4:5])
	case "hex-any/perl":
		h = unescape(unescapeAny[5:6])
	case "any-breakinternal":
		// ICU breaks Thai and other text into words with dictionaries,
		// which this package lacks.
		h = null{}
	default:
		return nil
	}
	return &transform{h: h}
}

// null leaves text alone, as ICU's NullTransliterator.
type null struct{}

func (null) handle(t *text, pos *position, st *state) { pos.start = pos.limit }

// remove deletes text, as ICU's RemoveTransliterator.
type remove struct{}

func (remove) handle(t *text, pos *position, st *state) {
	n := pos.limit - pos.start
	t.replace(pos.start, pos.limit, nil)
	pos.contextLimit -= n
	pos.limit -= n
}

// The case forms of caseForm.
const (
	formLower = iota
	formUpper
	formTitle
)

// caseMap maps code points to their full lowercase or uppercase forms, as
// ICU's LowercaseTransliterator and UppercaseTransliterator in the root
// locale.
type caseMap int

func (m caseMap) handle(t *text, pos *position, st *state) {
	i := pos.start
	for i < pos.limit {
		out, ok := mapCase(t, i, pos, int(m))
		i = replaceCase(t, i, pos, out, ok)
	}
	pos.start = i
}

// mapCase returns the case form of the code point at i, and false if it is
// the code point, as ICU's ucase_toFullLower and ucase_toFullUpper and
// ucase_toFullTitle in the root locale.
func mapCase(t *text, i int, pos *position, form int) ([]rune, bool) {
	c := t.at(i)
	if c < 0x80 {
		switch {
		case form == formLower && 'A' <= c && c <= 'Z':
			return asciiLower[c-'A' : c-'A'+1], true
		case form != formLower && 'a' <= c && c <= 'z':
			return asciiUpper[c-'a' : c-'a'+1], true
		}
		return nil, false
	}
	// Σ is final, ς, after a cased letter and not before one, skipping
	// case-ignorable code points.
	if c == 'Σ' && form == formLower &&
		!casedAround(t, i+1, pos.contextLimit, 1) &&
		casedAround(t, i-1, pos.contextStart-1, -1) {
		return finalSigma, true
	}
	return caseForm(c, form)
}

var (
	asciiLower = []rune("abcdefghijklmnopqrstuvwxyz")
	asciiUpper = []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	finalSigma = []rune("ς")
)

// casedAround reports whether a cased code point follows the case-ignorable
// ones from i, before end, in the direction dir, as ICU's
// isFollowedByCasedLetter.
func casedAround(t *text, i, end, dir int) bool {
	for ; i != end; i += dir {
		cased, ignorable := caseType(t.at(i))
		if !ignorable {
			return cased
		}
	}
	return false
}

// replaceCase replaces the code point at i with out if ok, and returns the
// index after it.
func replaceCase(t *text, i int, pos *position, out []rune, ok bool) int {
	if !ok {
		return i + 1
	}
	t.replace(i, i+1, out)
	delta := len(out) - 1
	pos.limit += delta
	pos.contextLimit += delta
	return i + len(out)
}

// title maps the first cased code point after one that is neither cased nor
// case-ignorable to titlecase, and the others to lowercase, as ICU's
// TitlecaseTransliterator.
type title struct{}

func (title) handle(t *text, pos *position, st *state) {
	if pos.start >= pos.limit {
		return
	}
	// ICU titlecases at the start and after a code point that is neither
	// cased nor case-ignorable, but looks back only at one code point.
	doTitle := true
	if i := pos.start - 1; i >= pos.contextStart {
		cased, ignorable := caseType(t.at(i))
		doTitle = !cased && !ignorable
	}
	i := pos.start
	for i < pos.limit {
		cased, ignorable := caseType(t.at(i))
		form := formLower
		if doTitle {
			form = formTitle
		}
		out, ok := mapCase(t, i, pos, form)
		doTitle = !cased && !ignorable
		i = replaceCase(t, i, pos, out, ok)
	}
	pos.start = i
}

// normalizer normalizes text, as ICU's NormalizationTransliterator.
type normalizer struct {
	compat, compose bool
}

func (n normalizer) handle(t *text, pos *position, st *state) {
	// Normalization changes nothing below U+00A0, nor below U+00C0 but for
	// compatibility.
	low := rune(0xC0)
	if n.compat {
		low = 0xA0
	}
	i := pos.start
	for i < pos.limit && t.at(i) < low {
		i++
	}
	if i == pos.limit {
		pos.start = i
		return
	}
	// The code point before may compose with the next.
	if n.compose && i > pos.start {
		i--
	}
	src := t.appendTo(st.out[:0], i, pos.limit)
	out := normalize(st.nested().out[:0], src, n.compat, n.compose)
	st.out, st.nested().out = src, out
	if !slices.Equal(src, out) {
		t.replace(i, pos.limit, out)
		delta := len(out) - len(src)
		pos.limit += delta
		pos.contextLimit += delta
	}
	pos.start = pos.limit
}

// The Hangul syllables and their conjoining jamo.
const (
	hangulBase  = 0xAC00
	hangulCount = 11172
	jamoLBase   = 0x1100
	jamoVBase   = 0x1161
	jamoTBase   = 0x11A7
	jamoVCount  = 21
	jamoTCount  = 28
	jamoLCount  = 19
)

// normalize appends the normalization of src to dst: NFD, NFC, NFKD or NFKC.
func normalize(dst, src []rune, compat, compose bool) []rune {
	d := &nfd
	if compat {
		d = &nfkd
	}
	start := len(dst)
	for _, c := range src {
		if s := c - hangulBase; 0 <= s && s < hangulCount {
			dst = append(dst, jamoLBase+s/(jamoVCount*jamoTCount),
				jamoVBase+s%(jamoVCount*jamoTCount)/jamoTCount)
			if s%jamoTCount != 0 {
				dst = append(dst, jamoTBase+s%jamoTCount)
			}
			continue
		}
		if m := d.get(c); m != nil {
			dst = append(dst, m...)
			continue
		}
		dst = append(dst, c)
	}
	// Order the runs of nonzero combining classes.
	s := dst[start:]
	for i := 0; i < len(s); {
		if cccOf(s[i]) == 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && cccOf(s[j]) != 0 {
			j++
		}
		if j-i > 1 {
			slices.SortStableFunc(s[i:j], func(a, b rune) int {
				return int(cccOf(a)) - int(cccOf(b))
			})
		}
		i = j
	}
	if compose {
		dst = append(dst[:start], composeNFC(s)...)
	}
	return dst
}

// composeNFC composes the canonical decomposition s in place.
func composeNFC(s []rune) []rune {
	starter := -1
	w := 0
	var lastCCC uint8
	for _, c := range s {
		ccc := cccOf(c)
		// c composes with the starter unless a code point between them
		// has the combining class 0 or one at least that of c. No code point
		// below U+0300 composes with a preceding one.
		if starter >= 0 && c >= 0x300 &&
			(w == starter+1 || lastCCC != 0 && lastCCC < ccc) {
			if p, ok := composePair(s[starter], c); ok {
				s[starter] = p
				continue
			}
		}
		if ccc == 0 {
			starter = w
		}
		s[w] = c
		w++
		lastCCC = ccc
	}
	return s[:w]
}

// composePair returns the primary composite of a and b.
func composePair(a, b rune) (rune, bool) {
	if l, v := a-jamoLBase, b-jamoVBase; 0 <= l && l < jamoLCount &&
		0 <= v && v < jamoVCount {
		return hangulBase + (l*jamoVCount+v)*jamoTCount, true
	}
	if s, t := a-hangulBase, b-jamoTBase; 0 <= s && s < hangulCount &&
		s%jamoTCount == 0 && 0 < t && t < jamoTCount {
		return a + t, true
	}
	i, ok := phash.FindUint64(&compositions, uint64(a)<<32|uint64(b))
	if !ok {
		return 0, false
	}
	return composites[i], true
}

// escape replaces code points with hexadecimal or decimal escapes, as ICU's
// EscapeTransliterator.
type escape struct {
	prefix, suffix string
	radix, digits  int
	utf16          bool    // Whether to escape the UTF-16 of code points.
	supp           *escape // The escape of supplementary code points.
}

func (e escape) handle(t *text, pos *position, st *state) {
	i := pos.start
	for i < pos.limit {
		c := t.at(i)
		buf := st.out[:0]
		switch {
		case c > 0xFFFF && e.utf16:
			c -= 0x10000
			buf = e.appendEscape(buf, 0xD800+c>>10)
			buf = e.appendEscape(buf, 0xDC00+c&0x3FF)
		case c > 0xFFFF && e.supp != nil:
			buf = e.supp.appendEscape(buf, c)
		default:
			buf = e.appendEscape(buf, c)
		}
		st.out = buf
		t.replace(i, i+1, buf)
		i += len(buf)
		pos.limit += len(buf) - 1
		pos.contextLimit += len(buf) - 1
	}
	pos.start = i
}

func (e *escape) appendEscape(buf []rune, c rune) []rune {
	for _, p := range e.prefix {
		buf = append(buf, p)
	}
	n := 1
	for r := e.radix; r <= int(c); r *= e.radix {
		n++
	}
	for range e.digits - n {
		buf = append(buf, '0')
	}
	start := len(buf)
	for range n {
		buf = append(buf, rune("0123456789ABCDEF"[int(c)%e.radix]))
		c /= rune(e.radix)
	}
	slices.Reverse(buf[start:])
	for _, s := range e.suffix {
		buf = append(buf, s)
	}
	return buf
}

// unescapeSpec is an escape that ICU's UnescapeTransliterator replaces.
type unescapeSpec struct {
	prefix, suffix     string
	radix              int
	minDigits, maxDigs int
}

// unescapeAny lists the escapes of Hex-Any in the order that ICU tries them.
var unescapeAny = []unescapeSpec{
	{"U+", "", 16, 4, 6},
	{`\u`, "", 16, 4, 4},
	{`\U`, "", 16, 8, 8},
	{"&#x", ";", 16, 1, 6},
	{"&#", ";", 10, 1, 7},
	{`\x{`, "}", 16, 1, 6},
}

// unescape replaces escapes with the code points they stand for, as ICU's
// UnescapeTransliterator.
type unescape []unescapeSpec

func (specs unescape) handle(t *text, pos *position, st *state) {
	start, limit := pos.start, pos.limit
	for start < limit {
		for _, sp := range specs {
			s, ok := matchString(t, start, limit, sp.prefix)
			if !ok {
				continue
			}
			u := 0
			n := 0
			for s < limit && n < sp.maxDigs {
				d := digitValue(t.at(s), sp.radix)
				if d < 0 {
					break
				}
				s++
				u = u*sp.radix + d
				n++
			}
			if n < sp.minDigits {
				continue
			}
			if s, ok = matchString(t, s, limit, sp.suffix); !ok {
				continue
			}
			// ICU drops a code point past U+10FFFF.
			var out []rune
			if u <= maxRune {
				out = []rune{rune(u)}
			}
			// A trail surrogate after a lead one forms a code point, as
			// in UTF-16.
			from := start
			if 0xDC00 <= u && u <= 0xDFFF && start > 0 {
				if p := t.at(start - 1); 0xD800 <= p && p <= 0xDBFF {
					from = start - 1
					out[0] = 0x10000 + (p-0xD800)<<10 + rune(u) - 0xDC00
				}
			}
			t.replace(from, s, out)
			limit -= s - from - len(out)
			start = from
			break
		}
		if start < limit {
			start++
		}
	}
	pos.contextLimit += limit - pos.limit
	pos.limit = limit
	pos.start = start
}

// matchString reports whether s is at i in t before limit, and returns the
// index after it.
func matchString(t *text, i, limit int, s string) (int, bool) {
	for _, c := range s {
		if i >= limit || t.at(i) != c {
			return i, false
		}
		i++
	}
	return i, true
}

// digitValue returns the value of the digit c in radix, or -1, as ICU's
// u_digit: a decimal digit or a Latin letter, fullwidth or not.
func digitValue(c rune, radix int) int {
	v := -1
	switch {
	case '0' <= c && c <= '9':
		v = int(c - '0')
	case 'a' <= c && c <= 'z':
		v = int(c-'a') + 10
	case 'A' <= c && c <= 'Z':
		v = int(c-'A') + 10
	case 0xFF41 <= c && c <= 0xFF5A:
		v = int(c-0xFF41) + 10
	case 0xFF21 <= c && c <= 0xFF3A:
		v = int(c-0xFF21) + 10
	case c >= 0x80:
		v = decimalValue(c)
	}
	if v >= radix {
		return -1
	}
	return v
}

// decimalValue returns the value of the decimal digit c, of the general
// category Nd, or -1. Unicode encodes the digits from 0 to 9 in order.
func decimalValue(c rune) int {
	if gcRuns.get(c) != gcNd {
		return -1
	}
	// Find the first digit of the run of Nd code points.
	i, found := slices.BinarySearch(gcRuns.starts, c)
	if !found {
		i--
	}
	return int(c-gcRuns.starts[i]) % 10
}
