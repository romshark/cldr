package unit

import (
	"errors"
	"fmt"
	"math"

	"github.com/romshark/cldr/internal/errs"
)

var (
	errIncompatible = errors.New("incompatible units")
	noConversion    = errs.Text{Msg: "no conversion"}
	// The errors that wrap errNoConversion hold the address of noConversion,
	// as package errs describes.
	errNoConversion error = &noConversion
)

// Convert returns the amount x of unit from in unit to:
//
//	x, _ := unit.Convert(100, unit.Celsius, unit.Fahrenheit) // 212
//	x, _ = unit.Convert(1, unit.Mile, unit.Kilometer)        // 1.609344
//
// Units [convert] through their base unit, such as meter-per-second for
// kilometer-per-hour and knot. Units with reciprocal base units convert too,
// such as liter-per-100-kilometer and mile-per-gallon, with 0 to +Inf.
// As in ICU, an offset, such as that of celsius, applies only between units
// without per, beaufort converts by ICU's table, and generic doesn't convert.
//
// [convert]: https://www.unicode.org/reports/tr35/tr35-info.html#Unit_Conversion
func Convert(x float64, from, to Unit) (float64, error) {
	c, err := newConverter(from, to)
	if err != nil {
		return 0, fmt.Errorf("unit: converting %s to %s: %w", from, to, err)
	}
	return c.convert(x), nil
}

// ConvertibleTo reports whether [Convert] converts amounts of u to v.
func (u Unit) ConvertibleTo(v Unit) bool {
	_, err := newConverter(u, v)
	return err == nil
}

// converter converts amounts from one unit to another as (x*mul + add) / div,
// or, between reciprocal units, as div / (x*mul).
type converter struct {
	mul, add, div float64
	reciprocal    bool
	// fromBeaufort and toBeaufort convert from and to beaufort by its table,
	// as meter-per-second.
	fromBeaufort, toBeaufort bool
}

// baseUnit is how a unit converts to its base unit.
type baseUnit struct {
	num, den float64 // The factor, exact if exact.
	exact    bool
	offset   [2]float64 // As a numerator and a denominator.
	// numDims and denDims hold the powers of the base units in the numerator and
	// in the denominator of the base unit, such as cubic-meter and meter of
	// consumption, which don't cancel, as in ICU.
	numDims, denDims dims
	beaufort         bool
}

func (u Unit) baseUnit() (baseUnit, error) {
	if u.u == 0 {
		return baseUnit{}, errNoConversion
	}
	c := &conversions[u.u-1]
	b := baseUnit{
		num: c.num, den: c.den, exact: true, offset: offsets[c.offset],
		numDims: dimensions[c.base[0]], denDims: dimensions[c.base[1]],
	}
	if u == Beaufort {
		b.num, b.den, b.beaufort = 1, 1, true
		return b, nil
	}
	if c.num == 0 {
		return b, errNoConversion
	}
	if u.per == 0 {
		return b, nil
	}
	p := &conversions[u.per-1]
	if p.num == 0 {
		return b, errNoConversion
	}
	var exact [2]bool
	b.num, exact[0] = product(c.num, p.den)
	b.den, exact[1] = product(c.den, p.num)
	b.exact = exact == [2]bool{true, true}
	b.offset = offsets[0]
	for i, d := range dimensions[p.base[1]] {
		b.numDims[i] += d
	}
	for i, d := range dimensions[p.base[0]] {
		b.denDims[i] += d
	}
	return b, nil
}

// signed returns the powers of the base units of b, negative in the denominator.
func (b *baseUnit) signed() [len(dims{})]int {
	var s [len(dims{})]int
	for i := range s {
		s[i] = int(b.numDims[i]) - int(b.denDims[i])
	}
	return s
}

