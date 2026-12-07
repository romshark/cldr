package unit

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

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
// [number skeleton]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
// [unit preferences]: https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Preferences
func Skeleton(tag locale.Tag, s string) (Format, error) {
	if sk, err := numskel.Parse(s); err == nil && sk.Usage != "" {
		return usageSkeleton(tag, s, &sk)
	}
	num, err := number.Skeleton(tag, s)
	if err == nil {
		return Format{num: num}, nil
	}
	if !errors.Is(err, number.ErrUnit) {
		return Format{}, err
	}
	// number.Skeleton parsed s, and its currency, if any.
	sk, _ := numskel.Parse(s)
	var f Format
	if sk.Unit == numskel.Currency {
		f = newCurrencyFormat(tag, strings.ToUpper(sk.Currency))
	} else {
		u, err := skeletonUnit(&sk)
		if err != nil {
			return Format{}, fmt.Errorf("unit: skeleton %q: %w", s, err)
		}
		width := long
		switch sk.UnitWidth {
		case numskel.WidthShort:
			width = short
		case numskel.WidthNarrow:
			width = narrow
		}
		f = newFormat(tag, u, width)
	}
	f.num = num
	if sk.Notation == numskel.CompactShort || sk.Notation == numskel.CompactLong {
		plain, err := number.Skeleton(tag, withoutCompact(s, &sk))
		if err != nil && !errors.Is(err, number.ErrUnit) {
			return Format{}, err
		}
		f.plain = &plain
	}
	return f, nil
}

// withoutCompact returns the skeleton s, parsed as sk, in simple notation, keeping
// the default precision of compact notation.
func withoutCompact(s string, sk *numskel.Skeleton) string {
	fields := numskel.Fields(s)
	for i, t := range fields {
		switch t {
		case "compact-short", "compact-long", "K", "KK":
			fields[i] = "notation-simple"
		}
	}
	if sk.Precision.Type == numskel.DefaultPrecision {
		fields = append(fields, "precision-integer/@@*")
	}
	return strings.Join(fields, " ")
}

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
	if sk.PerUnit != "" {
		id += "-per-" + subtype(sk.PerUnit)
	}
	u, err := Parse(id)
	if err != nil {
		return Unit{}, errUnknown
	}
	return u, nil
}

// subtype returns the unit identifier of the type and subtype t, such as meter
// for length-meter. As in ICU, it drops -person.
func subtype(t string) string {
	_, s, _ := strings.Cut(t, "-")
	return strings.TrimSuffix(s, "-person")
}

// currencyFormat holds the patterns of a currency by plural category, from zero
// to other, with its name in place of {1}, and its name in other.
type currencyFormat struct {
	patterns [otherField - zeroField + 1]string
	name     string
}

// newCurrencyFormat returns the format of amounts of the currency code in the locale
// of tag, with its names, as ICU's LongNameHandler::forCurrencyLongNames makes it.
func newCurrencyFormat(tag locale.Tag, code string) Format {
	c := new(currencyFormat)
	f := Format{currency: c}
	f.cardinal, _ = plural.LocaleFuncs(tag)
	f.selectRange = plural.LocaleRangeFunc(tag)
	l := lookup(tag)
	patterns := &currencyPatterns[currencyPatternsOf[l]]
	for i, p := range patterns {
		c.patterns[i] = strings.Replace(p, "{1}", currencyName(l, code, i), 1)
	}
	c.name = currencyName(l, code, otherField-zeroField)
	return f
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
