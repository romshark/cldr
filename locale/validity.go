package locale

import (
	"fmt"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/localehook"
	"github.com/romshark/cldr/internal/phash"
)

func init() { localehook.IsScript = isScript }

// isScript reports whether CLDR lists the script code, ignoring case.
func isScript(code string) bool { return scripts.contains(code) }

// Validate returns an error if t isn't a [valid] Unicode locale identifier.
// [Parse] checks only that it is well-formed. The error names the invalid subtag:
//
//	locale.MustParse("en-YY").Validate()
//	// locale: validating "en-YY": invalid region "YY"
//
// CLDR defines no attributes of the u extension and no extensions other than
// t, u and x, so Validate rejects them. Deprecated codes are valid,
// but Parse replaces many of them.
//
// To avoid allocating the error, use [Tag.ValidityError].
//
// [valid]: https://www.unicode.org/reports/tr35/#Unicode_locale_identifier
func (t Tag) Validate() error {
	if err := t.ValidityError(); !err.IsZero() {
		return err
	}
	return nil
}

// ValidityError is like [Tag.Validate], but doesn't allocate.
// It returns the zero [ValidityError] if t is valid:
//
//	if err := t.ValidityError(); !err.IsZero() {
//		fmt.Println(err) // locale: validating "en-YY": invalid region "YY"
//	}
//
// Don't return it as an error without checking [ValidityError.IsZero],
// since its zero value isn't nil:
//
//	func check(t locale.Tag) error {
//		return t.ValidityError() // Wrong: never nil, even if t is valid.
//	}
func (t Tag) ValidityError() ValidityError {
	err := t.validate()
	if !err.IsZero() {
		err.tag = t
	}
	return err
}

func (t Tag) validate() ValidityError {
	id, extensions := t.id()
	if err := validatePacked(id); !err.IsZero() {
		return err
	}
	if extensions == "" {
		return ValidityError{}
	}
	// The extensions of a Tag are canonical: well-formed, in lowercase,
	// and sorted by their singletons, with the private use subtags last.
	var buf [32]string
	subtags, _ := split(buf[:0], extensions)
	p := parser{src: &extensions, subtags: subtags}
	for p.i < len(p.subtags) {
		switch singleton := p.next(); singleton {
		case "t":
			if isLanguage(p.peek()) {
				// validateID ignores case, so the subtags can stay in lowercase.
				var id languageID
				_ = p.languageSubtags(&id)
				if err := validateID(id); !err.IsZero() {
					err.inT = true
					return err
				}
			}
			for len(p.peek()) == 2 {
				key := p.next()
				if err := validateField(field{key, p.value(key)}); !err.IsZero() {
					return err
				}
			}
		case "u":
			if len(p.peek()) >= 3 {
				return ValidityError{what: "attribute", subtag: p.peek()}
			}
			for len(p.peek()) == 2 {
				key := p.next()
				f := field{key, p.value(key)}
				if err := validateField(f); !err.IsZero() {
					return err
				}
				// TR35 requires only the subdivision of sd to be in the region,
				// so en-GB-u-rg-uszzzz is valid.
				r := id.lsr.region()
				if f.key == "sd" && r != "" && !hasPrefixFold(f.value, r) {
					return ValidityError{
						what:   "value",
						subtag: f.value,
						key:    f.key,
						region: r,
					}
				}
			}
		case "x":
			return ValidityError{}
		default:
			return ValidityError{what: "extension", subtag: singleton}
		}
	}
	return ValidityError{}
}

// hasPrefixFold reports whether s starts with prefix, ignoring case.
func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// validatePacked is [validateID] for a packed id. The error leaves out
// a subtag that lsr holds, which Error reads from the tag.
func validatePacked(id packedID) ValidityError {
	switch l := id.lsr; {
	case id.long != "":
		return ValidityError{what: "language", subtag: id.long}
	case l&languageMask != 0 && !languageCodes.has(uint64(l>>35)&(1<<15-1)):
		return ValidityError{what: "language"}
	case l&scriptMask != 0 && !hasScript(l):
		return ValidityError{what: "script"}
	case l&regionMask != 0 && !regionCodes.has(uint64(l&regionMask)):
		return ValidityError{what: "region"}
	}
	if id.variants != "" {
		for v := range strings.SplitSeq(id.variants, "-") {
			if !variants.contains(v) {
				return ValidityError{what: "variant", subtag: v}
			}
		}
	}
	return ValidityError{}
}

// validateID returns an error if the validity data doesn't list a subtag of id.
func validateID(id languageID) ValidityError {
	switch {
	case id.language != "" && !languages.contains(id.language):
		return ValidityError{what: "language", subtag: id.language}
	case id.script != "" && !scripts.contains(id.script):
		return ValidityError{what: "script", subtag: id.script}
	case id.region != "" && !regions.contains(id.region):
		return ValidityError{what: "region", subtag: id.region}
	}
	if id.variants != "" {
		for v := range strings.SplitSeq(id.variants, "-") {
			if !variants.contains(v) {
				return ValidityError{what: "variant", subtag: v}
			}
		}
	}
	return ValidityError{}
}

