package number

import (
	"math"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/romshark/cldr/plural"
)

// ranges is the range data of a locale in a numbering system. The minus sign
// tells [Format.approxAffixes] where the approximately sign goes.
type ranges struct{ pattern, approx, minus string }

// side is one number of a range, written without its affixes so that the range
// can write them once for both. The affixes hold ¤ for the currency symbol.
type side struct {
	prefix, suffix string
	symbol         string // The currency symbol, or the name for ¤¤¤.
	// The affixes with the approximately sign, if hasApprox;
	// otherwise [Format.approxAffixes] derives them.
	approxPrefix, approxSuffix string
	hasApprox                  bool
	neg                        bool // Even if no sign shows.
	// Whether the number starts and ends with a digit, for currency spacing.
	first, last bool
	exponent    bool // As in 5E3.
}

// RangePattern returns the range pattern of the locale of f, such as {0}–{1} in en.
// It starts with {0} and ends with {1}.
func (f Format) RangePattern() string {
	if f.f == nil {
		f = root
	}
	return rangeData[f.layout.ranges()].pattern
}

// AppendRange is like [Format.FormatRange],
// but appends to dst and returns the extended buffer.
func (f Format) AppendRange[T Value](
	dst []byte, start, end T,
) ([]byte, plural.Operands, plural.Operands) {
	if f.f == nil {
		f = root
	}
	var buf1, buf2 [64]byte
	var s1, s2 side
	b1, o1 := appendSide(f, buf1[:0], start, &s1)
	b2, o2 := appendSide(f, buf2[:0], end, &s2)
	return f.appendRange(dst, b1, b2, &s1, &s2, start == end), o1, o2
}

// FormatRange formats the range from start to end, such as 3–5, as ICU's
// NumberRangeFormatter does by default, and returns the [plural.Operands]
// of start and end as written:
//
//	en := locale.MustParse("en")
//	s, _, _ := number.Decimal(en).FormatRange(3, 5)               // 3–5
//	s, _, _ = number.Currency(en, currency.USD).FormatRange(3, 5) // $3.00 – $5.00
//	s, _, _ = number.Currency(en, currency.CHF).FormatRange(3, 5) // CHF 3.00–5.00
//	s, _, _ = number.Decimal(en).FormatRange(5, 5)                // ~5
//
// Affixes that both numbers share are written once if longer than one character,
// such as CHF but not $ or -. If affixes are written twice, or the numbers have
// exponents, spaces surround the text between the numbers. If start and end are
// equal, or have the same sign and are written the same, FormatRange writes start
// once with the approximately sign. [plural.LocaleRangeFunc] gives the plural
// category of the range.
//
// Use [Format.AppendRange] to append to a buffer instead.
func (f Format) FormatRange[T Value](
	start, end T,
) (string, plural.Operands, plural.Operands) {
	var buf [128]byte
	b, o1, o2 := f.AppendRange(buf[:0], start, end)
	return string(b), o1, o2
}

// appendSide appends x in format f to dst as [Format.Append] does,
// but without its affixes, which it sets in s.
func appendSide[T Value](f Format, dst []byte, x T, s *side) ([]byte, plural.Operands) {
	// Only floats keep 1/2.
	var zero, one T = 0, 1
	var d decimal
	neg, special := false, ""
	switch y := float64(x); {
	case one/2 == 0:
		neg = x < zero
		u := uint64(x)
		if neg {
			u = -u
		}
		d.setUint(u)
	case math.IsNaN(y):
		neg, special = math.Signbit(y), f.f.nan
	case math.IsInf(y, 0):
		neg, special = math.Signbit(y), f.f.infinity
	default:
		neg = math.Signbit(y)
		d.setFloat(math.Abs(y), 8*int(unsafe.Sizeof(x)))
	}
	ff := f.f
	if ff.x != nil {
		return appendSkeleton(ff.x, f, dst, neg, d, special, s)
	}
	*s = side{prefix: ff.posPrefix, suffix: ff.posSuffix, symbol: f.symbol, neg: neg}
	if neg {
		s.prefix, s.suffix = ff.negPrefix, ff.negSuffix
	}
	if special != "" {
		return append(dst, special...), plural.Operands{}
	}
	f.layout |= noAffixes
	start := len(dst)
	dst, o := f.append(dst, neg, &d)
	// Plain formats end numbers with a digit, and start them with one unless they
	// lack integer digits, as .5 does.
	n := string(dst[start:])
	s.first = n != "" && !strings.HasPrefix(n, ff.decimal)
	s.last = n != ""
	return dst, o
}

