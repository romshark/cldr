package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// ModelSupplemental holds units.xml, from common/supplemental of CLDR.
type ModelSupplemental struct {
	Prefixes    []ModelPrefix      `xml:"unitPrefixes>unitPrefix"`
	Constants   []ModelConstant    `xml:"unitConstants>unitConstant"`
	Quantities  []ModelQuantity    `xml:"unitQuantities>unitQuantity"`
	Conversions []ModelConversion  `xml:"convertUnits>convertUnit"`
	Preferences []ModelPreferences `xml:"unitPreferenceData>unitPreferences"`
}

// ModelPrefix is a prefix, such as kilo, that multiplies by 10^Power10 or 2^Power2.
type ModelPrefix struct {
	Type    string `xml:"type,attr"`
	Power10 string `xml:"power10,attr"`
	Power2  string `xml:"power2,attr"`
}

// ModelConstant is a constant of the factors of conversions, such as ft_to_m.
type ModelConstant struct {
	Name  string `xml:"constant,attr"`
	Value string `xml:"value,attr"`
}

// ModelQuantity names the quantity of a base unit, such as length of meter.
type ModelQuantity struct {
	BaseUnit string `xml:"baseUnit,attr"`
	Quantity string `xml:"quantity,attr"`
}

// ModelConversion converts amounts x of Source to BaseUnit as x*Factor + Offset,
// or by the Special mapping.
type ModelConversion struct {
	Source   string `xml:"source,attr"`
	BaseUnit string `xml:"baseUnit,attr"`
	Factor   string `xml:"factor,attr"`
	Offset   string `xml:"offset,attr"`
	Systems  string `xml:"systems,attr"`
	Special  string `xml:"special,attr"`
}

// ModelPreferences holds the preferences of a category, such as length,
// for a usage, such as road.
type ModelPreferences struct {
	Category    string            `xml:"category,attr"`
	Usage       string            `xml:"usage,attr"`
	Preferences []ModelPreference `xml:"unitPreference"`
}

// ModelPreference is a unit that Regions prefer for amounts of at least Geq,
// or 1 if empty, rounded by the precision stem Skeleton.
type ModelPreference struct {
	Regions  string `xml:"regions,attr"`
	Geq      string `xml:"geq,attr"`
	Skeleton string `xml:"skeleton,attr"`
	Unit     string `xml:",chardata"`
}

// powers holds the power prefixes of unit identifiers, such as square-meter.
var powers = map[string]int{"square": 2, "cubic": 3}

func init() {
	for i := 2; i <= 15; i++ {
		powers["pow"+strconv.Itoa(i)] = i
	}
}

// noConversion holds the units of package unit that CLDR doesn't convert.
var noConversion = map[string]bool{"generic": true}

// simpleUnit is a unit of the conversion data, such as foot, that converts
// amounts x to its base unit as x*factor + offset.
type simpleUnit struct {
	factor, offset *big.Rat
	base           baseForm
	systems        string // Such as si metric prefixable.
	special        string
}

// baseForm holds the powers of the base units in the numerator and in the
// denominator of a base unit. As in ICU, they don't cancel, so that the
// quantity of cubic-meter-per-meter is consumption, but that of square-meter
// is area.
type baseForm [2][]int

// add adds to f the power of g.
func (f baseForm) add(g baseForm, power int) {
	if power < 0 {
		g, power = g.reciprocal(), -power
	}
	for i := range f {
		for j, p := range g[i] {
			f[i][j] += power * p
		}
	}
}

func (f baseForm) reciprocal() baseForm { return baseForm{f[1], f[0]} }

// simplified returns f with the powers in both parts cancelled, and reports
// whether a base unit cancels out, which ICU keeps with power 0.
func (f baseForm) simplified() (baseForm, bool) {
	s := baseForm{make([]int, len(f[0])), make([]int, len(f[0]))}
	out := false
	for i := range f[0] {
		switch d := f[0][i] - f[1][i]; {
		case d > 0:
			s[0][i] = d
		case d < 0:
			s[1][i] = -d
		default:
			out = out || f[0][i] != 0
		}
	}
	return s, out
}

