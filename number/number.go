package number

import (
	"math"
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/gennumber

// Format formats numbers in the decimal or percent format of a locale.
// The zero value is the decimal format of [locale.Root].
type Format struct {
	f                *format
	minFrac, maxFrac uint8
}

// format is a decimal or percent format of a locale, compiled from its pattern
// with the symbols and digits of the locale. [formatsByID] maps the locales of CLDR,
// and common tags such as en-US, to the indexes of their formats in [formats].
type format struct {
	posPrefix, posSuffix string // The affixes of positive numbers and 0.
	negPrefix, negSuffix string // The affixes of negative numbers, with the minus sign.
	decimal, group       string // The separators.
	nan, infinity        string
	zero                 rune  // The digit 0, which the digits 1 to 9 follow.
	minInt               uint8 // The least number of integer digits.
	minFrac, maxFrac     uint8 // The least and most fraction digits.
	primary, secondary   uint8 // The sizes of the last group and the others, or 0.
	minGrouping          uint8 // The least number of digits before the first separator.
	scale                uint8 // The power of 10 that multiplies numbers, 2 for percent.
}

// formatIDs are the indexes of the decimal and percent formats of a locale in [formats].
type formatIDs struct{ decimal, percent uint16 }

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

func newFormat(f *format) Format { return Format{f, f.minFrac, f.maxFrac} }

// lookup returns the formats of tag, or of its nearest parent in [formatsByID].
func lookup(tag locale.Tag) formatIDs {
	for {
		// The key stays on the stack unless it outgrows buf,
		// and a map index with string(key) doesn't allocate.
		var buf [64]byte
		key, _ := tag.AppendText(buf[:0])
		// The extensions and private use subtags start with a subtag of one character.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if ids, ok := formatsByID[string(key)]; ok {
			return ids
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
	f.minFrac = uint8(min(max(minDigits, 0), maxFrac))
	f.maxFrac = uint8(min(max(maxDigits, int(f.minFrac)), maxFrac))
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
		return f.f.appendSymbol(dst, false, f.f.nan), plural.Operands{}
	case math.IsInf(x, 0):
		return f.f.appendSymbol(dst, neg, f.f.infinity), plural.Operands{}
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
func (f *format) appendSymbol(dst []byte, neg bool, symbol string) []byte {
	if neg {
		return append(append(append(dst, f.negPrefix...), symbol...), f.negSuffix...)
	}
	return append(append(append(dst, f.posPrefix...), symbol...), f.posSuffix...)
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
	d.round(int(f.maxFrac))
	if neg {
		dst = append(dst, ff.negPrefix...)
	} else {
		dst = append(dst, ff.posPrefix...)
	}

	var o plural.Operands
	ascii := ff.zero == '0'
	intDigits := max(d.point, 0)
	width := max(intDigits, int(ff.minInt))
	// next counts down the digits before the next separator, if any.
	next := -1
	primary, secondary := int(ff.primary), int(ff.secondary)
	if primary > 0 && width >= primary+int(ff.minGrouping) {
		if next = (width - primary) % secondary; next == 0 {
			next = secondary
		}
	}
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
			dst = append(dst, ff.group...)
			// The last group has the primary size.
			if next = secondary; width-1-i == primary {
				next = primary
			}
		}
	}
	if intDigits > 18 {
		o.I += pow18
	}

	frac := max(d.n-d.point, 0)
	if v := max(frac, int(f.minFrac)); v > 0 {
		dst = append(dst, ff.decimal...)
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
		o.V = v
	}

	if neg {
		dst = append(dst, ff.negSuffix...)
	} else {
		dst = append(dst, ff.posSuffix...)
	}
	return dst, o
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
	d.n = len(strconv.AppendUint(d.digits[:0], u, 10))
	d.point = d.n
	d.trim()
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
	limit := float64(1 << 52)
	if bitSize == 32 {
		limit = 1 << 23
	}
	for k, p := range pow10 {
		y := x * p
		if y >= limit {
			break
		}
		// x×10ᵏ can miss n by a rounding error, as 1.1×10 is 11.000000000000002.
		n := uint64(y + 0.5)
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
