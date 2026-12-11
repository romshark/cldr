package unit

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unsafe"

	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/numberhook"
	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

// Skeleton returns the format of the locale that tag identifies by the
// [number skeleton] s, as ICU's NumberFormatter formats it. It formats
// the numbers as [number.Skeleton] does, and their units as [Long], [Short]
// or [Narrow], by the width of the skeleton:
//
//	en := locale.MustParse("en")
//	f, _ := unit.Skeleton(en, "measure-unit/length-meter unit-width-full-name")
//	s, _ := f.Format(5) // 5 meters
//	f, _ = unit.Skeleton(en, "unit/kilometer-per-hour compact-short")
//	s, _ = f.Format(12345) // 12K km/h
//	f, _ = unit.Skeleton(en, "currency/EUR unit-width-full-name")
//	s, _ = f.Format(5) // 5.00 euros
//
// The units of a skeleton are those that [Parse] accepts. As in ICU, a width
// other than short and narrow, such as unit-width-iso-code, takes long names,
// and a type and subtype such as duration-year-person, those of year.
// In compact notation, the number before compaction selects the plural form
// of the unit, so 1234 and 1200 days in ru are 1,2 тыс. дня and 1,2 тыс. дней.
// Currencies with unit-width-full-name take the names of their plural forms,
// or else their codes, as ICU does.
//
// A skeleton with a usage, such as unit/meter usage/road, formats amounts in the
// unit that the locale prefers for their size, by the [unit preferences] of CLDR,
// as ICU picks them:
//
//	us := locale.MustParse("en-US")
//	f, _ = unit.Skeleton(us, "unit/meter usage/road")
//	s, _ = f.Format(100) // 350 ft
//	f, _ = unit.Skeleton(us, "unit/meter usage/person-height")
//	s, _ = f.Format(1.8) // 5 ft, 11 in
//
// The region of the preferences is that of the keyword rg, such as
// en-u-rg-gbzzzz, of the locale, or of the keyword sd, or else the likely region
// of the locale. The keyword ms selects a measurement system, and mu the unit
// of temperatures. ICU ignores ms-uksystem, which takes the preferences of GB
// here. A mixed unit, such as foot-and-inch, writes the integer amount of its
// first unit in the decimal format of the locale. As in ICU, a usage ignores
// per-measure-unit, and fails for units whose base units cancel out, such as
// milligram-ofglucose-per-deciliter. Skeleton doesn't support usage with scale.
//
// Its errors wrap [number.ErrSyntax] or [number.ErrUnsupported], as those of
// number.Skeleton do. Units by identifier that [Parse] doesn't know,
// such as unit/foot-and-inch, are unsupported, since ICU knows more.
//
// [number skeleton]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
// [unit preferences]: https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Preferences
func Skeleton(tag locale.Tag, s string) (Format, error) {
	sk, err := numskel.Parse(s)
	if err != nil {
		return Format{}, SkeletonError{s, err}
	}
	var f Format
	if sk.Usage != "" {
		f, err = usageSkeleton(tag, &sk)
	} else {
		f, err = newSkeleton(tag, &sk)
	}
	if err != nil {
		return Format{}, SkeletonError{s, err}
	}
	return f, nil
}

// newSkeleton is [Skeleton] for sk, which has no usage.
func newSkeleton(tag locale.Tag, sk *numskel.Skeleton) (Format, error) {
	num, err := newNumber(tag, sk)
	switch {
	case err == nil:
		return Format{num: num}, nil
	case !errors.Is(err, number.ErrUnit):
		return Format{}, err
	case sk.Unit == numskel.Currency:
		f := newCurrencyFormat(tag, strings.ToUpper(sk.Currency))
		return withNumbers(tag, sk, f, num)
	}
	u, err := skeletonUnit(sk)
	if err != nil {
		return Format{}, err
	}
	return withNumbers(tag, sk, newFormat(tag, u, skeletonWidth(sk)), num)
}

// newNumber is [number.Skeleton] for sk, with the errors that
// [number.SkeletonError] wraps, such as [number.ErrUnit].
func newNumber(tag locale.Tag, sk *numskel.Skeleton) (number.Format, error) {
	return numberhook.Skeleton.(interface {
		Skeleton(locale.Tag, numskel.Skeleton) (number.Format, error)
	}).Skeleton(tag, *sk)
}

