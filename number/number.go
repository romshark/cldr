package number

import (
	"math"
	"math/bits"
	"strconv"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/gennumber

// Format formats numbers in the decimal, percent or currency format of a locale.
// The zero value is the decimal format of [locale.Root].
type Format struct {
	f      *format
	layout layout // That of f, unless set by WithFractionDigits or WithGrouping.
	symbol string // The currency symbol, which stands for ¤.
}

// layout packs the sizes that [newLayout] takes, a byte each from the lowest.
// As one word, it passes a [Format] in fewer registers.
type layout uint64

func newLayout(minFrac, maxFrac, primary, secondary, minGrouping uint8) layout {
	return layout(minFrac) | layout(maxFrac)<<8 | layout(primary)<<16 |
		layout(secondary)<<24 | layout(minGrouping)<<32
}

func (l layout) minFrac() int     { return int(uint8(l)) }
func (l layout) maxFrac() int     { return int(uint8(l >> 8)) }
func (l layout) primary() int     { return int(uint8(l >> 16)) }
func (l layout) secondary() int   { return int(uint8(l >> 24)) }
func (l layout) minGrouping() int { return int(uint8(l >> 32)) }

const fracBits layout = 0xffff

// format is a decimal, percent or currency format of a locale, compiled from its pattern
// with the symbols and digits of the locale. [localeIDs] holds the locales of CLDR,
// and common tags such as en-US, and [formatsByID] the indexes of their formats
// in [formats].
type format struct {
	posPrefix, posSuffix string // The affixes of positive numbers and 0.
	negPrefix, negSuffix string // The affixes of negative numbers, with the minus sign.
	decimal, group       string // The separators.
	nan, infinity        string
	zero                 rune  // The digit 0, which the digits 1 to 9 follow.
	currency             bool  // Whether the affixes hold ¤ for the currency symbol.
	minInt               uint8 // The least number of integer digits.
	scale                uint8 // The power of 10 that multiplies numbers, 2 for percent.
	layout               layout
}

// formatIDs are the indexes of the formats of a locale in [formats],
// and of the formats of the currencies with their own in [currencyFormats].
type formatIDs struct{ decimal, percent, currency, currencies uint16 }

// currencyFormat is the index of the format of the currency with the code.
type currencyFormat struct {
	code   string
	format uint16
}

// root is the format of the zero [Format].
var root = Decimal(locale.Root)

// Decimal returns the decimal format of the locale that tag identifies:
//
//	s, _ := number.Decimal(locale.MustParse("de")).Format(1234.5678) // 1.234,568
func Decimal(tag locale.Tag) Format { return newFormat(&formats[lookup(tag).decimal]) }

// Percent returns the percent format of the locale that tag identifies,
// which multiplies numbers by 100:
//
//	s, _ := number.Percent(locale.MustParse("tr")).Format(0.25) // %25
func Percent(tag locale.Tag) Format { return newFormat(&formats[lookup(tag).percent]) }

// Currency returns the currency format of the locale that tag identifies
// for amounts of c, with the symbol and the fraction digits of c:
//
//	de := locale.MustParse("de")
//	s, _ := number.Currency(de, currency.EUR).Format(1234.5) // 1.234,50 €
func Currency(tag locale.Tag, c currency.Code) Format {
	ids := lookup(tag)
	i, code := ids.currency, c.String()
	for _, f := range currencyFormats[ids.currencies] {
		if f.code == code {
			i = f.format
			break
		}
	}
	d := uint8(c.Digits())
	f := newFormat(&formats[i])
	f.layout = f.layout&^fracBits | newLayout(d, d, 0, 0, 0)
	return f.WithSymbol(c.Symbol(tag))
}

func newFormat(f *format) Format { return Format{f: f, layout: f.layout} }

// lookup returns the formats of tag, or of its nearest parent in [localeIDs].
func lookup(tag locale.Tag) formatIDs {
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
			return formatsByID[i]
		}
		tag = tag.Parent()
	}
}

// maxFrac is the most fraction digits, so that the operand F fits in a uint64.
const maxFrac = 18

