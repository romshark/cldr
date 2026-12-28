package unit

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

var (
	noQuantity             = errs.Text{Msg: "unit of no quantity"}
	errNoQuantity    error = &noQuantity
	noPreferences          = errs.Text{Msg: "no unit preferences"}
	errNoPreferences error = &noPreferences
)

var (
	errUsage = &errs.Wrap{
		Msg: "unsupported: usage without a unit", Err: &numskel.Unsupported,
	}
	errUsageScale = &errs.Wrap{
		Msg: "unsupported: scale with a usage", Err: &numskel.Unsupported,
	}
	errUsageNoQuantity = &errs.Wraps{
		Msg:  "invalid skeleton: unit of no quantity",
		Errs: []error{&numskel.Syntax, &noQuantity},
	}
	errUsageNoConversion = &errs.Wraps{
		Msg:  "unsupported: no conversion",
		Errs: []error{&numskel.Unsupported, &noConversion},
	}
	errUsageNoPreferences = &errs.Wraps{
		Msg:  "unsupported: no unit preferences",
		Errs: []error{&numskel.Unsupported, &noPreferences},
	}
)

// conversion converts amounts x of a unit to its base unit as
// x*num/den + offsets[offset], or by a table of its own for beaufort, with num 0.
type conversion struct {
	num, den float64
	base     [2]uint8 // The indexes in dimensions of the numerator and denominator.
	offset   uint8
}

// quantity is a quantity of the conversion data, such as length.
type quantity struct {
	name string
	base [2]uint8 // As in conversion.
}

// preference is a unit preference. A mixed unit, such as foot-and-inch,
// has two units, the larger first.
type preference struct {
	units     [2]Unit
	geq       float64 // The least amount of units[0] that prefers it.
	precision uint8   // Index in precisions.
}

// preferenceList locates the preferences of a quantity, usage and region
// in preferences. The lists are sorted by quantity, usage and region.
type preferenceList struct {
	quantity, usage uint8   // Indexes in quantities and usages.
	region          [2]byte // Such as US, or zero for 001.
	first           uint16
	n               uint8
	// systems has the bit 1<<s for each [System] s that every unit
	// of the list belongs to.
	systems uint8
}

// usageFormat formats amounts in the unit that the locale prefers
// for their size and usage.
type usageFormat struct {
	candidates []candidate // By preference.
	list       text        // The list pattern of two units, such as {0}, {1}.
	// ownPrecision tells whether the skeleton sets the precision of all candidates,
	// instead of their preferences.
	ownPrecision bool
	// split is [split], which only usageSkeleton refers to, so that programs
	// without Skeleton don't link the conversions.
	split func(*usageFormat, float64) (*candidate, float64, float64)
}

// candidate formats the amounts of a unit preference.
type candidate struct {
	conv  converter // To the preferred unit, or the first of a mixed unit.
	limit float64
	last  Format // The format of the preferred unit, or the last of a mixed unit.
	// A mixed unit, such as foot-and-inch, converts from its first unit
	// by next and formats its integer amount by first.
	mixed bool
	next  converter
	first Format
}

// checkedUsage is what [checkUsage] finds for a skeleton with a usage.
type checkedUsage struct {
	unit     Unit
	quantity int              // Index in quantities.
	lists    []preferenceList // Those of the usage, for every region.
}

// checkUsage checks sk, which has a usage, as [usageSkeleton] does,
// except for the errors of package number.
func checkUsage(sk *numskel.Skeleton) (checkedUsage, error) {
	var c checkedUsage
	if sk.Unit != numskel.MeasureUnit {
		return c, errUsage
	}
	if sk.Scale != "" {
		return c, errUsageScale
	}
	// ICU ignores per-measure-unit with a usage.
	input := *sk
	input.PerUnit = ""
	var err error
	if c.unit, err = skeletonUnit(&input); err != nil {
		return c, err
	}
	c.quantity, err = quantityOf(c.unit)
	switch {
	case errors.Is(err, errNoQuantity):
		// As in ICU.
		return c, errUsageNoQuantity
	case err != nil: // errNoConversion, the other error of quantityOf.
		return c, errUsageNoConversion
	}
	var ok bool
	if c.lists, ok = usageLists(c.quantity, sk.Usage); !ok {
		return c, errUsageNoPreferences
	}
	return c, nil
}