// signed returns the powers of the base units of f, negative in the denominator.
func (f baseForm) signed() []int {
	s := make([]int, len(f[0]))
	for i := range s {
		s[i] = f[0][i] - f[1][i]
	}
	return s
}

func (f baseForm) equal(g baseForm) bool {
	return slices.Equal(f[0], g[0]) && slices.Equal(f[1], g[1])
}

// conversionData holds what package unit needs of the conversion data.
type conversionData struct {
	// bases holds the base units that the others combine, such as meter.
	bases    []string
	prefixes map[string]*big.Rat
	simple   map[string]*simpleUnit
	names    []string // The names of the simple units, sorted.
}

// compoundUnit is a unit identifier, such as kilometer-per-hour,
// converted to its base unit.
type compoundUnit struct {
	factor *big.Rat
	// offset and special are those of a simple unit without prefix and power.
	offset  *big.Rat
	special string
	base    baseForm
	// simples holds the simple units, such as meter and hour.
	simples []string
}

// newConversionData returns the conversion data of m.
func newConversionData(m *ModelSupplemental) (*conversionData, error) {
	c := &conversionData{
		prefixes: make(map[string]*big.Rat),
		simple:   make(map[string]*simpleUnit),
	}
	for _, p := range m.Prefixes {
		base, power := int64(10), p.Power10
		if p.Power2 != "" {
			base, power = 2, p.Power2
		}
		n, err := strconv.Atoi(power)
		if err != nil || p.Type == "" {
			return nil, fmt.Errorf("invalid prefix %q", p.Type)
		}
		c.prefixes[p.Type] = ratPow(new(big.Rat).SetInt64(base), n)
	}

	constants := make(map[string]*big.Rat)
	for _, k := range m.Constants {
		v, err := parseFactor(k.Value, constants)
		if err != nil {
			return nil, fmt.Errorf("constant %s: %w", k.Name, err)
		}
		constants[k.Name] = v
	}

	// The base units, in the order of the data, are the words of the identifiers
	// of base units other than per and powers.
	var bases []string
	for _, q := range m.Quantities {
		bases = append(bases, q.BaseUnit)
	}
	for _, v := range m.Conversions {
		bases = append(bases, v.BaseUnit)
	}
	for _, b := range bases {
		for w := range strings.SplitSeq(b, "-") {
			if _, ok := powers[w]; !ok && w != "per" && !slices.Contains(c.bases, w) {
				c.bases = append(c.bases, w)
			}
		}
	}

	for _, v := range m.Conversions {
		if _, ok := c.simple[v.Source]; ok || !isID(v.Source) {
			return nil, fmt.Errorf("invalid or repeated conversion of %q", v.Source)
		}
		u := &simpleUnit{
			factor:  big.NewRat(1, 1),
			offset:  new(big.Rat),
			systems: v.Systems,
			special: v.Special,
		}
		var err error
		if v.Factor != "" {
			if u.factor, err = parseFactor(v.Factor, constants); err != nil {
				return nil, fmt.Errorf("%s: %w", v.Source, err)
			}
		}
		if v.Offset != "" {
			if u.offset, err = parseFactor(v.Offset, constants); err != nil {
				return nil, fmt.Errorf("%s: %w", v.Source, err)
			}
		}
		if u.base, err = c.parseBase(v.BaseUnit); err != nil {
			return nil, fmt.Errorf("%s: %w", v.Source, err)
		}
		c.simple[v.Source] = u
	}
	c.names = slices.Sorted(maps.Keys(c.simple))
	// Each base unit converts to itself.
	for i, b := range c.bases {
		want := c.newBaseForm()
		want[0][i] = 1
		u, ok := c.simple[b]
		if !ok || u.factor.Cmp(big.NewRat(1, 1)) != 0 || u.offset.Sign() != 0 ||
			!u.base.equal(want) {
			return nil, fmt.Errorf("base unit %q isn't a unit of its own", b)
		}
	}
	return c, nil
}

