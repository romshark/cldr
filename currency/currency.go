package currency

import (
	"errors"
	"fmt"

	"github.com/romshark/cldr/internal/currencyhook"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/gencurrency

// Code is an [ISO 4217] currency code, such as USD.
// The zero value is XXX, which stands for no currency.
//
// [ISO 4217]: https://www.iso.org/iso-4217-currency-codes.html
type Code struct {
	// The code is codes[3*index : 3*index+3].
	index uint16
}

// symbol is the symbol of the currency at index code.
type symbol struct {
	code uint16
	text symbolText
}

// symbolText is the symbol symbolNames[offset : offset+length].
type symbolText struct {
	offset uint16
	length uint8
}

func (t symbolText) String() string {
	return symbolNames[t.offset : int(t.offset)+int(t.length)]
}

// localeSymbols holds the symbols of a locale in [symbols][start:end],
// its narrow symbols in [narrowSymbols][narrowStart:narrowEnd],
// and the index in [locales] of its nearest parent with symbols, or [root].
type localeSymbols struct{ start, end, narrowStart, narrowEnd, parent uint16 }

// altSymbol is a formal or variant symbol of the currency at index code
// in the locale at index locale in [locales], or [root].
type altSymbol struct {
	locale, code uint16
	text         symbolText
}

// cashRounding holds the cash rounding of the currency at index code.
type cashRounding struct {
	code              uint16
	digits, increment uint8
}

// root stands for the root locale in [locales] and [localesByID].
// [rootSymbols] and [rootNarrowSymbols] hold its symbols by code.
const root = 1<<16 - 1

var (
	errSyntax  = errors.New("invalid syntax")
	errUnknown = errors.New("unknown code")
)

// Parse returns the code of s, such as USD or usd. It accepts the codes
// that CLDR knows, including those of currencies no longer in use, such as DEM.
func Parse(s string) (Code, error) {
	c, err := parse(s)
	if err != nil {
		return Code{}, fmt.Errorf("currency: parsing %q: %w", s, err)
	}
	return c, nil
}

func init() {
	currencyhook.Parse = func(s string) (Code, bool) {
		c, err := parse(s)
		return c, err == nil
	}
	currencyhook.KeywordRegion = keywordRegion
}

// parse is [Parse] without s in its errors.
func parse(s string) (Code, error) {
	if len(s) != 3 {
		return Code{}, errSyntax
	}
	var k [3]byte
	for i := range k {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			return Code{}, errSyntax
		}
		k[i] = c
	}
	// XXX comes first, and the other codes in order.
	if string(k[:]) == codes[:3] {
		return Code{}, nil
	}
	lo, hi := 1, len(codes)/3
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		switch c := codes[3*m : 3*m+3]; {
		case c < string(k[:]):
			lo = m + 1
		case c > string(k[:]):
			hi = m
		default:
			return Code{uint16(m)}, nil
		}
	}
	return Code{}, errUnknown
}

// MustParse is like [Parse] but panics if s isn't a code.
func MustParse(s string) Code {
	c, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return c
}

// String returns c, such as USD.
func (c Code) String() string { return codes[3*c.index : 3*c.index+3] }

// AppendText appends [Code.String] to b. It implements [encoding.TextAppender]
// and never fails.
func (c Code) AppendText(b []byte) ([]byte, error) {
	return append(b, c.String()...), nil
}

// Digits returns the number of fraction digits of c,
// such as 2 for USD and 0 for JPY.
func (c Code) Digits() int { return int(digits[c.index] - '0') }

// CashRounding returns how amounts of c in cash round: to digits fraction digits
// and to multiples of increment in units of the last digit, 0 for none.
// For most currencies it returns [Code.Digits] and 0:
//
//	currency.CHF.CashRounding() // 2, 5: to multiples of 0.05
//	currency.SEK.CashRounding() // 0, 0
func (c Code) CashRounding() (digits, increment int) {
	for _, r := range cashRoundings {
		if r.code == c.index {
			return int(r.digits), int(r.increment)
		}
	}
	return c.Digits(), 0
}

// Symbol returns the symbol of c in the locale of tag, or the code if it has none:
//
//	currency.USD.Symbol(locale.MustParse("en"))    // $
//	currency.USD.Symbol(locale.MustParse("en-CA")) // US$
//	currency.CHF.Symbol(locale.MustParse("en"))    // CHF
func (c Code) Symbol(tag locale.Tag) string {
	if s, ok := c.find(tag, false); ok {
		return s
	}
	return c.String()
}

// NarrowSymbol returns the narrow, possibly ambiguous symbol of c in the locale
// of tag, or [Code.Symbol] if it has none:
//
//	currency.CAD.NarrowSymbol(locale.MustParse("en")) // $
//	currency.CHF.NarrowSymbol(locale.MustParse("en")) // Fr.
func (c Code) NarrowSymbol(tag locale.Tag) string {
	if s, ok := c.find(tag, true); ok {
		return s
	}
	return c.Symbol(tag)
}

// FormalSymbol returns the formal symbol of c in the locale of tag,
// or [Code.Symbol] if it has none:
//
//	currency.TWD.Symbol(locale.MustParse("zh-Hant"))       // $
//	currency.TWD.FormalSymbol(locale.MustParse("zh-Hant")) // NT$
func (c Code) FormalSymbol(tag locale.Tag) string {
	return c.findAlt(tag, formalSymbols[:])
}

// VariantSymbol returns the variant symbol of c in the locale of tag,
// or [Code.Symbol] if it has none:
//
//	currency.TRY.VariantSymbol(locale.MustParse("en")) // TL
//	currency.TRY.VariantSymbol(locale.MustParse("fr")) // LT
func (c Code) VariantSymbol(tag locale.Tag) string {
	return c.findAlt(tag, variantSymbols[:])
}

// findAlt returns the symbol of c in list of the locale of tag or its nearest
// parent with one, or [Code.Symbol].
func (c Code) findAlt(tag locale.Tag, list []altSymbol) string {
	for i := lookup(tag); ; i = locales[i].parent {
		for _, s := range list {
			if s.locale == i && s.code == c.index {
				return s.text.String()
			}
		}
		if i == root {
			return c.Symbol(tag)
		}
	}
}

// find returns the symbol or narrow symbol of c in the locale of tag
// or its nearest parent with one, and reports whether one has it.
func (c Code) find(tag locale.Tag, narrow bool) (string, bool) {
	for i := lookup(tag); i != root; i = locales[i].parent {
		l := &locales[i]
		list := symbols[l.start:l.end]
		if narrow {
			list = narrowSymbols[l.narrowStart:l.narrowEnd]
		}
		lo, hi := 0, len(list)
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			if list[m].code < c.index {
				lo = m + 1
			} else {
				hi = m
			}
		}
		if lo < len(list) && list[lo].code == c.index {
			return list[lo].text.String(), true
		}
	}
	t := rootSymbols[c.index]
	if narrow {
		t = rootNarrowSymbols[c.index]
	}
	return t.String(), t.length != 0
}

// lookup returns the index in [locales] of the locale of tag
// or its nearest parent with symbols, or [root].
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