// usageSkeleton is [Skeleton] for sk, which has a usage.
func usageSkeleton(tag locale.Tag, sk *numskel.Skeleton) (Format, error) {
	c, err := checkUsage(sk)
	if err != nil {
		return Format{}, err
	}
	u, prefs := c.unit, preferencesFor(tag, &c)
	width := skeletonWidth(sk)
	// As in ICU, a preference rounds by its own precision unless sk has one
	// or is in compact notation.
	pref := *sk
	ownPrecision := sk.Precision.Type != numskel.DefaultPrecision ||
		sk.Notation == numskel.CompactShort || sk.Notation == numskel.CompactLong
	uf := &usageFormat{
		candidates:   make([]candidate, len(prefs)),
		list:         listPatterns[listsOf[lookup(tag)]][width],
		ownPrecision: ownPrecision,
		split:        split,
	}
	for i, p := range prefs {
		c := &uf.candidates[i]
		c.limit = p.geq
		last := p.units[0]
		if p.units[1] != (Unit{}) {
			c.mixed, last = true, p.units[1]
			c.next, _ = newConverter(p.units[0], last)
			c.first = newFormat(tag, p.units[0], width)
		}
		if c.conv, err = newConverter(u, p.units[0]); err != nil {
			return Format{}, err
		}
		if !ownPrecision {
			pref.Precision = preferencePrecision(p.precision)
		}
		num, err := newNumber(tag, &pref)
		if err != nil && !errors.Is(err, number.ErrUnit) {
			return Format{}, err
		}
		c.last, err = withNumbers(tag, &pref, newFormat(tag, last, width), num)
		if err != nil {
			return Format{}, err
		}
	}
	return Format{usage: uf}, nil
}

// preferencePrecision returns the precision of precisions[i],
// where "" stands for precision-integer/@@*.
func preferencePrecision(i uint8) numskel.Precision {
	if precisions[i] == "" {
		return numskel.CompactPrecision
	}
	sk, _ := numskel.Parse(precisions[i])
	return sk.Precision
}

// muPreferences holds the units of the keyword mu, which ICU takes for
// temperatures.
var muPreferences = [...]preference{
	{units: [2]Unit{Celsius}, geq: 1},
	{units: [2]Unit{Fahrenheit}, geq: 1},
	{units: [2]Unit{Kelvin}, geq: 1},
}

// preferencesFor returns the unit preferences of the locale of tag for amounts
// of the unit of c, as ICU's UnitPreferences::getPreferencesFor finds them.
func preferencesFor(tag locale.Tag, c *checkedUsage) []preference {
	if quantities[c.quantity].name == "temperature" {
		switch tag.Keyword("mu") {
		case "celsius":
			return muPreferences[0:1]
		case "fahrenhe":
			return muPreferences[1:2]
		case "kelvin":
			return muPreferences[2:3]
		}
	}
	l := regionList(c.lists, regionOf(tag))
	// A measurement system that some unit of the list lacks replaces the region,
	// but not uksystem in ICU, which takes it for imperial.
	if s, ok := keywordSystem(tag); ok && l.systems>>s&1 == 0 {
		l = regionList(c.lists, systemRegions[s])
	}
	return preferences[l.first : int(l.first)+int(l.n)]
}

// usageLists returns the preference lists of quantities[q] for usage,
// for every region, and reports whether there are any.
func usageLists(q int, usage string) ([]preferenceList, bool) {
	lists := preferenceLists[:]
	lists = lists[sort.Search(len(lists), func(i int) bool {
		return int(lists[i].quantity) >= q
	}):]
	lists = lists[:sort.Search(len(lists), func(i int) bool {
		return int(lists[i].quantity) > q
	})]
	if len(lists) == 0 {
		return nil, false
	}
	// As in ICU, a usage falls back to its parent, such as land-agriculture
	// to land, and then to default.
	for {
		if i, ok := slices.BinarySearch(usages[:], usage); ok {
			byUsage := lists[sort.Search(len(lists), func(j int) bool {
				return int(lists[j].usage) >= i
			}):]
			byUsage = byUsage[:sort.Search(len(byUsage), func(j int) bool {
				return int(byUsage[j].usage) > i
			})]
			if len(byUsage) > 0 {
				lists = byUsage
				break
			}
		}
		if i := strings.LastIndexByte(usage, '-'); i > 0 {
			usage = usage[:i]
		} else if usage != "default" {
			usage = "default"
		} else {
			return nil, false
		}
	}
	return lists, true
}