// withNumbers returns f with num, the number format of sk, and in compact notation
// with [Format.plain], which rounds as compact notation does.
func withNumbers(
	tag locale.Tag, sk *numskel.Skeleton, f Format, num number.Format,
) (Format, error) {
	f.num = num
	if sk.Notation == numskel.CompactShort || sk.Notation == numskel.CompactLong {
		simple := *sk
		simple.Notation = numskel.Simple
		if simple.Precision.Type == numskel.DefaultPrecision {
			simple.Precision = numskel.CompactPrecision
		}
		plain, err := newNumber(tag, &simple)
		if err != nil && !errors.Is(err, number.ErrUnit) {
			return Format{}, err
		}
		f.plain = &plain
	}
	return f, nil
}

// skeletonWidth returns the width of unit names for sk.
func skeletonWidth(sk *numskel.Skeleton) int {
	switch sk.UnitWidth {
	case numskel.WidthShort:
		return short
	case numskel.WidthNarrow:
		return narrow
	}
	return long
}

// ValidateSkeleton returns an error if [Skeleton] fails for s, which doesn't
// depend on the locale, without making a format. The error wraps
// [number.ErrSyntax] or [number.ErrUnsupported], as that of Skeleton does.
//
// To avoid allocating the error, use [SkeletonValidityError].
func ValidateSkeleton(s string) error {
	if err := SkeletonValidityError(s); !err.IsZero() {
		return err
	}
	return nil
}

// SkeletonValidityError is like [ValidateSkeleton], but doesn't allocate the error.
// It returns the zero [SkeletonError] if s is valid:
//
//	if err := unit.SkeletonValidityError(s); !err.IsZero() {
//		fmt.Println(err) // unit: skeleton "unit/xyz": unsupported: unknown unit
//	}
//
// Don't return it as an error without checking [SkeletonError.IsZero],
// since its zero value isn't nil:
//
//	func check(s string) error {
//		return unit.SkeletonValidityError(s) // Wrong: never nil, even if s is valid.
//	}
func SkeletonValidityError(s string) SkeletonError {
	sk, err := numskel.Parse(s)
	if err == nil && sk.Usage != "" {
		if _, err := checkUsage(&sk); err != nil {
			return SkeletonError{s, err}
		}
	}
	if err := number.SkeletonValidityError(s); !err.IsZero() {
		return SkeletonError{s, err.Unwrap()}
	}
	// Skeleton looks up the units that number.Skeleton leaves to it,
	// which checkUsage has done for those with a usage.
	if sk.NamesUnit() && sk.Unit != numskel.Currency && sk.Usage == "" {
		if _, err := skeletonUnit(&sk); err != nil {
			return SkeletonError{s, err}
		}
	}
	return SkeletonError{}
}

// SkeletonError is the error of [Skeleton] and [SkeletonValidityError].
// Zero value means that the skeleton is valid.
type SkeletonError struct {
	input string
	err   error
}

// IsZero reports whether e is zero, which means that the skeleton is valid.
func (e SkeletonError) IsZero() bool { return e.err == nil }

// Error constructs and returns the message of e.
func (e SkeletonError) Error() string {
	if e.IsZero() {
		return "unit: valid skeleton"
	}
	return fmt.Sprintf("unit: skeleton %q: %v", e.input, e.err)
}

// Unwrap returns the reason of e, which is or wraps [number.ErrSyntax] or
// [number.ErrUnsupported]. Unlike errors.Is(e, number.ErrUnsupported),
// errors.Is(e.Unwrap(), number.ErrUnsupported) doesn't allocate.
func (e SkeletonError) Unwrap() error { return e.err }

// The errors wrap number.ErrSyntax, number.ErrUnsupported and errUnknown
// as package errs describes.
var (
	// errInvalidUnit is the error of a unit of measure that ICU doesn't know either.
	errInvalidUnit = &errs.Wraps{
		Msg:  "invalid skeleton: unknown unit",
		Errs: []error{&numskel.Syntax, &unknownUnit},
	}
	// errUnsupportedUnit is the error of a unit that ICU may know,
	// such as foot-and-inch.
	errUnsupportedUnit = &errs.Wraps{
		Msg:  "unsupported: unknown unit",
		Errs: []error{&numskel.Unsupported, &unknownUnit},
	}
)