// WithFractionDigits returns f with at least minDigits and at most maxDigits
// fraction digits. It limits both to 0 through 18, and maxDigits to at least minDigits:
//
//	s, _ := number.Decimal(locale.MustParse("en")).
//		WithFractionDigits(2, 2).
//		Format(1.5) // 1.50
func (f Format) WithFractionDigits(minDigits, maxDigits int) Format {
	if f.f == nil {
		f = root
	}
	minF := uint8(min(max(minDigits, 0), maxFrac))
	maxF := uint8(min(max(maxDigits, int(minF)), maxFrac))
	f.layout = f.layout&^fracBits | newLayout(minF, maxF, 0, 0, 0)
	return f
}

// WithGrouping returns f with groups of primary digits before the decimal separator
// and of secondary digits before those, such as 12,34,567 for 3 and 2. A primary
// of 0 turns grouping off, and a secondary of 0 repeats primary. Numbers group only
// with at least minGrouping digits before the first separator, which is 2 in es:
//
//	f := number.Decimal(locale.MustParse("es"))
//	f.Format(1234)                          // 1234
//	f.WithGrouping(3, 0, 1).Format(1234)    // 1.234
//	f.WithGrouping(0, 0, 0).Format(1234567) // 1234567
func (f Format) WithGrouping(primary, secondary, minGrouping int) Format {
	if f.f == nil {
		f = root
	}
	p := uint8(min(max(primary, 0), math.MaxUint8))
	s := uint8(min(max(secondary, 0), math.MaxUint8))
	if s == 0 {
		s = p
	}
	m := uint8(min(max(minGrouping, 1), math.MaxUint8))
	f.layout = f.layout&fracBits | newLayout(0, 0, p, s, m)
	return f
}

// WithSymbol returns f with another currency symbol,
// such as the narrow symbol or the code:
//
//	en := locale.MustParse("en")
//	f := number.Currency(en, currency.CAD)
//	f.Format(5)                                          // CA$5.00
//	f.WithSymbol(currency.CAD.NarrowSymbol(en)).Format(5) // $5.00
//	f.WithSymbol(currency.CAD.String()).Format(5)         // CAD 5.00
//
// A no-break space separates the symbol from a digit as [currency spacing] requires.
// Decimal and percent formats ignore the symbol.
//
// [currency spacing]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Currencies
func (f Format) WithSymbol(symbol string) Format {
	f.symbol = symbol
	return f
}

// Value is a constraint that permits any integer or floating-point type.
type Value interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr |
		~float32 | ~float64
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append[T Value](dst []byte, x T) ([]byte, plural.Operands) {
	// Only floats keep 1/2, and only unsigned integers wrap 0-1 around.
	var zero, one T = 0, 1
	switch {
	case one/2 != 0:
		return f.appendFloat(dst, float64(x), 8*int(unsafe.Sizeof(x)))
	case zero-one < zero:
		return f.AppendInt(dst, int64(x))
	default:
		return f.AppendUint(dst, uint64(x))
	}
}

// AppendFloat is like [Format.FormatFloat],
// but appends to dst and returns the extended buffer.
func (f Format) AppendFloat(dst []byte, x float64) ([]byte, plural.Operands) {
	return f.appendFloat(dst, x, 64)
}

// appendFloat is [Format.AppendFloat] for a float of bitSize bits.
func (f Format) appendFloat(
	dst []byte, x float64, bitSize int,
) ([]byte, plural.Operands) {
	if f.f == nil {
		f = root
	}
	neg := math.Signbit(x)
	switch {
	case math.IsNaN(x):
		return f.appendSymbol(dst, false, f.f.nan), plural.Operands{}
	case math.IsInf(x, 0):
		return f.appendSymbol(dst, neg, f.f.infinity), plural.Operands{}
	}
	var d decimal
	d.setFloat(math.Abs(x), bitSize)
	return f.append(dst, neg, &d)
}

// AppendInt is like [Format.FormatInt],
// but appends to dst and returns the extended buffer.
func (f Format) AppendInt(dst []byte, x int64) ([]byte, plural.Operands) {
	u := uint64(x)
	if x < 0 {
		u = -u
	}
	var d decimal
	d.setUint(u)
	return f.append(dst, x < 0, &d)
}

// AppendUint is like [Format.FormatUint],
// but appends to dst and returns the extended buffer.
func (f Format) AppendUint(dst []byte, x uint64) ([]byte, plural.Operands) {
	var d decimal
	d.setUint(x)
	return f.append(dst, false, &d)
}

