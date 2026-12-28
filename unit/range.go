package unit

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/float"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

// AppendRange is like [Format.FormatRange],
// but appends to dst and returns the extended buffer.
func (f Format) AppendRange[T number.Value](
	dst []byte, start, end T,
) ([]byte, plural.Operands, plural.Operands) {
	if f.usage != nil {
		return f.usage.appendRange(dst, float.To64(start), float.To64(end))
	}
	return appendRange(f, dst, start, end)
}

// FormatRange formats the range from start to end, such as 1–3 days, as ICU's
// NumberRangeFormatter does by default, and returns the [plural.Operands] of start
// and end as written. The numbers are written as by [number.Format.FormatRange],
// and the unit once, in the plural category that [plural.LocaleRangeFunc] gives
// the range, or in that of start if the range is approximate:
//
//	en := locale.MustParse("en")
//	unit.Long(en, unit.Day).FormatRange(1, 3)        // 1–3 days
//	unit.Long(en, unit.Day).FormatRange(1, 1)        // ~1 day
//	unit.Short(en, unit.Celsius).FormatRange(-5, -3) // -5 – -3°C
//
// Where CLDR has no plural range for the two categories, as in Breton or for -1 – 1
// in English, the unit takes the category of end; ICU takes other. With a usage,
// if the locale prefers different units for start and end, both amounts are written
// in full, such as 350 ft – 3.1 mi. So are mixed units, such as
// 5 ft, 10 in – 6 ft, 2 in, whose ranges ICU doesn't support.
//
// Use [Format.AppendRange] to append to a buffer instead.
func (f Format) FormatRange[T number.Value](
	start, end T,
) (string, plural.Operands, plural.Operands) {
	var buf [128]byte
	b, o1, o2 := f.AppendRange(buf[:0], start, end)
	return string(b), o1, o2
}

// appendRange is [Format.AppendRange] without a usage. usageFormat calls it
// instead of the method so that escape analysis sees no recursion.
func appendRange[T number.Value](
	f Format, dst []byte, start, end T,
) ([]byte, plural.Operands, plural.Operands) {
	var buf [128]byte
	num, o1, o2 := f.num.AppendRange(buf[:0], start, end)
	if f.unitless() {
		return f.appendPattern(dst, "{0}", num), o1, o2
	}
	p1, p2 := o1, o2
	if f.plain != nil {
		var buf [64]byte
		_, p1 = f.plain.Append(buf[:0], start)
		_, p2 = f.plain.Append(buf[:0], end)
	}
	c := f.category(p1, special(float64(start)))
	if f.selectRange != nil && !approximate(f.num, start, end, o1, o2) {
		c = f.selectRange(c, f.category(p2, special(float64(end))))
		// For pairs without CLDR data, such as one–one, selectRange returns end,
		// whose pattern can lack the number, as one does in ar. ICU takes other.
		if !strings.Contains(f.patternOf(c), "{0}") {
			c = plural.Other
		}
	}
	return f.appendCategory(dst, c, num), o1, o2
}

// approximate reports whether f writes the range from start to end, whose operands
// are o1 and o2, as one number with the approximately sign.
func approximate[T number.Value](
	f number.Format, start, end T, o1, o2 plural.Operands,
) bool {
	if o1 != o2 ||
		start != end && math.Signbit(float64(start)) != math.Signbit(float64(end)) {
		return false
	}
	var buf1, buf2 [64]byte
	a, _ := f.Append(buf1[:0], start)
	b, _ := f.Append(buf2[:0], end)
	return string(a) == string(b)
}

// appendInfix appends the text between the numbers of the range pattern p, with a
// space on each side that lacks white space, as ICU writes it between amounts
// in different units.
func appendInfix(dst []byte, p string) []byte {
	infix := p[len("{0}") : len(p)-len("{1}")]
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
