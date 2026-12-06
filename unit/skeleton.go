package unit

import (
	"errors"
	"fmt"
	"strings"

	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
)

var errCurrencyNames = errors.New("unsupported: names of currencies")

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
//
// The units of a skeleton are those that [Parse] accepts. As in ICU, a width
// other than short and narrow, such as unit-width-iso-code, takes long names,
// and a type and subtype such as duration-year-person, those of year.
// In compact notation, the number before compaction selects the plural form
// of the unit, so 1234 and 1200 days in ru are 1,2 тыс. дня and 1,2 тыс. дней.
// Skeleton doesn't support currencies with unit-width-full-name.
//
// [number skeleton]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
func Skeleton(tag locale.Tag, s string) (Format, error) {
	num, err := number.Skeleton(tag, s)
	if err == nil {
		return Format{num: num}, nil
	}
	if !errors.Is(err, number.ErrUnit) {
		return Format{}, err
	}
	// number.Skeleton parsed s.
	sk, _ := numskel.Parse(s)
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
	f := newFormat(tag, u, width)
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
	case sk.Unit == numskel.Currency:
		return Unit{}, errCurrencyNames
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