// Format returns x in format f and the [plural.Operands] of x as written.
// A float32 rounds from its own shortest decimal, so float32(0.1) is 0.1.
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format[T Value](x T) (string, plural.Operands) {
	var buf [64]byte
	b, o := f.Append(buf[:0], x)
	return string(b), o
}

// FormatFloat returns x in format f and the [plural.Operands] of x as written.
//
// Use [Format.AppendFloat] to append to a buffer instead.
func (f Format) FormatFloat(x float64) (string, plural.Operands) {
	var buf [64]byte
	b, o := f.AppendFloat(buf[:0], x)
	return string(b), o
}

// FormatInt returns x in format f and the [plural.Operands] of x as written.
//
// Use [Format.AppendInt] to append to a buffer instead.
func (f Format) FormatInt(x int64) (string, plural.Operands) {
	var buf [64]byte
	b, o := f.AppendInt(buf[:0], x)
	return string(b), o
}

// FormatUint returns x in format f and the [plural.Operands] of x as written.
//
// Use [Format.AppendUint] to append to a buffer instead.
func (f Format) FormatUint(x uint64) (string, plural.Operands) {
	var buf [64]byte
	b, o := f.AppendUint(buf[:0], x)
	return string(b), o
}

// appendSymbol appends the symbol of NaN or infinity with the affixes of f.
func (f Format) appendSymbol(dst []byte, neg bool, symbol string) []byte {
	prefix, suffix := f.f.posPrefix, f.f.posSuffix
	if neg {
		prefix, suffix = f.f.negPrefix, f.f.negSuffix
	}
	dst = f.appendAffix(dst, prefix, false, false)
	dst = append(dst, symbol...)
	return f.appendAffix(dst, suffix, false, false)
}

// currencySpace separates a currency symbol from a digit, as [Format.WithSymbol] tells.
const currencySpace = "\u00a0"

// spaced reports whether currencySpace separates the currency symbol s
// from a digit before it, or after it if digitAfter.
func spaced(s string, digitAfter bool) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if digitAfter {
		c = s[len(s)-1]
	}
	if c < utf8.RuneSelf {
		return asciiSymbols[c>>6]>>(c&63)&1 == 0
	}
	r, _ := utf8.DecodeRuneInString(s)
	if digitAfter {
		r, _ = utf8.DecodeLastRuneInString(s)
	}
	return !unicode.In(r, unicode.S, unicode.Z)
}

// asciiSymbols has the bit c&63 of word c>>6 for each ASCII character c
// that is a symbol or a separator, as $ or the space, to tell them faster.
var asciiSymbols = [2]uint64{
	1<<' ' | 1<<'$' | 1<<'+' | 1<<'<' | 1<<'=' | 1<<'>',
	1<<('^'-64) | 1<<('`'-64) | 1<<('|'-64) | 1<<('~'-64),
}

// appendAffix appends the prefix, if isPrefix, or suffix a with the currency symbol
// of f for ¤. digit tells whether a digit is next to a.
func (f Format) appendAffix(dst []byte, a string, isPrefix, digit bool) []byte {
	switch {
	case a == "":
		return dst
	case !f.f.currency:
		return appendString(dst, a)
	}
	return f.appendCurrencyAffix(dst, a, isPrefix, digit)
}

// appendCurrencyAffix is [Format.appendAffix] for a currency format.
func (f Format) appendCurrencyAffix(dst []byte, a string, isPrefix, digit bool) []byte {
	// The affixes are too short for strings.Cut to find ¤ faster.
	i := 0
	for i < len(a)-1 && a[i:i+2] != "¤" {
		i++
	}
	if i == len(a)-1 {
		return append(dst, a...)
	}
	if i > 0 {
		dst = appendShort(dst, a[:i])
	} else if digit && !isPrefix && spaced(f.symbol, false) {
		dst = append(dst, currencySpace...)
	}
	dst = appendString(dst, f.symbol)
	if after := a[i+2:]; after != "" {
		return appendShort(dst, after)
	}
	if digit && isPrefix && spaced(f.symbol, true) {
		dst = append(dst, currencySpace...)
	}
	return dst
}

// appendShort is append(dst, s...), faster for the few bytes around ¤ in an affix.
func appendShort(dst []byte, s string) []byte {
	for i := range len(s) {
		dst = append(dst, s[i])
	}
	return dst
}