// skeletonUnit returns the unit of sk. Units of measure, and those per them,
// that [Parse] doesn't know are invalid, as in ICU. Other units that it doesn't
// know are unsupported, since ICU knows more.
func skeletonUnit(sk *numskel.Skeleton) (Unit, error) {
	var id string
	switch {
	case sk.Unit == numskel.Percent:
		id = "percent"
	case sk.Unit == numskel.Permille:
		id = "permille"
	case sk.Identifier:
		id = sk.MeasureUnit
	default:
		id = subtype(sk.MeasureUnit)
	}
	u, ok := parse(id)
	switch {
	case !ok && !sk.Identifier:
		return Unit{}, errInvalidUnit
	case sk.PerUnit == "" && ok:
		return u, nil
	case sk.PerUnit == "":
		return Unit{}, errUnsupportedUnit
	}
	per := subtype(sk.PerUnit)
	if _, ok := parse(per); !ok {
		return Unit{}, errInvalidUnit
	}
	// Longer identifiers are unknown.
	var buf [2*maxIDLen + len("-per-")]byte
	if len(id)+len("-per-")+len(per) <= len(buf) {
		b := append(append(append(buf[:0], id...), "-per-"...), per...)
		if u, ok := parse(unsafe.String(unsafe.SliceData(b), len(b))); ok {
			return u, nil
		}
	}
	return Unit{}, errUnsupportedUnit
}

// subtype returns the unit identifier of the type and subtype t, such as meter
// for length-meter. As in ICU, it drops -person.
func subtype(t string) string {
	_, s, _ := strings.Cut(t, "-")
	return strings.TrimSuffix(s, "-person")
}

// currencyFormat holds the patterns and names of a currency by plural category,
// from zero to other. A name replaces {1} in its pattern.
type currencyFormat struct {
	patterns *[otherField - zeroField + 1]string
	names    [otherField - zeroField + 1]string
}

// newCurrencyFormat returns the format of amounts of the currency code in the locale
// of tag, with its names, as ICU's LongNameHandler::forCurrencyLongNames makes it.
func newCurrencyFormat(tag locale.Tag, code string) Format {
	l := lookup(tag)
	c := &currencyFormat{patterns: &currencyPatterns[currencyPatternsOf[l]]}
	for i := range c.names {
		c.names[i] = currencyName(l, code, i)
	}
	f := Format{currency: c}
	f.cardinal, _ = plural.LocaleFuncs(tag)
	f.selectRange = plural.LocaleRangeFunc(tag)
	return f
}

// appendCurrency appends the currency pattern p with num in {0} and name in {1}.
func appendCurrency(dst []byte, p string, num []byte, name string) []byte {
	before, after, ok := strings.Cut(p, "{1}")
	if !ok {
		return appendArg(dst, p, num)
	}
	dst = appendArg(dst, before, num)
	dst = append(dst, name...)
	return appendArg(dst, after, num)
}

// currencyName returns the name of the currency code in locale l in plural
// category i, from zero to other, as ICU's ucurr_getPluralName does: that in i,
// or else in other, each from l or its nearest parent with one, or else the code.
func currencyName(l uint16, code string, i int) string {
	// The codes are sorted, 3 letters each.
	c, ok := sort.Find(len(currencyCodes)/3, func(j int) int {
		return strings.Compare(code, currencyCodes[3*j:3*j+3])
	})
	if !ok {
		return code
	}
	for _, k := range [...]int{i, otherField - zeroField} {
		key := uint16(c*8 + k)
		for j := l; ; j = locales[j].parent {
			start, end := currencyStarts[j], currencyStarts[j+1]
			if n, ok := slices.BinarySearch(currencyKeys[start:end], key); ok {
				return currencyNames[start+uint32(n)].String()
			}
			if j == 0 {
				break
			}
		}
	}
	return code
}

// currencyText is the offset of a name in [currencyTexts],
// with its length in the low textLengthBits bits.
type currencyText uint32

func (t currencyText) String() string {
	return currencyTexts[t>>textLengthBits : t>>textLengthBits+t&(1<<textLengthBits-1)]
}