func (c *conversionData) newBaseForm() baseForm {
	return baseForm{make([]int, len(c.bases)), make([]int, len(c.bases))}
}

// parseBase returns the base form of the base unit identifier s,
// such as kilogram-per-meter-square-second.
func (c *conversionData) parseBase(s string) (baseForm, error) {
	f := c.newBaseForm()
	part, power := 0, 0
	for w := range strings.SplitSeq(s, "-") {
		if p, ok := powers[w]; ok && power == 0 {
			power = p
			continue
		}
		switch i := slices.Index(c.bases, w); {
		case w == "per" && part == 0 && power == 0:
			part = 1
		case i >= 0:
			f[part][i] += max(power, 1)
			power = 0
		default:
			return f, fmt.Errorf("invalid base unit %q", s)
		}
	}
	if power != 0 {
		return f, fmt.Errorf("invalid base unit %q", s)
	}
	return f, nil
}

// parse returns the unit of the identifier id, such as kilometer-per-hour,
// liter-per-100-kilometer or square-foot, but not a mixed unit.
func (c *conversionData) parse(id string) (*compoundUnit, error) {
	u := &compoundUnit{
		factor: big.NewRat(1, 1),
		offset: new(big.Rat),
		base:   c.newBaseForm(),
	}
	sign := 1
	plain := true // Whether id is a simple unit without prefix and power.
	for rest := id; rest != ""; {
		w, after, _ := strings.Cut(rest, "-")
		if w == "per" {
			if sign < 0 {
				return nil, fmt.Errorf("invalid unit %q", id)
			}
			sign, rest, plain = -1, after, false
			continue
		}
		power := 1
		if p, ok := powers[w]; ok {
			power, rest, plain = p, after, false
			w, after, _ = strings.Cut(rest, "-")
		}
		if w != "" && '0' <= w[0] && w[0] <= '9' {
			// A constant, such as 100 in liter-per-100-kilometer.
			k, ok := new(big.Rat).SetString(w)
			if !ok || power != 1 || k.Sign() == 0 {
				return nil, fmt.Errorf("invalid constant in unit %q", id)
			}
			u.factor.Mul(u.factor, ratPow(k, sign))
			rest, plain = after, false
			continue
		}
		name, prefix, n := c.match(rest)
		if n == 0 {
			return nil, fmt.Errorf("unknown unit %q in %q", rest, id)
		}
		s := c.simple[name]
		u.factor.Mul(u.factor, ratPow(new(big.Rat).Mul(prefix, s.factor), sign*power))
		u.base.add(s.base, sign*power)
		plain = plain && prefix.Cmp(big.NewRat(1, 1)) == 0
		u.simples = append(u.simples, name)
		rest = strings.TrimPrefix(rest[n:], "-")
	}
	if len(u.simples) == 0 {
		return nil, fmt.Errorf("invalid unit %q", id)
	}
	if plain && len(u.simples) == 1 {
		// As in ICU, only a simple unit takes an offset.
		s := c.simple[u.simples[0]]
		u.offset, u.special = s.offset, s.special
		return u, nil
	}
	for _, s := range u.simples {
		if c.simple[s].special != "" {
			return nil, fmt.Errorf("%w: %s in unit %q", errUnsupported, s, id)
		}
	}
	return u, nil
}

// match returns the longest simple unit at the start of s with the factor of its
// prefix, such as meter and 1000 for kilometer-per-hour, and their length.
// A simple unit without prefix wins a tie, such as kilogram over kilo and gram.
func (c *conversionData) match(s string) (string, *big.Rat, int) {
	name, prefix, n := "", big.NewRat(1, 1), 0
	for _, p := range slices.Concat([]string{""}, slices.Sorted(maps.Keys(c.prefixes))) {
		rest, ok := strings.CutPrefix(s, p)
		if !ok {
			continue
		}
		for _, u := range c.names {
			if m := len(p) + len(u); m > n && strings.HasPrefix(rest, u) &&
				(len(rest) == len(u) || rest[len(u)] == '-') {
				name, n = u, m
				if p != "" {
					prefix = c.prefixes[p]
				}
			}
		}
	}
	return name, prefix, n
}