// appendString is append(dst, s...), faster if s has one byte,
// as most separators do.
func appendString(dst []byte, s string) []byte {
	if len(s) == 1 {
		return append(dst, s[0])
	}
	return append(dst, s...)
}

// pow18 is 10¹⁸. The operand I of an integer of more than 18 digits is its last
// 18 digits plus pow18, which stays above the values that plural rules compare
// with and keeps the remainders by powers of 10.
const pow18 = 1_000_000_000_000_000_000

// append scales and rounds d, appends it in format f to dst, negative if neg,
// and returns the extended buffer and the operands of d as written.
func (f Format) append(dst []byte, neg bool, d *decimal) ([]byte, plural.Operands) {
	if f.f == nil {
		f = root
	}
	ff := f.f
	if d.n > 0 {
		d.point += int(ff.scale)
	}
	if maxF := f.layout.maxFrac(); d.point+maxF < d.n {
		d.round(maxF)
	}
	intDigits := max(d.point, 0)
	width := max(intDigits, int(ff.minInt))
	prefix, suffix := ff.posPrefix, ff.posSuffix
	if neg {
		prefix, suffix = ff.negPrefix, ff.negSuffix
	}
	dst = f.appendAffix(dst, prefix, true, width > 0)

	var o plural.Operands
	ascii := ff.zero == '0'
	// next counts down the digits before the next separator, if any.
	next := -1
	primary, secondary := f.layout.primary(), f.layout.secondary()
	if primary > 0 && width >= primary+f.layout.minGrouping() {
		if next = (width - primary) % secondary; next == 0 {
			next = secondary
		}
	}
	if ascii && width == intDigits && width <= 18 {
		// The common case, faster: the digits of d and then zeros, if any.
		for i := range width {
			c := byte('0')
			if i < d.n {
				c = d.digits[i]
			}
			dst = append(dst, c)
			o.I = o.I*10 + uint64(c-'0')
			if next--; next == 0 && i < width-1 {
				dst = appendString(dst, ff.group)
				// The last group has the primary size.
				if next = secondary; width-1-i == primary {
					next = primary
				}
			}
		}
	} else {
		for i := range width {
			c := byte('0')
			if j := i - (width - intDigits); j >= 0 && j < d.n {
				c = d.digits[j]
			}
			if ascii {
				dst = append(dst, c)
			} else {
				dst = utf8.AppendRune(dst, ff.zero+rune(c-'0'))
			}
			if width-i <= 18 {
				o.I = o.I*10 + uint64(c-'0')
			}
			if next--; next == 0 && i < width-1 {
				dst = appendString(dst, ff.group)
				// The last group has the primary size.
				if next = secondary; width-1-i == primary {
					next = primary
				}
			}
		}
		if intDigits > 18 {
			o.I += pow18
		}
	}

	frac := max(d.n-d.point, 0)
	v := max(frac, f.layout.minFrac())
	if v > 0 {
		dst = appendString(dst, ff.decimal)
		if ascii && d.point >= 0 {
			// The common case, faster: the digits of d and then zeros, if any.
			for _, c := range d.digits[min(d.point, d.n):d.n] {
				dst = append(dst, c)
				o.T = o.T*10 + uint64(c-'0')
			}
			o.F = o.T
			for range v - frac {
				dst = append(dst, '0')
				o.F *= 10
			}
		} else {
			for j := range v {
				c := byte('0')
				if k := d.point + j; k >= 0 && k < d.n {
					c = d.digits[k]
				}
				if ascii {
					dst = append(dst, c)
				} else {
					dst = utf8.AppendRune(dst, ff.zero+rune(c-'0'))
				}
				o.F = o.F*10 + uint64(c-'0')
				if j < frac {
					o.T = o.T*10 + uint64(c-'0')
				}
			}
		}
		o.V = v
	}

	return f.appendAffix(dst, suffix, false, width > 0 || v > 0), o
}

// decimal is the number 0.d₁d₂…dₙ × 10^point, whose digits d are ASCII
// without trailing zeros. The number 0 has no digits and point 0.
type decimal struct {
	// A uint64 has at most 20 digits and a float64 at most 17.
	digits [20]byte
	n      int
	point  int
}

