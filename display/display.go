package display

import (
	"math/bits"
	"slices"
	"unicode/utf8"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/title"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/gendisplay

// Namer names locales in the language of the locale that [In] selects.
// The zero Namer is that of [locale.Root], which names nothing.
type Namer struct {
	l uint16
	c casing.Context
}

// localeData is a locale in the tables of display_gen.go. It holds only the names
// that differ from its parent's, from index first of [entries], sorted by key.
// An empty name hides the parent's.
//
// A locale lists the keys of its names in [keys], n of them from index keys.
// A dense locale, which has many names, marks them instead in a bitmap
// of [bitmaps] from index keys, with the number of names before each word
// at the same index of [ranks].
type localeData struct {
	first   uint32
	keys    uint32
	n       uint16
	parent  uint16 // Index in [locales]. The root locale is at 0.
	pattern uint8  // Index in [patterns].
	dense   bool
	// casing has two bits for each usage, such as languageUsage: whether
	// the locale capitalizes the names in menus, and on their own.
	casing uint8
	rules  title.Rules // Those of the language of the locale.
}

// The usages of names in the [context transforms] of CLDR, which give
// languageUsage to locale names.
//
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
const (
	languageUsage = iota
	scriptUsage
	regionUsage
)

// An entry holds the offset of a name in [names] and its length,
// as offset<<entryLengthBits | length.
const entryLengthBits = 10

// standAlone follows the code of a script in [codes] for its name on its own,
// such as Hans-stand-alone for Simplified Han.
const standAlone = "-stand-alone"

// pattern is a locale pattern, such as {0} ({1}), and a separator, such as {0}, {1},
// without their placeholders. The language name comes first in both.
type pattern struct {
	open, close, separator string
	fullwidth              bool // Whether the parentheses are fullwidth, as in zh.
}

// In returns the Namer of the locale that tag identifies.
func In(tag locale.Tag) Namer { return Namer{l: lookup(tag)} }

// Self returns the name of the locale that tag identifies in its own language,
// cased for running text:
//
//	display.Self(locale.MustParse("de"))    // Deutsch
//	display.Self(locale.MustParse("de-CH")) // Schweizer Hochdeutsch
//	display.Self(locale.MustParse("fr"))    // français
//
// A language picker lists names cased for a menu, as [Namer.For] does:
//
//	fr := locale.MustParse("fr")
//	display.In(fr).For(casing.Menu).Name(fr) // Français
func Self(tag locale.Tag) string { return In(tag).Name(tag) }

// For returns n with names capitalized for c, the context of a [CLDR context transform].
// A locale capitalizes names in its own way: French capitalizes the names of languages
// in menus, but not of regions, which it writes in capitals, and Polish
// capitalizes none:
//
//	fr := display.In(locale.MustParse("fr")).For(casing.Menu)
//	fr.Name(locale.MustParse("de")) // Allemand
//	pl := display.In(locale.MustParse("pl")).For(casing.Menu)
//	pl.Name(locale.MustParse("de")) // niemiecki
//
// As in ICU, a locale also capitalizes names where its parents do, so pt-PT
// capitalizes languages in menus as pt does, though its own data says not to.
// The zero [casing.Context], [casing.MidSentence], writes names as they are.
//
// [CLDR context transform]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
func (n Namer) For(c casing.Context) Namer {
	n.c = c
	return n
}

// Name returns the name of the locale that tag identifies:
//
//	en := display.In(locale.MustParse("en"))
//	en.Name(locale.MustParse("fr-BE"))      // French (Belgium)
//	en.Name(locale.MustParse("de-CH"))      // Swiss High German
//	en.Name(locale.MustParse("zh-Hant-TW")) // Traditional Chinese (Taiwan)
//
// Browsers write Chinese (Traditional, Taiwan) for zh-Hant-TW, because ICU4C
// ignores names such as Traditional Chinese if a tag has both a script and a region.
//
// Name returns "" if a subtag has no name. It ignores extensions and private use
// subtags, such as -u-co-phonebk.
func (n Namer) Name(tag locale.Tag) string {
	lang, script, region := tag.Language(), tag.Script(), tag.Region()
	// The longest match, in the order of ICU4J. ICU4C misses lang-script and
	// lang-region in tags with both, as it doesn't clear a buffer between lookups.
	name := ""
	if script != "" && region != "" {
		if name = n.name(lang + "-" + script + "-" + region); name != "" {
			script, region = "", ""
		}
	}
	if name == "" && script != "" {
		if name = n.name(lang + "-" + script); name != "" {
			script = ""
		}
	}
	if name == "" && region != "" {
		if name = n.name(lang + "-" + region); name != "" {
			region = ""
		}
	}
	if name == "" {
		if name = n.name(lang); name == "" {
			return ""
		}
	}
	variants := tag.Variants()
	if script == "" && region == "" && len(variants) == 0 {
		return n.cased(name, languageUsage)
	}
	p := &patterns[locales[n.l].pattern]
	var buf [128]byte
	b := append(append(buf[:0], name...), p.open...)
	start, ok := len(b), true
	if script != "" {
		b, ok = n.appendName(b, start, p, script)
	}
	if ok && region != "" {
		b, ok = n.appendName(b, start, p, region)
	}
	for i := 0; ok && i < len(variants); i++ {
		b, ok = n.appendName(b, start, p, variants[i])
	}
	if !ok {
		return ""
	}
	if n.capitalizes(languageUsage) {
		b = title.Bytes(b, 0, locales[n.l].rules)
	}
	return string(append(b, p.close...))
}

// appendName appends the name of code to b, preceded by the separator of p
// unless it is the first after start, and reports whether n has one.
// As in ICU, parentheses like those of p become brackets,
// as in English (Myanmar [Burma]).
func (n Namer) appendName(b []byte, start int, p *pattern, code string) ([]byte, bool) {
	s := n.name(code)
	if s == "" {
		return b, false
	}
	if len(b) > start {
		b = append(b, p.separator...)
	}
	for _, r := range s {
		switch {
		case r == '(' && !p.fullwidth:
			r = '['
		case r == ')' && !p.fullwidth:
			r = ']'
		case r == '\uff08' && p.fullwidth: // '（'
			r = '\uff3b' // '［'
		case r == '\uff09' && p.fullwidth: // '）'
			r = '\uff3d' // '］'
		}
		b = utf8.AppendRune(b, r)
	}
	return b, true
}

// Region returns the name of a region, such as Switzerland for CH in English,
// or "" if it has none:
//
//	en := display.In(locale.MustParse("en"))
//	en.Region("CH")  // Switzerland
//	en.Region("419") // Latin America
//
// Like [locale.Parse], Region ignores case and replaces deprecated codes,
// such as BU with MM.
func (n Namer) Region(code string) string {
	var b [3]byte
	switch {
	case len(code) == 2 && letters(code):
		b[0], b[1] = upper(code[0]), upper(code[1])
	case len(code) == 3 && digits(code):
		copy(b[:], code)
	default:
		return ""
	}
	k, ok := find(b[:len(code)], locale.Tag.Region)
	if !ok {
		return ""
	}
	return n.cased(n.byKey(uint16(k)), regionUsage)
}

// Script returns the name of a script on its own, such as Simplified Han for Hans
// in English, or "" if it has none:
//
//	en := display.In(locale.MustParse("en"))
//	en.Script("Cyrl") // Cyrillic
//	en.Script("Hans") // Simplified Han
//
// Locale names have shorter names of some scripts, as in Cantonese (Simplified)
// for yue-Hans. Browsers write Simplified for Hans too, as ICU4C ignores
// the [stand-alone names] of CLDR.
//
// Like [locale.Parse], Script ignores case and replaces deprecated codes,
// such as Qaai with Zinh.
//
// [stand-alone names]: https://www.unicode.org/reports/tr35/tr35-general.html#locale_display_name_fields
func (n Namer) Script(code string) string {
	if len(code) != 4 || !letters(code) {
		return ""
	}
	var b [4 + len(standAlone)]byte
	b[0] = upper(code[0])
	for i := 1; i < 4; i++ {
		b[i] = lower(code[i])
	}
	k, ok := find(b[:4], locale.Tag.Script)
	if !ok {
		return ""
	}
	// Such as Zinh for Qaai.
	replaced := codes.Key(k)
	alone := append(append(b[:0], replaced...), standAlone...)
	if a, ok := phash.Find(&codes, alone); ok {
		if s := n.byKey(uint16(a)); s != "" {
			return n.cased(s, scriptUsage)
		}
	}
	return n.cased(n.byKey(uint16(k)), scriptUsage)
}

// capitalizes reports whether n capitalizes names of usage u.
func (n Namer) capitalizes(u int) bool {
	switch n.c {
	case casing.SentenceStart:
		return true
	case casing.Menu, casing.StandAlone:
		return locales[n.l].casing>>(2*u+int(n.c-casing.Menu))&1 != 0
	}
	return false
}

// cased returns name, a name of usage u, capitalized as n does.
func (n Namer) cased(name string, u int) string {
	if n.c == casing.MidSentence {
		return name
	}
	return n.capitalize(name, u)
}

// capitalize returns name, a name of usage u, capitalized if n capitalizes it.
func (n Namer) capitalize(name string, u int) string {
	if !n.capitalizes(u) {
		return name
	}
	return title.String(name, locales[n.l].rules)
}

// find returns the index in [codes] of code, a region or script in canonical case
// that get returns from a tag, and reports whether it is there.
func find(code []byte, get func(locale.Tag) string) (int, bool) {
	if k, ok := phash.Find(&codes, code); ok {
		return k, true
	}
	// codes lacks those that locale.Parse replaces, such as BU.
	var buf [8]byte
	t, err := locale.ParseTag(string(append(append(buf[:0], "und-"...), code...)))
	if !err.IsZero() {
		return 0, false
	}
	return phash.Find(&codes, get(t))
}

// letters reports whether s holds only ASCII letters.
func letters(s string) bool {
	for i := range len(s) {
		if c := lower(s[i]); c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

// digits reports whether s holds only ASCII digits.
func digits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// upper and lower change the case of an ASCII letter.
func upper(c byte) byte { return c &^ 0x20 }
func lower(c byte) byte { return c | 0x20 }

// name returns the name of code from the locale of n or its nearest parent
// that has one, or "" if none.
func (n Namer) name(code string) string {
	k, ok := phash.Find(&codes, code)
	if !ok {
		return ""
	}
	return n.byKey(uint16(k))
}

// byKey returns the name of the code with key in [codes] from the locale of n
// or its nearest parent that has one, or "" if none.
func (n Namer) byKey(key uint16) string {
	for i := n.l; ; {
		l := &locales[i]
		if j, ok := l.find(key); ok {
			e := entries[l.first+j]
			offset := e >> entryLengthBits
			return names[offset : offset+e&(1<<entryLengthBits-1)]
		}
		if i == 0 {
			return ""
		}
		i = l.parent
	}
}

// find returns the index of the name of key among those of l,
// and reports whether l has one.
func (l *localeData) find(key uint16) (uint32, bool) {
	if !l.dense {
		j, ok := slices.BinarySearch(keys[l.keys:l.keys+uint32(l.n)], key)
		return uint32(j), ok
	}
	w := l.keys + uint32(key/64)
	word, bit := bitmaps[w], uint64(1)<<(key%64)
	return uint32(ranks[w]) + uint32(bits.OnesCount64(word&(bit-1))), word&bit != 0
}

// lookup returns the index in [locales] of the locale of tag
// or its nearest parent with names.
func lookup(tag locale.Tag) uint16 {
	for {
		// The key stays on the stack unless it outgrows buf.
		var buf [64]byte
		key, _ := tag.AppendText(buf[:0])
		// The extensions and private use subtags start with a subtag of one character.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if i, ok := phash.Find(&localeIDs, key); ok {
			return localesByID[i]
		}
		tag = tag.Parent()
	}
}