// parseFactor returns the factor s, such as ft_to_m*5280 or 1/360*60, where every
// factor after / divides, and a factor is a number or one of constants.
func parseFactor(s string, constants map[string]*big.Rat) (*big.Rat, error) {
	r := big.NewRat(1, 1)
	divide := false
	for {
		f, rest, op := s, "", byte(0)
		if i := strings.IndexAny(s, "*/"); i >= 0 {
			f, rest, op = s[:i], s[i+1:], s[i]
		}
		f = strings.TrimSpace(f)
		v, ok := constants[f]
		if !ok {
			if v, ok = new(big.Rat).SetString(f); !ok || f == "" {
				return nil, fmt.Errorf("invalid factor %q", f)
			}
		}
		if !divide {
			r.Mul(r, v)
		} else if v.Sign() != 0 {
			r.Quo(r, v)
		} else {
			return nil, fmt.Errorf("division by %q", f)
		}
		if op == 0 {
			return r, nil
		}
		divide = divide || op == '/'
		s = rest
	}
}

// ratPow returns x^n.
func ratPow(x *big.Rat, n int) *big.Rat {
	r := big.NewRat(1, 1)
	for range n {
		r.Mul(r, x)
	}
	for range -n {
		r.Quo(r, x)
	}
	return r
}

// floats returns x as a numerator and a denominator, which are exact if they fit
// in a float64. Otherwise they are x, rounded, and 1.
func floats(x *big.Rat) (num, den float64) {
	n, accN := new(big.Float).SetInt(x.Num()).Float64()
	d, accD := new(big.Float).SetInt(x.Denom()).Float64()
	if accN == big.Exact && accD == big.Exact {
		return n, d
	}
	f, _ := x.Float64()
	return f, 1
}

// conversion converts amounts x of a unit of package unit to its base unit as
// x*num/den + offsets[offset], or by a table of its own for beaufort, with num 0.
type conversion struct {
	num, den float64
	base     [2]int // The indexes in dimensions of its base form.
	offset   int    // Index in offsets.
}

// quantity is a quantity, such as length.
type quantity struct {
	name string
	base [2]int // The indexes in dimensions of its base form.
}

// preference is a unit preference. A mixed unit has two units, such as foot
// and inch, the larger first.
type preference struct {
	units     [2][2]int // The unit and denominator of each unit, as in [Unit].
	ids       [2]string
	geq       float64
	precision string
}

// preferenceList locates the preferences of a quantity, usage and region.
type preferenceList struct {
	quantity      int
	usage, region string
	first, n      int
	// systems holds the bits of the measurement systems of all of its units,
	// in the order of measurementSystems.
	systems int
}

// measurementSystems holds the values of the keyword ms in the order of the bits
// of preferenceList.systems.
var measurementSystems = [...]string{"metric", "ussystem", "uksystem"}