// systemRegions holds the region whose preferences stand for each [System],
// with 001 for metric.
var systemRegions = [...][2]byte{
	MetricSystem: {}, USSystem: {'U', 'S'}, UKSystem: {'G', 'B'},
}

// regionList returns the list of region in lists, or else that of 001,
// which comes first.
func regionList(lists []preferenceList, region [2]byte) *preferenceList {
	for i := range lists {
		if lists[i].region == region {
			return &lists[i]
		}
	}
	return &lists[0]
}

// quantityOf returns the index in quantities of the quantity of u.
// As in ICU, it tries the base unit of u, such as cubic-meter-per-meter for
// liter-per-100-kilometer, its reciprocal, and both simplified, unless a base
// unit cancels out, which ICU keeps with power 0.
func quantityOf(u Unit) (int, error) {
	b, err := u.baseUnit()
	if err != nil {
		return 0, err
	}
	forms := [4][2]dims{{b.numDims, b.denDims}, {b.denDims, b.numDims}}
	n := 4
	for i, d := range b.signed() {
		switch {
		case d > 0:
			forms[2][0][i] = uint8(d)
		case d < 0:
			forms[2][1][i] = uint8(-d)
		case b.numDims[i] != 0:
			n = 2
		}
	}
	forms[3] = [2]dims{forms[2][1], forms[2][0]}
	for _, f := range forms[:n] {
		for i, q := range quantities {
			if dimensions[q.base[0]] == f[0] && dimensions[q.base[1]] == f[1] {
				return i, nil
			}
		}
	}
	return 0, errNoQuantity
}

// regionOf returns the region of the unit preferences of tag, as ICU's
// ulocimp_getRegionForSupplementalData finds it: that of the keyword rg,
// the region of tag, that of the keyword sd, or the likely region of tag.
// It is zero for 001 and other regions of digits, which lack preferences.
func regionOf(tag locale.Tag) [2]byte {
	if r, ok := keywordRegion(tag.Keyword("rg")); ok {
		return r
	}
	r := tag.Region()
	if r == "" {
		if r, ok := keywordRegion(tag.Keyword("sd")); ok {
			return r
		}
		r = tag.Maximize().Region()
	}
	if len(r) != 2 {
		return [2]byte{}
	}
	return [2]byte{r[0], r[1]}
}

// keywordRegion returns the region of the value v of the keyword rg or sd,
// such as US for usca, if it is regular, as ICU checks it.
func keywordRegion(v string) ([2]byte, bool) {
	// Keywords without a value are true. ICU reads them as yes, the region YE.
	if v == "true" ||
		len(v) < 3 || len(v) > 6 || !isLetter(v[0]) || !isLetter(v[1]) {
		return [2]byte{}, false
	}
	r := [2]byte{v[0] &^ 0x20, v[1] &^ 0x20}
	i := int(r[0]-'A')*26 + int(r[1]-'A')
	return r, regularRegions[i/64]>>(i%64)&1 != 0
}

func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

// append appends x in the unit that the locale prefers for its size. A mixed
// unit joins its parts as ICU's MixedUnitLongNameHandler does: the integer amount
// of the first unit in the locale's decimal format, and the rest in the format
// of the last unit.
func (u *usageFormat) append(dst []byte, x float64) ([]byte, plural.Operands) {
	c, first, last := u.split(u, x)
	return u.appendCandidate(dst, c, first, last)
}

// appendCandidate appends an amount in the unit of c, given in its first and last
// units as [split] returns it.
func (u *usageFormat) appendCandidate(
	dst []byte, c *candidate, first, last float64,
) ([]byte, plural.Operands) {
	if !c.mixed {
		return c.last.appendFloat(dst, last)
	}
	var buf, buf2 [64]byte
	a, _ := c.first.appendFloat(buf[:0], first)
	b, o := c.last.appendFloat(buf2[:0], last)
	return appendList(dst, u.list.String(), a, b), o
}