// appendRange appends the range of the numbers b1 and b2, whose affixes are in s1
// and s2, as ICU's NumberRangeFormatterImpl does by default. equal reports whether
// the numbers are equal before rounding, as 0 and -0 are.
func (f Format) appendRange(dst, b1, b2 []byte, s1, s2 *side, equal bool) []byte {
	r := &rangeData[f.layout.ranges()]
	sameAffixes := s1.prefix == s2.prefix && s1.suffix == s2.suffix &&
		s1.symbol == s2.symbol
	f.symbol = s1.symbol
	if sameAffixes && (equal || s1.neg == s2.neg && string(b1) == string(b2)) {
		var buf [64]byte
		prefix, suffix := f.approxAffixes(buf[:0], s1, r)
		dst = f.appendAffix(dst, prefix, true, s1.first)
		dst = append(dst, b1...)
		return f.appendAffix(dst, suffix, false, s1.last)
	}
	n := f.codePoints(s1.prefix) + f.codePoints(s1.suffix)
	once := sameAffixes && n > 1
	infix := r.pattern[len("{0}") : len(r.pattern)-len("{1}")]
	dst = f.appendAffix(dst, s1.prefix, true, s1.first)
	dst = append(dst, b1...)
	if !once {
		dst = f.appendAffix(dst, s1.suffix, false, s1.last)
	}
	dst = appendInfix(dst, infix, s1.exponent || !once && n > 0)
	f.symbol = s2.symbol
	if !once {
		dst = f.appendAffix(dst, s2.prefix, true, s2.first)
	}
	dst = append(dst, b2...)
	return f.appendAffix(dst, s2.suffix, false, s2.last)
}

// approxAffixes returns the affixes of the number of s with the approximately sign
// of r, which it may append to buf.
func (f Format) approxAffixes(buf []byte, s *side, r *ranges) (prefix, suffix string) {
	if s.hasApprox {
		return s.approxPrefix, s.approxSuffix
	}
	// As gennumber checks against ICU, the approximately sign replaces the minus sign
	// of the negative affixes for positive numbers and precedes it for negative ones.
	// Without a minus sign there, as in ($5.00), only positive numbers get it.
	ff := f.f
	affixes := [2]string{ff.negPrefix, ff.negSuffix}
	for i, a := range affixes {
		j := strings.Index(a, r.minus)
		if j < 0 {
			continue
		}
		rest := a[j+len(r.minus):]
		if s.neg {
			rest = a[j:]
		}
		buf = append(append(append(buf, a[:j]...), r.approx...), rest...)
		affixes[i] = unsafe.String(unsafe.SliceData(buf), len(buf))
		return affixes[0], affixes[1]
	}
	if s.neg {
		return ff.negPrefix, ff.negSuffix
	}
	buf = append(append(buf, r.approx...), ff.posPrefix...)
	return unsafe.String(unsafe.SliceData(buf), len(buf)), ff.posSuffix
}

// codePoints returns the length of the affix a in code points,
// with ¤ as long as the currency symbol.
func (f Format) codePoints(a string) int {
	n := utf8.RuneCountInString(a)
	if f.f.currency {
		n += strings.Count(a, "¤") * (utf8.RuneCountInString(f.symbol) - 1)
	}
	return n
}

// appendInfix appends infix, the text between the numbers of a range.
// If spaced, it adds a space to each side that lacks white space.
func appendInfix(dst []byte, infix string, spaced bool) []byte {
	if !spaced {
		return append(dst, infix...)
	}
	if r, _ := utf8.DecodeRuneInString(infix); !patternSpace(r) {
		dst = append(dst, ' ')
	}
	dst = append(dst, infix...)
	if r, _ := utf8.DecodeLastRuneInString(infix); !patternSpace(r) {
		dst = append(dst, ' ')
	}
	return dst
}

// patternSpace reports whether r has the Unicode property Pattern_White_Space.
func patternSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u0085',
		'\u200e', '\u200f', '\u2028', '\u2029':
		return true
	}
	return false
}