// buildConversions adds to t the conversions of its units, and the unit
// preferences of m.
func buildConversions(t *tables, m *ModelSupplemental) error {
	c, err := newConversionData(m)
	if err != nil {
		return err
	}
	t.bases = c.bases
	offsetIndex := func(o *big.Rat) int {
		n, d := floats(o)
		i := slices.Index(t.offsets, [2]float64{n, d})
		if i < 0 {
			i = len(t.offsets)
			t.offsets = append(t.offsets, [2]float64{n, d})
		}
		return i
	}
	offsetIndex(new(big.Rat))

	t.conversions = make([]conversion, len(t.units))
	for i := range t.units {
		id := t.ids.Key(i)
		u, err := c.parse(id)
		if noConversion[id] {
			if err == nil {
				return fmt.Errorf("unit %s has a conversion", id)
			}
			continue
		}
		if err != nil {
			return err
		}
		cv := conversion{base: t.baseIndex(u.base), offset: offsetIndex(u.offset)}
		switch u.special {
		case "":
			cv.num, cv.den = floats(u.factor)
		case "beaufort":
			// Package unit converts beaufort by a table of its own, as ICU does.
			if u.factor.Cmp(big.NewRat(1, 1)) != 0 || cv.offset != 0 {
				return errors.New("beaufort with a factor or an offset")
			}
		default:
			return fmt.Errorf("unit %s: %w: special conversion %q", id, errUnsupported,
				u.special)
		}
		t.conversions[i] = cv
	}
	if _, ok := phash.Find(&t.ids, "beaufort"); !ok {
		return errors.New("no unit beaufort")
	}

	for _, q := range m.Quantities {
		f, err := c.parseBase(q.BaseUnit)
		if err != nil {
			return err
		}
		for _, p := range t.quantities {
			if p.name == q.Quantity || t.baseIndex(f) == p.base {
				return fmt.Errorf("quantities %s and %s of the same name or base unit",
					p.name, q.Quantity)
			}
		}
		t.quantities = append(t.quantities, quantity{q.Quantity, t.baseIndex(f)})
	}
	slices.SortFunc(t.quantities, func(a, b quantity) int { return cmp.Compare(a.name, b.name) })
	return t.buildPreferences(c, m.Preferences)
}

// baseIndex returns the indexes of the parts of f in t.dimensions,
// which it adds if new.
func (t *tables) baseIndex(f baseForm) [2]int {
	var indexes [2]int
	for i, dims := range f {
		j := slices.IndexFunc(t.dimensions, func(d []int) bool { return slices.Equal(d, dims) })
		if j < 0 {
			j = len(t.dimensions)
			t.dimensions = append(t.dimensions, dims)
		}
		indexes[i] = j
	}
	return indexes
}

// quantityOf returns the index in t.quantities of the quantity of a unit with
// the base form f, or -1. As in ICU, it tries f, its reciprocal, and then both
// simplified, unless a base unit cancels out.
func (t *tables) quantityOf(f baseForm) int {
	forms := []baseForm{f, f.reciprocal()}
	if s, out := f.simplified(); !out {
		forms = append(forms, s, s.reciprocal())
	}
	for _, g := range forms {
		for i, q := range t.quantities {
			if slices.Equal(t.dimensions[q.base[0]], g[0]) &&
				slices.Equal(t.dimensions[q.base[1]], g[1]) {
				return i
			}
		}
	}
	return -1
}

// buildPreferences adds to t the unit preferences of data.
func (t *tables) buildPreferences(c *conversionData, data []ModelPreferences) error {
	// lists holds the units that each quantity, usage and region prefer,
	// in the order of the data.
	type key struct{ quantity, usage, region string }
	lists := make(map[key][]preference)
	for _, ps := range data {
		q := slices.IndexFunc(t.quantities, func(q quantity) bool { return q.name == ps.Category })
		if q < 0 {
			return fmt.Errorf("preferences of unknown quantity %q", ps.Category)
		}
		for _, p := range ps.Preferences {
			pref, err := t.preference(c, p, q)
			if err != nil {
				return fmt.Errorf("%s %s: %w", ps.Category, ps.Usage, err)
			}
			for r := range strings.FieldsSeq(p.Regions) {
				if r != "001" && (len(r) != 2 || !isUpper(r[0]) || !isUpper(r[1])) {
					return fmt.Errorf("%s %s: invalid region %q", ps.Category, ps.Usage, r)
				}
				k := key{ps.Category, ps.Usage, r}
				lists[k] = append(lists[k], pref)
			}
		}
	}

	keys := slices.SortedFunc(maps.Keys(lists), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.quantity, b.quantity), cmp.Compare(a.usage, b.usage),
			cmp.Compare(a.region, b.region))
	})
	for _, k := range keys {
		if _, ok := lists[key{k.quantity, k.usage, "001"}]; !ok {
			return fmt.Errorf("%s %s: no preferences of 001", k.quantity, k.usage)
		}
		// Lists share their preferences where one is in another.
		prefs := lists[k]
		first := len(t.preferences)
		for i := range len(t.preferences) - len(prefs) + 1 {
			if slices.Equal(t.preferences[i:i+len(prefs)], prefs) {
				first = i
				break
			}
		}
		if first == len(t.preferences) {
			t.preferences = append(t.preferences, prefs...)
		}
		systems := 1<<len(measurementSystems) - 1
		for _, p := range prefs {
			for _, id := range p.ids {
				if id == "" {
					continue
				}
				u, _ := c.parse(id)
				for _, s := range u.simples {
					systems &= systemsOf(c.simple[s].systems)
				}
			}
		}
		t.preferenceLists = append(t.preferenceLists, preferenceList{
			quantity: slices.IndexFunc(t.quantities, func(q quantity) bool {
				return q.name == k.quantity
			}),
			usage: k.usage, region: k.region, first: first, n: len(prefs), systems: systems,
		})
	}
	return nil
}

