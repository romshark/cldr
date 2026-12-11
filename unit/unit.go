package unit

import (
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/genunit

// Unit is a unit of CLDR, such as [Kilometer], or one unit per another,
// such as gigabyte-per-second. The zero value is no unit.
type Unit struct {
	u, per uint16 // Indexes in [ids] plus 1, so that 0 is none.
}

// The errors that wrap errUnknown hold the address of unknownUnit,
// as package errs describes.
var (
	unknownUnit       = errs.Text{Msg: "unknown unit"}
	errUnknown  error = &unknownUnit
)

// maxIDLen is the length of the longest identifier in [ids],
// milligram-ofglucose-per-deciliter.
const maxIDLen = 33

// Parse returns the unit with the [identifier] s, such as kilometer-per-hour.
// It also accepts one unit per another, such as gigabyte-per-second,
// if neither has -per- itself.
//
// [identifier]: https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Identifiers
func Parse(s string) (Unit, error) {
	if u, ok := parse(s); ok {
		return u, nil
	}
	return Unit{}, fmt.Errorf("unit: parsing %q: %w", s, errUnknown)
}

// parse is [Parse] without its error.
func parse(s string) (Unit, bool) {
	if i, ok := phash.Find(&ids, s); ok {
		return Unit{u: uint16(i + 1)}, true
	}
	num, den, ok := strings.Cut(s, "-per-")
	if ok && !strings.Contains(den, "-per-") {
		n, ok1 := phash.Find(&ids, num)
		d, ok2 := phash.Find(&ids, den)
		if ok1 && ok2 {
			return Unit{u: uint16(n + 1), per: uint16(d + 1)}, true
		}
	}
	return Unit{}, false
}

// MustParse is like [Parse] but panics if s isn't a unit.
func MustParse(s string) Unit {
	u, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// String returns the identifier of u, such as kilometer-per-hour.
func (u Unit) String() string {
	switch {
	case u.u == 0:
		return ""
	case u.per == 0:
		return ids.Key(int(u.u) - 1)
	}
	return ids.Key(int(u.u)-1) + "-per-" + ids.Key(int(u.per)-1)
}

// Format formats amounts of a unit in a locale, such as 5 km/h.
// The zero value formats numbers without a unit in [locale.Root].
type Format struct {
	num      number.Format
	cardinal func(plural.Operands) string
	// selectRange selects the plural category of ranges, as cardinal does of numbers.
	selectRange func(start, end string) string
	patterns    [6]text // By plural category, from zero to other.
	name        text
	// per is the denominator's per unit pattern, such as {0}/s, or else
	// the locale's compound pattern, such as {0}/{1}, with {1} from perName.
	per, perName text
	// unit, width and locale, an index in [locales], locate the texts again
	// for [Format.WithCase] and [Format.Gender].
	unit   Unit
	width  uint8
	locale uint16
	// plain, for a skeleton in compact notation, is its format without it, whose
	// operands select the pattern, as in ICU.
	plain *number.Format
	// currency, for a skeleton with a currency by name, replaces the unit.
	currency *currencyFormat
	// usage, for a skeleton with a usage, replaces the others.
	usage *usageFormat
}

// text is the offset of a string in [texts], with its length
// in the low textLengthBits bits.
type text uint32

const textLengthBits = 10

func (t text) String() string {
	return texts[t>>textLengthBits : t>>textLengthBits+t&(1<<textLengthBits-1)]
}

// The fields of a record, in the order of their bits in its mask.
const (
	nameField = iota
	perField  // In the record of unit 0, the compound pattern.
	zeroField
	oneField
	otherField = zeroField + 5
)

// The widths. The key of a record is width*(ids.Len()+1) + [Unit].u,
// where unit 0 holds the compound pattern.
const (
	long = iota
	short
	narrow
)

// localeData locates the records by which a locale differs from its parent.
// Their indexes in [records] start at entries[first], sorted by key.
// The keys are n entries of [keys] from keys, or, in a dense locale,
// a bitmap in [bitmaps] from keys, with the count of keys before each word in [ranks].
type localeData struct {
	first  uint32
	keys   uint32
	n      uint16
	parent uint16 // Index in [locales]. The root locale is at 0 and has every key.
	dense  bool
	// perCase is the case of the denominator of a unit per another,
	// such as accusative in de.
	perCase Case
}

// Long returns the format of u in the locale of tag with long unit names:
//
//	unit.Long(locale.MustParse("en"), unit.Hour).Format(5) // 5 hours
func Long(tag locale.Tag, u Unit) Format { return newFormat(tag, u, long) }

// Short returns the format of u in the locale of tag with short unit names,
// which ICU uses by default:
//
//	unit.Short(locale.MustParse("en"), unit.KilometerPerHour).Format(5) // 5 km/h
func Short(tag locale.Tag, u Unit) Format { return newFormat(tag, u, short) }

// Narrow returns the format of u in the locale of tag with narrow unit names,
// which need context to be clear:
//
//	unit.Narrow(locale.MustParse("en"), unit.KilometerPerHour).Format(5) // 5km/h
func Narrow(tag locale.Tag, u Unit) Format { return newFormat(tag, u, narrow) }

func newFormat(tag locale.Tag, u Unit, width int) Format {
	f := Format{num: number.Decimal(tag)}
	f.cardinal, _ = plural.LocaleFuncs(tag)
	f.selectRange = plural.LocaleRangeFunc(tag)
	if u.u == 0 {
		return f
	}
	f.unit, f.width, f.locale = u, uint8(width), lookup(tag)
	f.setTexts(Nominative)
	return f
}

// setTexts sets the texts of f.unit, with long names in case c.
func (f *Format) setTexts(c Case) {
	l, u := f.locale, f.unit
	base := int(f.width) * (ids.Len() + 1)
	r := find(l, base+int(u.u))
	f.name = field(r, nameField)
	for i := range f.patterns {
		f.patterns[i] = field(r, zeroField+i)
	}
	if f.width == long {
		if cr := findCase(l, u.u, c); cr != 0 {
			for i := range f.patterns {
				if p := field(cr, zeroField+i); p != 0 {
					f.patterns[i] = p
				}
			}
		}
	}
	f.per, f.perName = 0, 0
	if u.per == 0 {
		return
	}
	d := find(l, base+int(u.per))
	if f.per = field(d, perField); f.per != 0 {
		return
	}
	// As in ICU, the denominator is named by its pattern in one, or else in other,
	// in the locale's perCase.
	var dc uint32
	if f.width == long {
		dc = findCase(l, u.per, locales[l].perCase)
	}
	for _, i := range [...]int{oneField, otherField} {
		if f.perName = field(dc, i); f.perName == 0 {
			f.perName = field(d, i)
		}
		if f.perName != 0 {
			break
		}
	}
	// As in ICU, a denominator without a name drops out.
	if !blank(f.perName.String()) {
		f.per = field(find(l, base), perField)
	}
}

// find returns the record of key in locale l or its nearest parent with one.
func find(l uint16, key int) uint32 {
	for {
		d := &locales[l]
		if j, ok := d.find(uint16(key)); ok {
			return records[entries[d.first+j]]
		}
		l = d.parent
	}
}

// find returns the index in entries of the record of key, relative to l.first,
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

// field returns field i of record r, or 0 if r lacks it. A record holds the index
// of its first field in [fields] << 11 | its [Gender] << 8 | a mask of the fields
// it has.
func field(r uint32, i int) text {
	mask := r & 0xff
	if mask>>i&1 == 0 {
		return 0
	}
	return fields[r>>11+uint32(bits.OnesCount32(mask&(1<<i-1)))]
}

// lookup returns the index in [locales] of tag or its nearest parent there.
func lookup(tag locale.Tag) uint16 {
	for {
		var buf [64]byte
		key, _ := tag.AppendText(buf[:0])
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
	}
}

// WithFractionDigits is like [number.Format.WithFractionDigits].
// The digits can change the plural form:
//
//	unit.Long(locale.MustParse("en"), unit.Day).
//		WithFractionDigits(1, 1).
//		Format(1) // 1.0 days
func (f Format) WithFractionDigits(minDigits, maxDigits int) Format {
	f.num = f.num.WithFractionDigits(minDigits, maxDigits)
	return f
}

// Name returns the name of the unit without a number, such as kilometers or km,
// as in a table heading. For a skeleton with a usage, that is the unit
// it prefers first, such as feet, inches for person-height in en-US.
func (f Format) Name() string {
	switch {
	case f.currency != nil:
		return f.currency.names[otherField-zeroField]
	case f.usage != nil:
		return f.usage.name()
	}
	name := f.name.String()
	if f.per == 0 {
		return name
	}
	b := appendPer(nil, f.per.String(), f.perName.String(), "{0}", []byte(name))
	return string(b)
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append[T number.Value](dst []byte, x T) ([]byte, plural.Operands) {
	if f.usage != nil {
		return f.usage.append(dst, float64(x))
	}
	var buf [64]byte
	num, o := f.num.Append(buf[:0], x)
	po := o
	if f.plain != nil {
		var buf [64]byte
		_, po = f.plain.Append(buf[:0], x)
	}
	return f.append(dst, num, po, special(float64(x))), o
}

// AppendFloat is like [Format.FormatFloat],
// but appends to dst and returns the extended buffer.
func (f Format) AppendFloat(dst []byte, x float64) ([]byte, plural.Operands) {
	if f.usage != nil {
		return f.usage.append(dst, x)
	}
	return f.appendFloat(dst, x)
}

// appendFloat is AppendFloat without a usage, which usageFormat calls,
// so that escape analysis sees no recursion.
func (f Format) appendFloat(dst []byte, x float64) ([]byte, plural.Operands) {
	var buf [64]byte
	num, o := f.num.AppendFloat(buf[:0], x)
	po := o
	if f.plain != nil {
		var buf [64]byte
		_, po = f.plain.AppendFloat(buf[:0], x)
	}
	return f.append(dst, num, po, special(x)), o
}

// AppendInt is like [Format.FormatInt],
// but appends to dst and returns the extended buffer.
func (f Format) AppendInt(dst []byte, x int64) ([]byte, plural.Operands) {
	if f.usage != nil {
		return f.usage.append(dst, float64(x))
	}
	var buf [64]byte
	num, o := f.num.AppendInt(buf[:0], x)
	po := o
	if f.plain != nil {
		var buf [64]byte
		_, po = f.plain.AppendInt(buf[:0], x)
	}
	return f.append(dst, num, po, false), o
}

// AppendUint is like [Format.FormatUint],
// but appends to dst and returns the extended buffer.
func (f Format) AppendUint(dst []byte, x uint64) ([]byte, plural.Operands) {
	if f.usage != nil {
		return f.usage.append(dst, float64(x))
	}
	var buf [64]byte
	num, o := f.num.AppendUint(buf[:0], x)
	po := o
	if f.plain != nil {
		var buf [64]byte
		_, po = f.plain.AppendUint(buf[:0], x)
	}
	return f.append(dst, num, po, false), o
}

// Format returns x in format f and the [plural.Operands] of x as written.
// Their plural category picks the pattern:
//
//	en := locale.MustParse("en")
//	unit.Long(en, unit.Day).Format(1)   // 1 day
//	unit.Long(en, unit.Day).Format(1.5) // 1.5 days
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format[T number.Value](x T) (string, plural.Operands) {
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

func special(x float64) bool { return math.IsNaN(x) || math.IsInf(x, 0) }

// append appends num in the pattern for o, or for NaN and the infinities if special.
func (f Format) append(dst, num []byte, o plural.Operands, special bool) []byte {
	if f.unitless() {
		return f.appendPattern(dst, "{0}", num)
	}
	return f.appendCategory(dst, f.category(o, special), num)
}

// appendCategory appends num in the pattern of the plural category c.
func (f Format) appendCategory(dst []byte, c string, num []byte) []byte {
	if f.currency != nil {
		i := pluralIndex(c)
		return appendCurrency(dst, f.currency.patterns[i], num, f.currency.names[i])
	}
	return f.appendPattern(dst, f.patternOf(c), num)
}

// appendPattern appends num in the pattern p, and in the per unit pattern of f if any.
func (f Format) appendPattern(dst []byte, p string, num []byte) []byte {
	if f.per == 0 {
		return appendArg(dst, p, num)
	}
	return appendPer(dst, f.per.String(), f.perName.String(), p, num)
}

// unitless reports whether f formats numbers without a unit.
func (f Format) unitless() bool {
	return f.currency == nil && f.patterns[otherField-zeroField] == 0
}

// category returns the plural category of o. As in ICU, NaN and the infinities,
// if special, take other.
func (f Format) category(o plural.Operands, special bool) string {
	if f.cardinal == nil || special {
		return plural.Other
	}
	return f.cardinal(o)
}

// patternOf returns the pattern of the plural category c, or else that of other.
// A currency pattern keeps {1} for the name.
func (f Format) patternOf(c string) string {
	i := pluralIndex(c)
	if f.currency != nil {
		return f.currency.patterns[i]
	}
	if p := f.patterns[i]; p != 0 {
		return p.String()
	}
	return f.patterns[otherField-zeroField].String()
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
	return otherField - zeroField
}

// appendPer appends per with p and num in {0}, and the name in perName in {1}.
// Some locales put {1} first, such as ko in {1}당 {0}.
func appendPer(dst []byte, per, perName, p string, num []byte) []byte {
	i0, i1 := strings.Index(per, "{0}"), strings.Index(per, "{1}")
	if i1 < 0 {
		dst = append(dst, per[:i0]...)
		dst = appendArg(dst, p, num)
		return append(dst, per[i0+3:]...)
	}
	if i0 < i1 {
		dst = append(dst, per[:i0]...)
		dst = appendArg(dst, p, num)
		dst = append(dst, per[i0+3:i1]...)
		dst = appendName(dst, perName)
		return append(dst, per[i1+3:]...)
	}
	dst = append(dst, per[:i1]...)
	dst = appendName(dst, perName)
	dst = append(dst, per[i1+3:i0]...)
	dst = appendArg(dst, p, num)
	return append(dst, per[i0+3:]...)
}

// appendArg appends p with arg in {0}. Some patterns lack {0}, such as يوم in ar.
func appendArg(dst []byte, p string, arg []byte) []byte {
	before, after, ok := strings.Cut(p, "{0}")
	dst = append(dst, before...)
	if ok {
		dst = append(dst, arg...)
	}
	return append(dst, after...)
}

// appendName appends p without {0}, trimmed, which is how ICU names a denominator.
func appendName(dst []byte, p string) []byte {
	before, after, _ := strings.Cut(p, "{0}")
	start := len(dst)
	dst = append(append(dst, before...), after...)
	name := trimSpace(dst[start:])
	n := copy(dst[start:], name)
	return dst[:start+n]
}

// blank reports whether appendName appends nothing for p.
func blank(p string) bool {
	before, after, _ := strings.Cut(p, "{0}")
	return len(trimSpace([]byte(before))) == 0 && len(trimSpace([]byte(after))) == 0
}

// trimSpace trims the space separators that ICU's u_isJavaSpaceChar trims,
// which include no-break spaces.
func trimSpace(b []byte) []byte {
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if !unicode.Is(unicode.Z, r) {
			break
		}
		b = b[n:]
	}
	for len(b) > 0 {
		r, n := utf8.DecodeLastRune(b)
		if !unicode.Is(unicode.Z, r) {
			break
		}
		b = b[:len(b)-n]
	}
	return b
}
