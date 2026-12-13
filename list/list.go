package list

import (
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/genlist

// Width selects how short the words between items are.
type Width uint8

// The widths, with the English lists of [And] as examples.
const (
	Wide   Width = iota // A, B, and C
	Short               // A, B, & C
	Narrow              // A, B, C
)

// Format joins items into a list in a locale.
// The zero value joins items with commas, as [And] does in [locale.Root].
type Format struct {
	set  uint16 // The index in [sets].
	rule rule
	// parts has the bit 1<<p of each part p whose pattern rule changes.
	parts uint8
}

// The types of lists, the first index in [locales].
const (
	and = iota
	or
	unit
)

// The indexes of the patterns in a set of [sets].
const (
	two = iota
	start
	middle
	end
)

// And returns the format of lists joined by and:
//
//	en := locale.MustParse("en")
//	list.And(en, list.Wide).Format("Anna", "Ben", "Carl") // Anna, Ben, and Carl
//	list.And(en, list.Short).Format("Anna", "Ben")        // Anna & Ben
func And(tag locale.Tag, w Width) Format { return newFormat(tag, and, w) }

// Or returns the format of lists of alternatives:
//
//	de := locale.MustParse("de")
//	list.Or(de, list.Wide).Format("Tee", "Kaffee") // Tee oder Kaffee
func Or(tag locale.Tag, w Width) Format { return newFormat(tag, or, w) }

// Unit returns the format of lists of measurements, such as those
// of package [github.com/romshark/cldr/unit]:
//
//	en := locale.MustParse("en")
//	list.Unit(en, list.Wide).Format("5 hours", "30 minutes") // 5 hours, 30 minutes
//	list.Unit(en, list.Narrow).Format("5h", "30m")           // 5h 30m
func Unit(tag locale.Tag, w Width) Format { return newFormat(tag, unit, w) }

func newFormat(tag locale.Tag, typ int, w Width) Format {
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	// [locale.Tag.Language] would add 33 KB of language codes to binaries.
	var lang uint16
	if len(key) == 2 || len(key) > 2 && key[2] == '-' {
		lang = uint16(key[0])<<8 | uint16(key[1])
	}
	f := Format{set: locales[lookup(tag, key)][typ][w]}
	switch lang {
	case 'e'<<8 | 's':
		if f = f.withRule(spanishE); f.parts == 0 {
			f = f.withRule(spanishU)
		}
	case 'h'<<8 | 'e':
		f = f.withRule(hebrewDash)
	}
	return f
}

// withRule returns f with r, if r changes the pattern two or end.
func (f Format) withRule(r rule) Format {
	for _, p := range [...]int{two, end} {
		if sep, suffix := pattern(sets[f.set][p]); sep == rules[r].from && suffix == "" {
			f.parts |= 1 << p
		}
	}
	if f.parts != 0 {
		f.rule = r
	}
	return f
}

// lookup returns the index in [locales] of tag or its nearest parent there.
// key is the text of tag, and lookup reuses its buffer.
func lookup(tag locale.Tag, key []byte) uint8 {
	for {
		// Drop the extensions and private use, which start with a singleton.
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
		key, _ = tag.AppendText(key[:0])
	}
}

// Format returns items as a list in format f:
//
//	list.And(locale.MustParse("ja"), list.Wide).Format("東京", "大阪", "京都") // 東京、大阪、京都
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format(items ...string) string {
	if len(items) == 1 {
		return items[0]
	}
	n := 0
	for i, item := range items {
		n += len(item)
		if i > 0 {
			sep, suffix := f.part(items, i)
			n += len(sep) + len(suffix)
		}
	}
	if n == 0 {
		return ""
	}
	b := f.Append(make([]byte, 0, n), items...)
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append(dst []byte, items ...string) []byte {
	if len(items) == 0 {
		return dst
	}
	dst = append(dst, items[0]...)
	for i := 1; i < len(items); i++ {
		sep, suffix := f.part(items, i)
		dst = append(dst, sep...)
		dst = append(dst, items[i]...)
		dst = append(dst, suffix...)
	}
	return dst
}

// part returns the separator before items[i] and the suffix after it, for i > 0.
func (f Format) part(items []string, i int) (sep, suffix string) {
	p := middle
	switch {
	case len(items) == 2:
		p = two
	case i == 1:
		p = start
	case i == len(items)-1:
		p = end
	}
	sep, suffix = pattern(sets[f.set][p])
	if f.parts>>p&1 != 0 && f.rule.applies(items[i]) {
		sep = rules[f.rule].to
	}
	return sep, suffix
}

// pattern returns the separator and the suffix of the pattern {0}sep{1}suffix
// at i in [patterns].
func pattern(i uint16) (sep, suffix string) {
	p := patterns[i]
	s, n, m := p>>16, p>>8&0xff, p&0xff
	return patternText[s : s+n], patternText[s+n : s+n+m]
}

// rule changes the separator before the last item by how the item starts,
// as ICU does in es and he.
type rule uint8

// The rules. 0 is none.
const (
	spanishE   rule = iota + 1 // y as e before an /i/ sound, as in Pedro e Inés.
	spanishU                   // o as u before an /o/ sound, as in siete u ocho.
	hebrewDash                 // ו- before items that don't start with a Hebrew letter.
)

// rules holds the separators that each rule replaces, and their replacements.
var rules = [...]struct{ from, to string }{
	spanishE:   {" y ", " e "},
	spanishU:   {" o ", " u "},
	hebrewDash: {" ו", " ו-"},
}

// applies reports whether r changes the separator before item.
// The rules of es look at ASCII letters only, as ICU does.
func (r rule) applies(item string) bool {
	switch r {
	case spanishE:
		// i or hi, but not hia and hie, which sound like ya and ye.
		if len(item) > 1 && lower(item[0]) == 'h' && lower(item[1]) == 'i' {
			return len(item) == 2 || lower(item[2]) != 'a' && lower(item[2]) != 'e'
		}
		return item != "" && lower(item[0]) == 'i'
	case spanishU:
		// o, ho or 8 (ocho), or 11 (once) alone or before a space.
		switch {
		case item == "":
			return false
		case lower(item[0]) == 'o' || item[0] == '8':
			return true
		case len(item) > 1 && lower(item[0]) == 'h' && lower(item[1]) == 'o':
			return true
		}
		return len(item) > 1 && item[:2] == "11" && (len(item) == 2 || item[2] == ' ')
	case hebrewDash:
		c, _ := utf8.DecodeRuneInString(item)
		return item != "" && !unicode.Is(unicode.Hebrew, c)
	}
	return false
}

// lower returns c in lower case if it's an ASCII letter.
func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}