// preference returns the preference p of the quantity t.quantities[q].
func (t *tables) preference(c *conversionData, p ModelPreference, q int) (
	preference, error,
) {
	pref := preference{geq: 1, precision: p.Skeleton}
	if p.Geq != "" {
		var err error
		if pref.geq, err = strconv.ParseFloat(p.Geq, 64); err != nil || pref.geq <= 0 {
			return pref, fmt.Errorf("invalid geq %q", p.Geq)
		}
	}
	if p.Skeleton != "" && !strings.HasPrefix(p.Skeleton, "precision-increment/") {
		return pref, fmt.Errorf("%w: skeleton %q", errUnsupported, p.Skeleton)
	}
	ids := strings.Split(p.Unit, "-and-")
	if len(ids) > len(pref.ids) {
		return pref, fmt.Errorf("%w: unit %q of more than two units", errUnsupported, p.Unit)
	}
	var factors [2]*big.Rat
	for i, id := range ids {
		u, err := c.parse(id)
		if err != nil {
			return pref, err
		}
		// The unit converts from those of the quantity, such as
		// milligram-ofglucose-per-deciliter from millimole-per-liter, which ICU finds
		// of no quantity, or their reciprocal, such as mile-per-gallon, but not that
		// of a mixed unit.
		b := t.quantities[q].base
		s := baseForm{t.dimensions[b[0]], t.dimensions[b[1]]}.signed()
		r := make([]int, len(s))
		for i, d := range s {
			r[i] = -d
		}
		if us := u.base.signed(); !slices.Equal(us, s) &&
			(len(ids) > 1 || !slices.Equal(us, r)) || len(ids) > 1 && u.special != "" {
			return pref, fmt.Errorf("unit %q of another quantity", id)
		}
		if pref.units[i], err = t.unitOf(id); err != nil {
			return pref, err
		}
		pref.ids[i], factors[i] = id, u.factor
	}
	if len(ids) == 2 && factors[0].Cmp(factors[1]) <= 0 {
		return pref, fmt.Errorf("mixed unit %q without the larger unit first", p.Unit)
	}
	return pref, nil
}

// unitOf returns the indexes in t.ids plus 1 of the unit id, or of its numerator
// and denominator, such as millimeter and hour of millimeter-per-hour.
func (t *tables) unitOf(id string) ([2]int, error) {
	if i, ok := phash.Find(&t.ids, id); ok {
		return [2]int{i + 1}, nil
	}
	num, den, _ := strings.Cut(id, "-per-")
	i, ok1 := phash.Find(&t.ids, num)
	j, ok2 := phash.Find(&t.ids, den)
	if !ok1 || !ok2 || strings.Contains(den, "-per-") {
		return [2]int{}, fmt.Errorf("unit %q without names", id)
	}
	return [2]int{i + 1, j + 1}, nil
}