// validateField returns an error if f isn't a key of the u or t extension
// with a valid value.
func validateField(f field) ValidityError {
	k, ok := phash.Find(&keyIDs, f.key)
	switch {
	case !ok:
		return ValidityError{what: "key", subtag: f.key}
	case !keys[k].valid(f.value):
		return ValidityError{what: "value", subtag: f.value, key: f.key}
	}
	return ValidityError{}
}

// ValidityError names the subtag of a tag that isn't valid.
// Zero value means that the tag is valid.
type ValidityError struct {
	tag Tag
	// what is the kind of subtag, such as "region" or "value".
	what string
	// subtag is the invalid subtag, or the subtags of a value joined by "-".
	// It is "" for the language, script or region of tag, which Error reads.
	subtag string
	// key is the key of a value. region is the region of the tag
	// if the value of sd isn't in it.
	key, region string
	// inT reports whether the subtag belongs to the language identifier
	// of the t extension.
	inT bool
}

// IsZero reports whether e is zero, which means that the tag is valid.
func (e ValidityError) IsZero() bool { return e.what == "" }

// Error constructs and returns the message of e.
func (e ValidityError) Error() string {
	if e.IsZero() {
		return "locale: valid"
	}
	subtag := e.subtag
	if subtag == "" && !e.inT {
		switch e.what {
		case "language":
			subtag = e.tag.Language()
		case "script":
			subtag = e.tag.Script()
		case "region":
			subtag = e.tag.Region()
		}
	}
	// The t extension has its subtags in lowercase.
	switch e.what {
	case "script":
		subtag = title(subtag)
	case "region":
		subtag = strings.ToUpper(subtag)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "locale: validating %q: invalid ", e.tag)
	if e.what == "value" && subtag == "" {
		b.WriteString("empty value")
	} else {
		fmt.Fprintf(&b, "%s %q", e.what, subtag)
	}
	if e.key != "" {
		fmt.Fprintf(&b, " of key %q", e.key)
	}
	if e.region != "" {
		fmt.Fprintf(&b, " for region %q", e.region)
	}
	if e.inT {
		b.WriteString(" in the t extension")
	}
	return b.String()
}

// codeSet is a set of codes in canonical case, such as the language subtags.
// codes holds them sorted, each padded with spaces to width bytes.
// A code is in uppercase up to the index upper and in lowercase from there:
// upper is 1 for the scripts, such as Latn, and 3 for the regions, such as US.
type codeSet struct {
	width, upper int
	codes        string
}

// contains reports whether s holds code, ignoring case.
func (s codeSet) contains(code string) bool {
	_, ok := s.find(code)
	return ok
}