func newConverter(from, to Unit) (converter, error) {
	f, err := from.baseUnit()
	if err != nil {
		return converter{}, err
	}
	t, err := to.baseUnit()
	if err != nil {
		return converter{}, err
	}
	c := converter{fromBeaufort: f.beaufort, toBeaufort: t.beaufort}
	sf, st := f.signed(), t.signed()
	reciprocal := st
	for i := range reciprocal {
		reciprocal[i] = -reciprocal[i]
	}
	switch {
	case sf == st:
		if from.per != 0 || to.per != 0 {
			f.offset, t.offset = offsets[0], offsets[0]
		}
		c.mul, c.add, c.div = linear(&f, &t)
	case sf == reciprocal && !f.beaufort && !t.beaufort:
		c.reciprocal = true
		var exact [2]bool
		c.mul, exact[0] = product(f.num, t.num)
		c.div, exact[1] = product(f.den, t.den)
		if !f.exact || !t.exact || exact != [2]bool{true, true} {
			c.mul, c.div = f.num/f.den*(t.num/t.den), 1
		}
	default:
		return converter{}, errIncompatible
	}
	return c, nil
}

// linear returns the factors of the converter from f to t, which are exact
// where the factors and offsets of f and t are.
func linear(f, t *baseUnit) (mul, add, div float64) {
	osn, osd, otn, otd := f.offset[0], f.offset[1], t.offset[0], t.offset[1]
	// (x*fn/fd + osn/osd - otn/otd) * td/tn
	var exact [5]bool
	var a, b float64
	mul, exact[0] = product(f.num, t.den, osd, otd)
	a, exact[1] = product(osn, otd)
	b, exact[2] = product(otn, osd)
	add, exact[3] = product(a-b, f.den, t.den)
	div, exact[4] = product(f.den, t.num, osd, otd)
	if f.exact && t.exact && exact == [5]bool{true, true, true, true, true} {
		return mul, add, div
	}
	r := t.den / t.num
	return f.num / f.den * r, (osn/osd - otn/otd) * r, 1
}

// product returns the product of xs, and whether it is exact, as for integers
// whose products stay within 2^53.
func product(xs ...float64) (float64, bool) {
	p, exact := 1.0, true
	for _, x := range xs {
		p *= x
		exact = exact && x == math.Trunc(x) && math.Abs(p) <= 1<<53
	}
	return p, exact
}

func (c *converter) convert(x float64) float64 {
	if c.fromBeaufort {
		x = fromBeaufort(x)
	}
	if c.reciprocal {
		p := x * c.mul
		if p == 0 {
			return math.Inf(1)
		}
		return c.div / p
	}
	y := (x*c.mul + c.add) / c.div
	if c.toBeaufort {
		y = toBeaufort(y)
	}
	return y
}

// inverse converts back, but not beaufort, which mixed units lack.
func (c *converter) inverse(y float64) float64 {
	if c.reciprocal {
		return c.convert(y)
	}
	return (y*c.div - c.add) / c.mul
}

// beaufortSpeeds holds the least speed in meters per second of each force
// of the Beaufort scale, as in ICU, which ends force 17 at 61.4.
var beaufortSpeeds = [...]float64{
	0, 0.3, 1.6, 3.4, 5.5, 8, 10.8, 13.9, 17.2, 20.8, 24.5, 28.5, 32.7, 36.9, 41.4,
	46.1, 51.1, 55.8, 61.4,
}

const maxBeaufort = len(beaufortSpeeds) - 2

// fromBeaufort returns the speed in meters per second of the force x
// of the Beaufort scale, as ICU does, which rounds x to the nearest force
// without sign and takes the middle of its speeds.
func fromBeaufort(x float64) float64 {
	if math.IsNaN(x) {
		return x
	}
	i := int(min(math.Abs(x)+0.5, float64(maxBeaufort)))
	return (beaufortSpeeds[i] + beaufortSpeeds[i+1]) / 2
}

// toBeaufort returns the force of the Beaufort scale of the speed x in meters
// per second, without sign, as ICU searches it.
func toBeaufort(x float64) float64 {
	x = math.Abs(x)
	if math.IsNaN(x) || x >= beaufortSpeeds[maxBeaufort] {
		return min(x, float64(maxBeaufort))
	}
	lo, mid, hi := 0, 0, maxBeaufort+1
	for lo < hi {
		mid = (lo + hi) / 2
		switch {
		case x < beaufortSpeeds[mid]:
			hi = mid
		case x > beaufortSpeeds[mid+1]:
			lo = mid + 1
		default:
			return float64(mid)
		}
	}
	return float64(mid)
}
