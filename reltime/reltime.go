package reltime

import (
	"math"
	"strings"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/title"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/genreltime

// Unit is a unit of relative times.
type Unit uint8

// The units.
const (
	Year Unit = iota
	Quarter
	Month
	Week
	Day
	Hour
	Minute
	Second
)

// The widths, the second index in [locales].
const (
	long = iota
	short
	narrow
)

// The indexes of the texts in a set of [sets]: the phrases of -2 to 2,
// then the patterns of the future and of the past from zero to other.
const (
	phrase0 = 2
	future  = 5
	past    = future + 6
	other   = 5
)

// Format formats relative times in a unit and locale, such as in 3 days.
// The zero value formats years in [locale.Root], as [Long] does.
type Format struct {
	num      number.Format
	cardinal func(plural.Operands) string
	set      uint16 // The index in [sets].
	context  casing.Context
	rules    title.Rules
}

// Long returns the format of relative times in u in the locale of tag
// with long names:
//
//	reltime.Long(locale.MustParse("en"), reltime.Month).Format(3) // in 3 months
func Long(tag locale.Tag, u Unit) Format { return newFormat(tag, u, long) }

// Short returns the format of relative times in u in the locale of tag
// with short names:
//
//	reltime.Short(locale.MustParse("en"), reltime.Month).Format(3) // in 3 mo.
func Short(tag locale.Tag, u Unit) Format { return newFormat(tag, u, short) }

// Narrow returns the format of relative times in u in the locale of tag
// with narrow names, which need context to be clear:
//
//	reltime.Narrow(locale.MustParse("en"), reltime.Month).Format(3) // in 3mo
func Narrow(tag locale.Tag, u Unit) Format { return newFormat(tag, u, narrow) }

func newFormat(tag locale.Tag, u Unit, width int) Format {
	l, rules := lookup(tag)
	f := Format{num: number.Decimal(tag), set: locales[l][u][width], rules: rules}
	f.cardinal, _ = plural.LocaleFuncs(tag)
	return f
}

// For returns f with relative times capitalized for c, the context of
// a [CLDR context transform], as ICU's RelativeDateTimeFormatter does,
// which capitalizes them only at the start of a sentence:
//
//	f := reltime.Long(locale.MustParse("fr"), reltime.Day)
//	f.Format(-1)                           // hier
//	f.For(casing.SentenceStart).Format(-1) // Hier
//
// [CLDR context transform]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
func (f Format) For(c casing.Context) Format {
	f.context = c
	return f
}

// lookup returns the index in [locales] of tag or its nearest parent there,
// and the casing rules of the language of tag, which ICU capitalizes by.
func lookup(tag locale.Tag) (uint16, title.Rules) {
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	rules := title.RulesOf(key)
	for {
		// Drop the extensions and private use, which start with a singleton.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if i, ok := phash.Find(&localeIDs, key); ok {
			return localesByID[i], rules
		}
		tag = tag.Parent()
		key, _ = tag.AppendText(buf[:0])
	}
}

// Format returns the time x units from now in format f, such as 3 days ago for -3.
// As in ICU, for x within 0.005 of an integer from -2 to 2, it writes the phrase
// of the locale instead where it has one, such as yesterday:
//
//	en := locale.MustParse("en")
//	reltime.Long(en, reltime.Day).Format(-1)   // yesterday
//	reltime.Long(en, reltime.Day).Format(3)    // in 3 days
//	reltime.Long(en, reltime.Hour).Format(-1)  // 1 hour ago
//	reltime.Long(en, reltime.Second).Format(0) // now
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format[T number.Value](x T) string {
	var buf [64]byte
	return string(f.Append(buf[:0], x))
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append[T number.Value](dst []byte, x T) []byte {
	if p := f.phrase(float64(x)); p != "" {
		return f.capitalize(append(dst, p...), len(dst))
	}
	return f.AppendNumeric(dst, x)
}

// FormatNumeric is like [Format.Format], but always writes x:
//
//	en := locale.MustParse("en")
//	reltime.Long(en, reltime.Day).FormatNumeric(-1) // 1 day ago
//	reltime.Long(en, reltime.Day).FormatNumeric(0)  // in 0 days
//
// The plural category of x as written picks the pattern. As in ICU, x is
// in the past if its sign is negative, as that of -0.0 is.
//
// Use [Format.AppendNumeric] to append to a buffer instead.
func (f Format) FormatNumeric[T number.Value](x T) string {
	var buf [64]byte
	return string(f.AppendNumeric(buf[:0], x))
}

// AppendNumeric is like [Format.FormatNumeric], but appends to dst
// and returns the extended buffer.
func (f Format) AppendNumeric[T number.Value](dst []byte, x T) []byte {
	// Only floats keep 1/2.
	var zero, one T = 0, 1
	var buf [64]byte
	var num []byte
	var o plural.Operands
	isPast, special := false, false
	switch {
	case one/2 != 0:
		v := float64(x)
		isPast, special = math.Signbit(v), math.IsNaN(v) || math.IsInf(v, 0)
		if isPast {
			x = -x
		}
		num, o = f.num.Append(buf[:0], x)
	case x < zero:
		isPast = true
		// In uint64, the negation of the most negative int is its magnitude.
		num, o = f.num.AppendUint(buf[:0], -uint64(int64(x)))
	default:
		num, o = f.num.Append(buf[:0], x)
	}
	// As in ICU, NaN and the infinities take other.
	c := plural.Other
	if f.cardinal != nil && !special {
		c = f.cardinal(o)
	}
	return f.capitalize(appendArg(dst, f.pattern(isPast, c), num), len(dst))
}

// capitalize capitalizes dst[start:] in the context of f.
func (f *Format) capitalize(dst []byte, start int) []byte {
	if f.context != casing.SentenceStart {
		return dst
	}
	return title.Bytes(dst, start, f.rules)
}

// phrase returns the phrase of f for x, such as yesterday, or "" if none.
func (f Format) phrase(x float64) string {
	if !(-2.1 < x && x < 2.1) {
		return ""
	}
	// As in ICU, which rounds 100x half away from zero.
	x *= 100
	i := int(x + 0.5)
	if x < 0 {
		i = int(x - 0.5)
	}
	if i%100 != 0 {
		return ""
	}
	return text(sets[f.set][phrase0+i/100])
}

// pattern returns the pattern of f for the plural category c in the past
// or the future, or else that of other.
func (f Format) pattern(isPast bool, c string) string {
	start := future
	if isPast {
		start = past
	}
	s := &sets[f.set]
	if i := s[start+pluralIndex(c)]; i != 0 {
		return text(i)
	}
	return text(s[start+other])
}

// pluralIndex returns the index of the plural category c, from zero to other.
func pluralIndex(c string) int {
	switch c {
	case plural.Zero:
		return 0
	case plural.One:
		return 1
	case plural.Two:
		return 2
	case plural.Few:
		return 3
	case plural.Many:
		return 4
	}
	return other
}

// text returns text i of [texts].
func text(i uint16) string {
	t := texts[i]
	return textData[t>>8 : t>>8+t&0xff]
}

// appendArg appends p with arg in {0}. Some patterns lack {0}, such as
// خلال يوم واحد for in 1 day in ar.
func appendArg(dst []byte, p string, arg []byte) []byte {
	before, after, ok := strings.Cut(p, "{0}")
	dst = append(dst, before...)
	if ok {
		dst = append(dst, arg...)
	}
	return append(dst, after...)
}