// systemsOf returns the bits of the measurement systems of a unit of systems.
// As in ICU, a unit of metric_adjacent belongs to all, and the systems match
// as substrings.
func systemsOf(systems string) int {
	if strings.Contains(systems, "metric_adjacent") {
		return 1<<len(measurementSystems) - 1
	}
	bits := 0
	for i, s := range measurementSystems {
		if strings.Contains(systems, s) {
			bits |= 1 << i
		}
	}
	return bits
}

// buildRegions sets the bits of the regular regions of two letters in t.regions,
// the regions that ICU takes from the keywords rg and sd.
func buildRegions(t *tables, v gen.ModelValidity) error {
	for _, id := range v.IDs {
		if id.Type != "region" || id.IDStatus != "regular" {
			continue
		}
		for r := range strings.FieldsSeq(id.Codes) {
			codes, err := gen.ExpandRange(r)
			if err != nil {
				return err
			}
			for _, code := range codes {
				if len(code) == 2 && isUpper(code[0]) && isUpper(code[1]) {
					i := int(code[0]-'A')*26 + int(code[1]-'A')
					t.regions[i/64] |= 1 << (i % 64)
				}
			}
		}
	}
	if t.regions == ([len(t.regions)]uint64{}) {
		return errors.New("no regular regions")
	}
	return nil
}

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