// find returns the code of s that equals code, ignoring case,
// and reports whether s holds it.
func (s codeSet) find(code string) (string, bool) {
	if code == "" || len(code) > s.width {
		return "", false
	}
	// Genlocale writes codes of at most 8 characters, like subtags,
	// so that a code and its padding fit in a uint64.
	var b [8]byte
	key := s.appendCase(b[:0], code)
	for len(key) < s.width {
		key = append(key, ' ')
	}
	k := pack(key)
	w, n := s.width, len(s.codes)/s.width
	lo, hi := 0, n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if pack(s.codes[m*w:(m+1)*w]) < k {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == n || pack(s.codes[lo*w:(lo+1)*w]) != k {
		return "", false
	}
	return s.codes[lo*w : lo*w+len(code)], true
}

// pack returns the bytes of s, at most 8, as the digits of a number in base 256,
// so that comparing the numbers of strings of the same length compares the strings.
func pack[S string | []byte](s S) uint64 {
	var n uint64
	for i := range len(s) {
		n = n<<8 | uint64(s[i])
	}
	return n
}

// canonical returns code in the case of the codes of s, such as Latn for latn.
// It allocates only if s doesn't hold code and code isn't in that case.
func (s codeSet) canonical(code string) string {
	for i := range len(code) {
		c := code[i]
		if i < s.upper && 'a' <= c && c <= 'z' || i >= s.upper && 'A' <= c && c <= 'Z' {
			if found, ok := s.find(code); ok {
				return found
			}
			var b [8]byte
			return string(s.appendCase(b[:0], code))
		}
	}
	return code
}

// appendCase appends code to b in the case of the codes of s.
func (s codeSet) appendCase(b []byte, code string) []byte {
	for i := range len(code) {
		c := code[i]
		switch {
		case i < s.upper && 'a' <= c && c <= 'z':
			c -= 'a' - 'A'
		case i >= s.upper && 'A' <= c && c <= 'Z':
			c += 'a' - 'A'
		}
		b = append(b, c)
	}
	return b
}

// valueType is the value type of a key according to TR35:
// how many subtags its value may have.
type valueType uint8

const (
	// valueSingle allows one type, which may have more than one subtag
	// if the bcp47 data lists it so, such as the calendar islamic-civil.
	valueSingle valueType = iota
	// valueIncremental allows a type with more than one subtag if the bcp47 data
	// lists it and each of its prefixes, such as islamic-umalqura and islamic.
	valueIncremental
	// valueMultiple allows a sequence of types, each at most once.
	valueMultiple
	// valueAny allows a sequence of types.
	valueAny
)

// indirectTypes is a set of the indirect type names of TR35, such as REORDER_CODE,
// which stand for sets of values.
type indirectTypes uint8

const (
	// codepoints stands for a code point of 4 to 6 hexadecimal digits up to 10FFFF.
	codepoints indirectTypes = 1 << iota
	// privateUse stands for any subtag.
	privateUse
	// reorderCode stands for the reorder codes of the root collation.
	reorderCode
	// rgKeyValue stands for a subdivision with the status regular or unknown.
	rgKeyValue
	// scriptCode stands for a script subtag.
	scriptCode
	// subdivisionCode stands for a subdivision with a status other than unknown.
	subdivisionCode
)

// keyValues holds the values of a key of the u or t extension according to
// the bcp47 data of CLDR. TR35 calls the subtags of a value its types.
type keyValues struct {
	valueType valueType
	// indirect holds the indirect type names of the key.
	indirect indirectTypes
	// The literal type names of the key, sorted, such as buddhist, are the names
	// of [keyValueNames] that end at keyValueEnds[first:first+n].
	// A literal type name with more than one subtag joins them by "-".
	first, n uint16
}

// value returns the literal type name i of k.
func (k keyValues) value(i int) string {
	j, start := int(k.first)+i, uint16(0)
	if j > 0 {
		start = keyValueEnds[j-1]
	}
	return keyValueNames[start:keyValueEnds[j]]
}

// find returns the index of v in the literal type names of k,
// and reports whether k has it.
func (k keyValues) find(v string) (int, bool) {
	lo, hi := 0, int(k.n)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if k.value(m) < v {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo, lo < int(k.n) && k.value(lo) == v
}

// valid reports whether value, with its subtags joined by "-",
// is a valid value of k. The empty value stands for true.
func (k keyValues) valid(value string) bool {
	if value == "" {
		return k.has("true")
	}
	switch k.valueType {
	case valueIncremental:
		for i := range len(value) + 1 {
			if (i == len(value) || value[i] == '-') && !k.has(value[:i]) {
				return false
			}
		}
		return true
	case valueMultiple, valueAny:
		var buf [8]string
		seen := buf[:0]
		for v := range strings.SplitSeq(value, "-") {
			if !k.has(v) {
				return false
			}
			// TR35 allows a code point more than once, such as vt-0061-0061.
			if k.valueType == valueAny || k.indirect&codepoints != 0 {
				continue
			}
			// The reorder code zzzz, the script Unknown, is a synonym for others.
			if k.indirect&reorderCode != 0 && v == "zzzz" {
				v = "others"
			}
			if slices.Contains(seen, v) {
				return false
			}
			seen = append(seen, v)
		}
		return true
	}
	return k.has(value)
}

// has reports whether v is a literal type name of k
// or a value that an indirect type name of k stands for.
func (k keyValues) has(v string) bool {
	if _, ok := k.find(v); ok {
		return true
	}
	return k.indirect&codepoints != 0 && isCodePoint(v) ||
		// The value of an extension is well-formed, so it is private use.
		k.indirect&privateUse != 0 ||
		k.indirect&reorderCode != 0 && isReorderCode(v) ||
		k.indirect&rgKeyValue != 0 &&
			(subdivisions.contains(v) || unknownSubdivisions.contains(v)) ||
		k.indirect&scriptCode != 0 && scripts.contains(v) ||
		k.indirect&subdivisionCode != 0 &&
			(subdivisions.contains(v) || otherSubdivisions.contains(v))
}

// isCodePoint reports whether v has 4 to 6 hexadecimal digits up to 10FFFF.
// It avoids strconv.ParseUint, whose errors allocate.
func isCodePoint(v string) bool {
	if len(v) < 4 || len(v) > 6 {
		return false
	}
	n := 0
	for i := range len(v) {
		c := v[i]
		switch {
		case '0' <= c && c <= '9':
			n = n<<4 | int(c-'0')
		case 'a' <= c && c <= 'f':
			n = n<<4 | int(c-'a'+10)
		case 'A' <= c && c <= 'F':
			n = n<<4 | int(c-'A'+10)
		default:
			return false
		}
	}
	return n <= 0x10FFFF
}

// isReorderCode reports whether v is a reorder code of the root collation
// other than those that the key kr lists: others or a script subtag
// other than zyyy and zinh, according to the part Collation of TR35.
// The script subtags include some without characters in the root collation,
// because package locale doesn't embed it.
func isReorderCode(v string) bool {
	return v == "others" || v != "zyyy" && v != "zinh" && scripts.contains(v)
}