// appendRange appends the range from x1 to x2, with the unit once if the locale
// prefers the same unit for both, and otherwise both amounts in full, as ICU does.
func (u *usageFormat) appendRange(
	dst []byte, x1, x2 float64,
) ([]byte, plural.Operands, plural.Operands) {
	c1, first1, last1 := u.split(u, x1)
	c2, first2, last2 := u.split(u, x2)
	if !c1.mixed && !c2.mixed && c1.last.unit == c2.last.unit {
		if c1 == c2 || u.ownPrecision {
			return appendRange(c1.last, dst, last1, last2)
		}
		// Preferences for one unit can round differently: US roads round to 1 ft
		// below 10 ft and to 10 ft below 100 ft, as in 7–20 ft. Each amount rounds
		// by its own preference. The format for the smaller amounts, whose precision
		// is finer as TestPrecisions checks, then writes both unchanged.
		f := c1.last
		if c2.limit < c1.limit {
			f = c2.last
		}
		return appendRange(f, dst, round(c1.last, last1), round(c2.last, last2))
	}
	var buf1, buf2 [64]byte
	a, o1 := u.appendCandidate(buf1[:0], c1, first1, last1)
	b, o2 := u.appendCandidate(buf2[:0], c2, first2, last2)
	dst = append(dst, a...)
	dst = appendInfix(dst, c1.last.num.RangePattern())
	return append(dst, b...), o1, o2
}

// epsilon is the difference between 1 and the next float64, DBL_EPSILON in C.
const epsilon = 0x1p-52

// split returns the candidate of u for x, as ICU's UnitsRouter picks it, and x
// in its unit. For a mixed unit, it returns x in its first and last units,
// as ICU's ComplexUnitsConverter splits it: the integer amount of the first unit
// with the sign of x, and the rest without sign.
func split(u *usageFormat, x float64) (c *candidate, first, last float64) {
	c = &u.candidates[len(u.candidates)-1]
	abs := math.Abs(x) * (1 + epsilon)
	for i := range u.candidates {
		if u.candidates[i].conv.convert(abs) >= u.candidates[i].limit {
			c = &u.candidates[i]
			break
		}
	}
	if !c.mixed {
		return c, 0, c.conv.convert(x)
	}
	y := c.conv.convert(math.Abs(x))
	n := 0.0 // As in ICU for NaN, and for the infinities too.
	if !math.IsNaN(y) && !math.IsInf(y, 0) {
		n = math.Floor(y * (1 + epsilon))
	}
	rest := c.next.convert(max(y-n, 0))
	// The rest rounds as c.last formats it, which can carry to the first unit,
	// as 11.99 inches to 1 foot.
	if !math.IsNaN(rest) && !math.IsInf(rest, 0) {
		rounded := round(c.last, rest)
		if carry := math.Floor(c.next.inverse(rounded) * (1 + epsilon)); carry > 0 {
			rest = rounded - c.next.convert(carry)
			n += carry
		}
	}
	if x < 0 && n != 0 {
		n = -n
	}
	return c, n, math.Abs(rest)
}

// round returns x as format f rounds it.
func round(f Format, x float64) float64 {
	// From 2⁶⁴, the integer digits overflow the operands.
	if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) >= 1<<64 {
		return x
	}
	var buf [64]byte
	_, o := f.num.AppendFloat(buf[:0], x)
	return math.Copysign(float64(o.I)+float64(o.F)/math.Pow10(o.V), x)
}

// appendList appends the list pattern p of two items with a and b.
func appendList(dst []byte, p string, a, b []byte) []byte {
	i0, i1 := strings.Index(p, "{0}"), strings.Index(p, "{1}")
	if i0 > i1 {
		i0, i1, a, b = i1, i0, b, a
	}
	dst = append(dst, p[:i0]...)
	dst = append(dst, a...)
	dst = append(dst, p[i0+3:i1]...)
	dst = append(dst, b...)
	return append(dst, p[i1+3:]...)
}

// name returns the name of the unit preferred first, such as ft, in.
func (u *usageFormat) name() string {
	c := &u.candidates[0]
	if !c.mixed {
		return c.last.Name()
	}
	b := appendList(nil, u.list.String(), []byte(c.first.Name()), []byte(c.last.Name()))
	return string(b)
}
