package currency

import (
	"slices"

	"github.com/romshark/cldr/locale"
)

// nameText is the name nameTexts[t>>nameTextBits:][:t&(1<<nameTextBits-1)].
type nameText uint32

const nameTextBits = 8

func (t nameText) String() string {
	return nameTexts[t>>nameTextBits : t>>nameTextBits+t&(1<<nameTextBits-1)]
}

// Kinds of names in the keys code*8 + kind of [nameKeys]. Kinds 0 to 5 are
// the plural categories zero to other.
const (
	oneName     = 1
	otherName   = 5
	displayName = 6
)

// Name returns the display name of c in the locale of tag, or else its code:
//
//	currency.USD.Name(locale.MustParse("en")) // US Dollar
//	currency.USD.Name(locale.MustParse("de")) // US-Dollar
//	currency.EUR.Name(locale.MustParse("ja")) // ユーロ
//
// [Code.PluralName] returns names for amounts, such as US dollars.
func (c Code) Name(tag locale.Tag) string {
	l := lookup(tag)
	if s, ok := c.name(l, displayName); ok {
		return s
	}
	// The generator drops display names equal to the name in one.
	return c.pluralName(l, oneName)
}

// PluralName returns the name of c for amounts in the plural category, such as
// one, in the locale of tag. It falls back to the name in other, then to [Code.Name]:
//
//	en := locale.MustParse("en")
//	currency.USD.PluralName(en, plural.One)   // US dollar
//	currency.USD.PluralName(en, plural.Other) // US dollars
//
// [plural.LocaleFuncs] gives the category of an amount.
//
// [plural.LocaleFuncs]: https://pkg.go.dev/github.com/romshark/cldr/plural#LocaleFuncs
func (c Code) PluralName(tag locale.Tag, category string) string {
	kind := otherName
	switch category {
	case "zero":
		kind = 0
	case "one":
		kind = oneName
	case "two":
		kind = 2
	case "few":
		kind = 3
	case "many":
		kind = 4
	}
	return c.pluralName(lookup(tag), kind)
}

// pluralName returns the name of the kind in the locale l, or else that in other,
// or else the code.
func (c Code) pluralName(l uint16, kind int) string {
	if s, ok := c.name(l, kind); ok {
		return s
	}
	if s, ok := c.name(l, otherName); ok {
		return s
	}
	return c.String()
}

// name looks up the name of the kind in the locale l and its parents.
// [nameStarts] puts root after the other locales.
func (c Code) name(l uint16, kind int) (string, bool) {
	key := c.index*8 + uint16(kind)
	for {
		i := int(l)
		if l == root {
			i = len(locales)
		}
		start, end := nameStarts[i], nameStarts[i+1]
		if n, ok := slices.BinarySearch(nameKeys[start:end], key); ok {
			return names[start+uint32(n)].String(), true
		}
		if l == root {
			return "", false
		}
		l = locales[l].parent
	}
}