// setUint sets d to u.
func (d *decimal) setUint(u uint64) {
	// The digits of u, which has at least l of them, write from the end, two at a time.
	l := bits.Len64(u) * 1233 >> 12
	if l < len(pow10u) && u >= pow10u[l] {
		l++
	}
	l = max(l, 1)
	i := l
	for u >= 100 {
		q := u / 100
		r := 2 * (u - q*100)
		i -= 2
		d.digits[i], d.digits[i+1] = digitPairs[r], digitPairs[r+1]
		u = q
	}
	if u >= 10 {
		d.digits[0], d.digits[1] = digitPairs[2*u], digitPairs[2*u+1]
	} else {
		d.digits[0] = byte('0' + u)
	}
	d.n, d.point = l, l
	d.trim()
}

// digitPairs holds the 2 digits of each number from 0 to 99.
const digitPairs = "00010203040506070809101112131415161718192021222324" +
	"25262728293031323334353637383940414243444546474849" +
	"50515253545556575859606162636465666768697071727374" +
	"75767778798081828384858687888990919293949596979899"

// pow10u holds the powers of 10 that a uint64 holds.
var pow10u = [...]uint64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15,
	1e16, 1e17, 1e18, 1e19,
}

// pow10 holds powers of 10, which float64 represents exactly.
var pow10 = [...]float64{1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7}

// setFloat sets d to the shortest decimal that parses as x in a float
// of bitSize bits, 32 or 64. x is finite and not negative.
func (d *decimal) setFloat(x float64, bitSize int) {
	// For an integer n below 2⁵² (2²³ for float32), the decimals of k fraction digits
	// are further apart than the floats near n/10ᵏ. So if n/10ᵏ parses as x, no other
	// decimal of at most k fraction digits does, and n/10ᵏ is the shortest.
	// This finds the decimals of at most 7 fraction digits without strconv.
	limit, tolerance := float64(1<<52), 0x1p-50
	if bitSize == 32 {
		limit, tolerance = 1<<23, 0x1p-22
	}
	for k, p := range pow10 {
		y := x * p
		if y >= limit {
			break
		}
		// x×10ᵏ can miss n by a rounding error, as 1.1×10 is 11.000000000000002.
		n := uint64(y + 0.5)
		// If n/10ᵏ parses as x, y is within about y×2⁻⁵² of n (y×2⁻²⁴ for float32),
		// so only then does the division need to tell.
		if math.Abs(y-float64(n)) > y*tolerance {
			continue
		}
		z := float64(n) / p
		if bitSize == 32 {
			// n/10ᵏ is too far from the midpoints of float32 values
			// for rounding it to float64 first to change the result.
			z = float64(float32(z))
		}
		if z == x {
			d.setUint(n)
			if d.n > 0 {
				d.point -= k
			}
			return
		}
	}
	// Such as 1.2345e+03 or 5e-324.
	var buf [32]byte
	b := strconv.AppendFloat(buf[:0], x, 'e', -1, bitSize)
	e := 1
	for b[e] != 'e' {
		e++
	}
	d.digits[0] = b[0]
	d.n = 1
	if e > 1 {
		d.n += copy(d.digits[1:], b[2:e])
	}
	exp := 0
	for _, c := range b[e+2:] {
		exp = exp*10 + int(c-'0')
	}
	if b[e+1] == '-' {
		exp = -exp
	}
	d.point = exp + 1
	d.trim()
}

// trim removes the trailing zeros of d.
func (d *decimal) trim() {
	for d.n > 0 && d.digits[d.n-1] == '0' {
		d.n--
	}
	if d.n == 0 {
		d.point = 0
	}
}

// round rounds d half to even to at most frac fraction digits.
func (d *decimal) round(frac int) {
	keep := d.point + frac
	if keep >= d.n {
		return
	}
	if keep < 0 {
		d.n, d.point = 0, 0
		return
	}
	// Without trailing zeros, any digit after a 5 makes more than half.
	// The odd ASCII digits have the lowest bit set.
	c := d.digits[keep]
	up := c > '5' || c == '5' && (keep+1 < d.n || keep > 0 && d.digits[keep-1]&1 == 1)
	d.n = keep
	if up {
		for d.n > 0 && d.digits[d.n-1] == '9' {
			d.n--
		}
		if d.n == 0 {
			d.digits[0] = '0'
			d.n = 1
			d.point++
		}
		d.digits[d.n-1]++
	}
	d.trim()
}