// writeConversions writes the conversions of the units, the quantities,
// the unit preferences and the regular regions.
func writeConversions(writef func(string, ...any), t *tables) error {
	if len(t.dimensions) > 1<<8 || len(t.offsets) > 1<<8 ||
		len(t.preferences) > 1<<16 || len(t.quantities) > 1<<8 {
		return errors.New("too many dimensions, offsets, preferences or quantities")
	}
	writef("// dims holds the powers of the base units %s.\n",
		strings.Join(t.bases, ", "))
	writef("type dims [%d]uint8\n\n", len(t.bases))
	writef("var dimensions = [...]dims{\n")
	for _, d := range t.dimensions {
		writef("{")
		for _, p := range d {
			if p > math.MaxInt8 {
				return errors.New("power of a base unit out of range")
			}
			writef("%d,", p)
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var conversions = [...]conversion{\n")
	for i, c := range t.conversions {
		writef("{%s, %s, [2]uint8{%d, %d}, %d}, // %s\n", float(c.num), float(c.den),
			c.base[0], c.base[1], c.offset, t.ids.Key(i))
	}
	writef("}\n\n")
	writef("var offsets = [...][2]float64{\n")
	for _, o := range t.offsets {
		writef("{%s, %s},\n", float(o[0]), float(o[1]))
	}
	writef("}\n\n")

	writef("var quantities = [...]quantity{\n")
	for _, q := range t.quantities {
		writef("{%q, [2]uint8{%d, %d}},\n", q.name, q.base[0], q.base[1])
	}
	writef("}\n\n")

	precisions := []string{""}
	for _, p := range t.preferences {
		if !slices.Contains(precisions, p.precision) {
			precisions = append(precisions, p.precision)
		}
	}
	writef("var precisions = [...]string%s\n\n", strings.TrimPrefix(
		fmt.Sprintf("%#v", precisions), "[]string"))
	writef("var preferences = [...]preference{\n")
	for _, p := range t.preferences {
		writef("{[2]Unit{")
		for _, u := range p.units {
			writef("{%d, %d},", u[0], u[1])
		}
		id := p.ids[0]
		if p.ids[1] != "" {
			id += "-and-" + p.ids[1]
		}
		writef("}, %s, %d}, // %s\n", float(p.geq), slices.Index(precisions, p.precision), id)
	}
	writef("}\n\n")

	var usages []string
	for _, l := range t.preferenceLists {
		if !slices.Contains(usages, l.usage) {
			usages = append(usages, l.usage)
		}
	}
	slices.Sort(usages)
	writef("var usages = [...]string%s\n\n", strings.TrimPrefix(
		fmt.Sprintf("%#v", usages), "[]string"))
	writef("var preferenceLists = [...]preferenceList{\n")
	for _, l := range t.preferenceLists {
		if l.n >= 1<<8 || len(usages) > 1<<8 {
			return errors.New("too many usages or preferences of a region")
		}
		region := "0, 0"
		if l.region != "001" {
			region = fmt.Sprintf("'%c', '%c'", l.region[0], l.region[1])
		}
		writef("{%d, %d, [2]byte{%s}, %d, %d, %#b}, // %s %s %s\n", l.quantity,
			slices.Index(usages, l.usage), region, l.first, l.n, l.systems,
			t.quantities[l.quantity].name, l.usage, l.region)
	}
	writef("}\n\n")

	writef("var regularRegions = [...]uint64{\n")
	for _, w := range t.regions {
		if w == 0 {
			writef("0,\n")
		} else {
			writef("%#x,\n", w)
		}
	}
	writef("}\n\n")
	return nil
}

// float returns the Go source of f.
func float(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

type ModelLists struct {
	Version ModelVersion         `json:"version"`
	Locales map[string]ModelList `json:"locales"`
}

// ModelList maps the widths long, short and narrow to the list pattern of
// two units, such as {0}, {1}, where it differs from that of the truncation
// parent, such as de for de-CH.
type ModelList map[string]string

// buildLists adds to t the list patterns of two units of each of its locales.
func buildLists(t *tables, own map[string]ModelList) error {
	if _, ok := own["und"]; !ok {
		return errors.New("no list patterns of the root locale und")
	}
	resolved := make(map[string]ModelList, len(own))
	var listsOf func(l string) ModelList
	listsOf = func(l string) ModelList {
		if r, ok := resolved[l]; ok {
			return r
		}
		r := make(ModelList)
		if l != "und" {
			maps.Copy(r, listsOf(truncate(l, own)))
		}
		maps.Copy(r, own[l])
		resolved[l] = r
		return r
	}
	byTag := make(map[string]ModelList, len(own))
	for k := range own {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		byTag[tag.String()] = listsOf(k)
	}
	indexes := make(map[string]int, len(t.locales))
	for i, l := range t.locales {
		indexes[l.tag] = i
	}
	for tag := range byTag {
		if _, ok := indexes[tag]; !ok {
			return fmt.Errorf("%s: list patterns, but no units", tag)
		}
	}

	t.listsOf = make([]int, len(t.locales))
	for i, l := range t.locales {
		// Without list patterns of its own, a locale has those of its parent.
		lists, ok := byTag[l.tag]
		for j := i; !ok && j != 0; {
			j = t.locales[j].parent
			lists, ok = byTag[t.locales[j].tag]
		}
		var patterns [len(widths)]string
		for w, width := range widths {
			p := lists[width]
			if !isPattern(p, true, true) {
				return fmt.Errorf("%s: invalid %s list pattern %q", l.tag, width, p)
			}
			patterns[w] = p
		}
		j := slices.Index(t.listPatterns, patterns)
		if j < 0 {
			j = len(t.listPatterns)
			t.listPatterns = append(t.listPatterns, patterns)
		}
		t.listsOf[i] = j
	}
	if len(t.listPatterns) > 1<<8 {
		return errors.New("too many list patterns")
	}
	return nil
}

// writeLists writes the list patterns of the locales, whose texts are at offsets
// in texts.
func writeLists(writef func(string, ...any), t *tables, offsets map[string]int) error {
	writef("var listPatterns = [...][%d]text{\n", len(widths))
	for _, p := range t.listPatterns {
		writef("{")
		for _, s := range p {
			if len(s) >= 1<<textLengthBits {
				return fmt.Errorf("list pattern %q too long", s)
			}
			writef("%d,", offsets[s]<<textLengthBits|len(s))
		}
		writef("}, // %q\n", p)
	}
	writef("}\n\n")
	writef("var listsOf = [...]uint8{")
	for i, j := range t.listsOf {
		if i%32 == 0 {
			writef("\n")
		}
		writef("%d,", j)
	}
	writef("\n}\n\n")
	return nil
}
