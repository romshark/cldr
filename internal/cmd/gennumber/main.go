package main

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds the files that the package doc describes. numberingSystems.json
// is this file of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/numberingSystems.json
//
//go:embed numbers.json numberingSystems.json root.json icu.json
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelNumberingSystems struct {
	Supplemental struct {
		Version          ModelVersion                    `json:"version"`
		NumberingSystems map[string]ModelNumberingSystem `json:"numberingSystems"`
	} `json:"supplemental"`
}

type ModelNumberingSystem struct {
	Digits string `json:"_digits"`
	Type   string `json:"_type"`
}

// ModelLocale holds the number data of a locale.
type ModelLocale struct {
	MinimumGroupingDigits  string `json:"minimumGroupingDigits"`
	DefaultNumberingSystem string `json:"defaultNumberingSystem"`
	// OtherNumberingSystems maps native, traditional and finance
	// to numbering systems.
	OtherNumberingSystems map[string]string      `json:"otherNumberingSystems"`
	Systems               map[string]ModelSystem `json:"systems"`
	// Currencies holds the pattern or separators of the currencies that have
	// their own, such as EUR in en-150, by code.
	Currencies map[string]ModelCurrencyFormat `json:"currencies"`
}

// ModelSystem holds the number data of a locale in a numbering system.
// The data it lacks is that of the numbering system latn.
type ModelSystem struct {
	Symbols          map[string]string     `json:"symbols"`
	DecimalFormat    string                `json:"decimalFormat"`
	PercentFormat    string                `json:"percentFormat"`
	CurrencyFormat   string                `json:"currencyFormat"`
	AccountingFormat string                `json:"accountingFormat"`
	ScientificFormat string                `json:"scientificFormat"`
	RangePattern     string                `json:"rangePattern"` // Such as {0}–{1}.
	CurrencySpacing  *ModelCurrencySpacing `json:"currencySpacing"`
	// The compact patterns by key, such as 1000-count-one.
	CompactShort    map[string]string `json:"compactShort"`
	CompactLong     map[string]string `json:"compactLong"`
	CompactCurrency map[string]string `json:"compactCurrency"`
}

// ModelCurrencyFormat holds the pattern and separators of a currency,
// each empty if those of the locale.
type ModelCurrencyFormat struct {
	Pattern string `json:"pattern"`
	Decimal string `json:"decimal"`
	Group   string `json:"group"`
}

// ModelSymbols holds the symbols of a locale in a numbering system.
type ModelSymbols struct {
	Decimal, Group                 string
	CurrencyDecimal, CurrencyGroup string
	PercentSign, PerMille          string
	PlusSign, MinusSign            string
	ApproximatelySign              string
	Exponential                    string
	Infinity, NaN                  string
}

// ModelCurrencySpacing holds the spacing of a currency symbol before
// and after the number.
type ModelCurrencySpacing struct {
	BeforeCurrency ModelSpacing `json:"beforeCurrency"`
	AfterCurrency  ModelSpacing `json:"afterCurrency"`
}

// ModelSpacing holds a rule of [currency spacing].
//
// [currency spacing]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Currencies
type ModelSpacing struct {
	CurrencyMatch    string `json:"currencyMatch"`
	SurroundingMatch string `json:"surroundingMatch"`
	InsertBetween    string `json:"insertBetween"`
}

// spacing is the only currency spacing that package number supports,
// that of the root locale.
var spacing = ModelSpacing{"[[:^S:]&[:^Z:]]", "[:digit:]", "\u00a0"}

func main() {
	fOut := flag.String("out", "number_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "number", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the number formats in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	systems, err := gen.ReadJSON[ModelNumberingSystems](fsys, "numberingSystems.json")
	if err != nil {
		return err
	}
	own, err := gen.ReadJSON[map[string]map[string]any](fsys, "numbers.json")
	if err != nil {
		return err
	}
	root, err := gen.ReadJSON[map[string]any](fsys, "root.json")
	if err != nil {
		return err
	}
	icu, err := gen.ReadJSON[map[string]map[string]any](fsys, "icu.json")
	if err != nil {
		return err
	}
	locales, err := resolve(own, root, icu)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, &systems, locales); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// resolve returns the data of each locale of own, which holds only what differs
// from its parent, with what it inherits. root adds numbering systems to the root
// locale und, and icu adds them to its locales.
func resolve(
	own map[string]map[string]any, root map[string]any, icu map[string]map[string]any,
) (map[string]ModelLocale, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no numbers of the root locale und")
	}
	own = maps.Clone(own)
	for k, systems := range icu {
		own[k] = merge(own[k], map[string]any{"systems": systems})
	}
	tags, err := tagsOf(own)
	if err != nil {
		return nil, err
	}
	full := make(map[string]map[string]any, len(own))
	var fullOf func(k string) map[string]any
	fullOf = func(k string) map[string]any {
		if m, ok := full[k]; ok {
			return m
		}
		var m map[string]any
		if k == "und" {
			m = merge(map[string]any{"systems": root}, own[k])
		} else {
			m = merge(fullOf(parents(k, tags)[1]), own[k])
		}
		full[k] = m
		return m
	}
	locales := make(map[string]ModelLocale, len(own))
	for k := range own {
		data, err := json.Marshal(fullOf(k))
		if err != nil {
			return nil, err
		}
		var l ModelLocale
		if err := json.Unmarshal(data, &l); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		locales[k] = l
	}
	return locales, nil
}

// merge returns the JSON object child with what it lacks of parent.
func merge(parent, child map[string]any) map[string]any {
	m := make(map[string]any, len(parent)+len(child))
	maps.Copy(m, parent)
	for k, v := range child {
		p, ok1 := m[k].(map[string]any)
		c, ok2 := v.(map[string]any)
		if ok1 && ok2 {
			v = merge(p, c)
		}
		m[k] = v
	}
	return m
}

// tagsOf maps the canonical tags of the keys of locales to the keys.
func tagsOf[V any](locales map[string]V) (map[string]string, error) {
	tags := make(map[string]string, len(locales))
	for _, k := range slices.Sorted(maps.Keys(locales)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return nil, err
		}
		if _, ok := tags[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", tag, k)
		}
		tags[tag.String()] = k
	}
	return tags, nil
}

// parents returns k and the keys in tags of its parents, up to und.
func parents(k string, tags map[string]string) []string {
	keys := []string{k}
	for tag := locale.MustParse(k); tag != locale.Root; {
		tag = tag.Parent()
		if p, ok := tags[tag.String()]; ok {
			keys = append(keys, p)
		}
	}
	if keys[len(keys)-1] != "und" {
		keys = append(keys, "und")
	}
	return keys
}

// format is a number format of a locale, as package number holds it.
// The affixes and separators hold the symbols of the locale.
type format struct {
	posPrefix, posSuffix string
	negPrefix, negSuffix string
	decimal, group       string
	nan, infinity        string
	zero                 rune
	currency             bool // Whether the affixes hold ¤ for the currency symbol.
	minInt               int
	minFrac, maxFrac     int
	primary, secondary   int
	minGrouping          int
	scale                int
}

// formatIDs are the indexes of the decimal, percent and currency format of a locale,
// and of its currencyFormats.
type formatIDs struct{ decimal, percent, currency, currencies int }

// currencyFormat is the format of the currency with the code.
type currencyFormat struct {
	code   string
	format format
}

// keywords are the values of the keyword nu that name the numbering systems
// of a locale, as CLDR calls them in otherNumberingSystems. Each falls back
// to the next, and default stands for the default numbering system.
var keywords = map[string][]string{
	"native":   {"native", "default"},
	"traditio": {"traditional", "native", "default"},
	"finance":  {"finance", "default"},
}

// numbers is the data of a locale in a numbering system, as package number
// finds it from its key in [localeIDs].
type numbers struct {
	decimal, percent, currency, accounting format
	// currencies holds the formats of the currencies with their own, sorted by code,
	// except those equal to both currency and accounting.
	currencies []currencyFormat
	skeleton   skeleton
	ranges     ranges
}

// ranges is the range data of a locale in a numbering system, as package number
// keeps it.
type ranges struct{ pattern, approx, minus string }

// skeleton is the data of a locale in a numbering system that only
// skeletons use.
type skeleton struct {
	symbols ModelSymbols
	// The patterns of the decimal, percent, currency, accounting
	// and scientific formats.
	patterns [5]string
	// The compact patterns of the short, long and currency formats.
	compact     [3][]compactEntry
	currencies  []currencyPattern
	minGrouping int
	zero        rune
}

// currencyPattern is the pattern and separators of the currency with the code.
type currencyPattern struct {
	code, pattern, decimal, group string
}

// compactEntry is a compact pattern of a power of 10 and a plural form.
type compactEntry struct {
	magnitude, plural int
	pattern           string
}

// generator computes the data of the keys of [localeIDs].
type generator struct {
	systems *ModelNumberingSystems
	locales map[string]ModelLocale
	// tags maps the tags of the locales to their keys in locales.
	tags map[string]string
	// keys maps the keys of localeIDs to their data.
	keys map[string]*numbers
}

func write(
	b *bytes.Buffer, pkgName string,
	systems *ModelNumberingSystems, locales map[string]ModelLocale,
) error {
	und, ok := locales["und"]
	if !ok {
		return errors.New("no numbers of the root locale und")
	}
	if s := und.Systems["latn"].CurrencySpacing; s == nil ||
		s.BeforeCurrency != spacing || s.AfterCurrency != spacing {
		return errors.New("unsupported currencySpacing of und")
	}
	tags, err := tagsOf(locales)
	if err != nil {
		return err
	}
	for _, t := range slices.Sorted(maps.Keys(tags)) {
		k := tags[t]
		for _, ns := range slices.Sorted(maps.Keys(locales[k].Systems)) {
			s := locales[k].Systems[ns].CurrencySpacing
			if s != nil && (s.BeforeCurrency != spacing || s.AfterCurrency != spacing) {
				return fmt.Errorf("%s: currencySpacing of %s differs from und", k, ns)
			}
		}
	}
	g := &generator{
		systems: systems, locales: locales, tags: tags,
		keys: make(map[string]*numbers),
	}
	if err := g.register(); err != nil {
		return err
	}
	return g.write(b, pkgName)
}

// register sets the keys of g: the tags of the locales, those with the likely
// region of a locale, and those with the keyword nu whose data the parents
// of the tag in keys don't have.
func (g *generator) register() error {
	for t, k := range g.tags {
		n, err := g.numbersOf(k, "")
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		g.keys[t] = n
	}
	// Package number looks up a tag and then its parents. Registering the likely
	// tags saves common tags, such as en-US, the lookups of their parents, and gives
	// tags such as sr-ME the data of their likely script.
	scripted := make(map[string]locale.Tag)
	for t, tag := range gen.LikelyTags(maps.Keys(g.tags)) {
		if tag.String() != t {
			scripted[t] = tag
			continue
		}
		g.keys[t] = g.keys[g.nearest(tag)]
	}
	// The parents of a tag come before it, so that the keys with nu
	// that a tag registers are known to the tags that inherit them.
	tags := slices.Collect(maps.Keys(g.keys))
	slices.SortFunc(tags, func(a, b string) int {
		return cmp.Or(cmp.Compare(depth(a), depth(b)), cmp.Compare(a, b))
	})
	for _, t := range tags {
		k := g.nearest(locale.MustParse(t))
		systems := slices.Collect(maps.Keys(g.locales[k].Systems))
		systems = append(systems, slices.Collect(maps.Keys(keywords))...)
		slices.Sort(systems)
		for _, ns := range systems {
			system, ok := g.locales[k].Systems[ns]
			if ok && k != "und" && ns != "latn" &&
				reflect.DeepEqual(system, g.locales["und"].Systems[ns]) {
				// The locale has the data of the root locale in ns, such as arab.
				// ICU takes only the symbols of root there, but taking all of its
				// data saves the keys of most locales.
				continue
			}
			n, err := g.numbersOf(k, ns)
			if err != nil {
				return fmt.Errorf("%s-u-nu-%s: %w", t, ns, err)
			}
			found, err := g.find(t, ns)
			if err != nil {
				return fmt.Errorf("%s-u-nu-%s: %w", t, ns, err)
			}
			if !reflect.DeepEqual(n, found) {
				g.keys[t+"-u-nu-"+ns] = n
			}
		}
	}
	if err := g.registerScripted(scripted); err != nil {
		return err
	}
	// Package number sets the digits of keys with a numbering system, so these can
	// have the digits of latn and share formats, as ba-u-nu-thai and ba-u-nu-tibt
	// do. A key with the data of a key without one, such as gu-u-nu-gujr with that
	// of gu-u-nu-native, keeps its digits to share that instead.
	withDigits := make(map[string]bool)
	for t, n := range g.keys {
		if !isSystemKey(t) {
			withDigits[fmt.Sprint(*n)] = true
		}
	}
	for t, n := range g.keys {
		if isSystemKey(t) && !withDigits[fmt.Sprint(*n)] {
			g.keys[t] = n.withZero('0')
		}
	}
	return nil
}

// isSystemKey reports whether the key t has -u-nu- with a numbering system,
// not a keyword such as native.
func isSystemKey(t string) bool {
	_, ns, ok := strings.Cut(t, "-u-nu-")
	_, isKeyword := keywords[ns]
	return ok && !isKeyword
}

// registerScripted sets the keys of the tags that take the data of others,
// such as sr-ME of sr-Latn-ME, and those with the keyword nu whose data
// their parents, such as sr, don't have.
func (g *generator) registerScripted(tags map[string]locale.Tag) error {
	systems := make(map[string]bool)
	for _, l := range g.locales {
		for ns := range l.Systems {
			systems[ns] = true
		}
	}
	for ns := range keywords {
		systems[ns] = true
	}
	// Numbering systems without data take that of latn, so it comes first.
	delete(systems, "latn")
	sorted := slices.Insert(slices.Sorted(maps.Keys(systems)), 0, "latn")
	for _, t := range slices.Sorted(maps.Keys(tags)) {
		g.keys[t] = g.keys[g.nearest(tags[t])]
		for _, ns := range sorted {
			n, err := g.find(tags[t].String(), ns)
			if err != nil {
				return fmt.Errorf("%s-u-nu-%s: %w", tags[t], ns, err)
			}
			found, err := g.find(t, ns)
			if err != nil {
				return fmt.Errorf("%s-u-nu-%s: %w", t, ns, err)
			}
			if !reflect.DeepEqual(n, found) {
				g.keys[t+"-u-nu-"+ns] = n
			}
		}
	}
	return nil
}

// depth returns the number of parents of the tag t.
func depth(t string) int {
	n := 0
	for tag := locale.MustParse(t); tag != locale.Root; tag = tag.Parent() {
		n++
	}
	return n
}

// nearestKey returns tag, or its nearest parent, in the keys of g.
func (g *generator) nearestKey(tag locale.Tag) string {
	for {
		if _, ok := g.keys[tag.String()]; ok {
			return tag.String()
		}
		tag = tag.Parent()
	}
}

// nearest returns the key of tag in the locales, or that of its nearest parent.
func (g *generator) nearest(tag locale.Tag) string {
	for {
		if k, ok := g.tags[tag.String()]; ok {
			return k
		}
		tag = tag.Parent()
	}
}

// find returns the data that package number finds for the tag t with
// the keyword nu set to ns. For a numbering system, it takes the data of the key
// t-u-nu-ns, or of t if ns names its numbering system, or else those of the parents
// of t, and with no data there, the data in latn with the digits of ns.
// For a keyword such as native, it takes the data of the key t-u-nu-ns,
// or else those of the parents of t, and with no data there, that of t.
func (g *generator) find(t, ns string) (*numbers, error) {
	if ns == "" {
		return g.keys[g.nearestKey(locale.MustParse(t))], nil
	}
	_, isKeyword := keywords[ns]
	zero, err := zeroDigit(ns, g.systems)
	if !isKeyword && err != nil {
		return nil, err
	}
	for tag := locale.MustParse(t); ; tag = tag.Parent() {
		if n, ok := g.keys[tag.String()+"-u-nu-"+ns]; ok {
			if !isKeyword {
				n = n.withZero(zero)
			}
			return n, nil
		}
		if n, ok := g.keys[tag.String()]; ok && !isKeyword && n.decimal.zero == zero {
			return n, nil
		}
		if tag == locale.Root {
			break
		}
	}
	if isKeyword {
		return g.find(t, "")
	}
	n, err := g.find(t, "latn")
	if err != nil {
		return nil, err
	}
	return n.withZero(zero), nil
}

// withZero returns n with the digits that start at zero.
func (n *numbers) withZero(zero rune) *numbers {
	m := *n
	m.decimal.zero, m.percent.zero = zero, zero
	m.currency.zero, m.accounting.zero = zero, zero
	m.currencies = slices.Clone(n.currencies)
	for i := range m.currencies {
		m.currencies[i].format.zero = zero
	}
	m.skeleton.zero = zero
	return &m
}

// numberingSystem returns the numbering system of the locale k that ns,
// a value of the keyword nu, names: the default one if ns is empty, and latn
// for an algorithmic one, such as roman.
func (g *generator) numberingSystem(k, ns string) string {
	l := g.locales[k]
	if ns == "" {
		ns = l.DefaultNumberingSystem
	}
	if fallbacks, ok := keywords[ns]; ok {
		for _, f := range fallbacks {
			if ns = l.OtherNumberingSystems[f]; f == "default" {
				ns = l.DefaultNumberingSystem
			}
			if ns != "" {
				break
			}
		}
	}
	if g.systems.Supplemental.NumberingSystems[ns].Type == "algorithmic" {
		ns = "latn"
	}
	return ns
}

// numbersOf returns the data of the locale k in the numbering system that ns,
// a value of the keyword nu, names. As in ICU, a numbering system takes
// the symbols and patterns it lacks from latn.
func (g *generator) numbersOf(k, ns string) (*numbers, error) {
	ns = g.numberingSystem(k, ns)
	l := g.locales[k]
	system, latn := l.Systems[ns], l.Systems["latn"]
	symbol := func(name string) string {
		return cmp.Or(system.Symbols[name], latn.Symbols[name])
	}
	s := ModelSymbols{
		Decimal: symbol("decimal"), Group: symbol("group"),
		CurrencyDecimal: symbol("currencyDecimal"),
		CurrencyGroup:   symbol("currencyGroup"),
		PercentSign:     symbol("percentSign"), PerMille: symbol("perMille"),
		PlusSign: symbol("plusSign"), MinusSign: symbol("minusSign"),
		ApproximatelySign: symbol("approximatelySign"),
		Exponential:       symbol("exponential"),
		Infinity:          symbol("infinity"), NaN: symbol("nan"),
	}
	s.CurrencyDecimal = cmp.Or(s.CurrencyDecimal, s.Decimal)
	s.CurrencyGroup = cmp.Or(s.CurrencyGroup, s.Group)
	zero, err := zeroDigit(ns, g.systems)
	if err != nil {
		return nil, err
	}
	minGrouping, err := strconv.Atoi(l.MinimumGroupingDigits)
	if err != nil || minGrouping < 1 {
		return nil, fmt.Errorf("invalid minimumGroupingDigits %q",
			l.MinimumGroupingDigits)
	}
	rangePattern := cmp.Or(system.RangePattern, latn.RangePattern)
	if err := checkRangePattern(rangePattern); err != nil {
		return nil, err
	}
	n := &numbers{
		skeleton: skeleton{symbols: s, minGrouping: minGrouping, zero: zero},
		ranges:   ranges{rangePattern, s.ApproximatelySign, s.MinusSign},
	}
	sk := &n.skeleton
	sk.patterns = [5]string{
		cmp.Or(system.DecimalFormat, latn.DecimalFormat),
		cmp.Or(system.PercentFormat, latn.PercentFormat),
		cmp.Or(system.CurrencyFormat, latn.CurrencyFormat),
		cmp.Or(system.AccountingFormat, latn.AccountingFormat),
		cmp.Or(system.ScientificFormat, latn.ScientificFormat),
	}
	if ns == "arab" && system.AccountingFormat == "" {
		// In root, the accounting format of arab aliases its currency format.
		sk.patterns[3] = sk.patterns[2]
	}
	if err := checkScientific(sk.patterns[4]); err != nil {
		return nil, fmt.Errorf("scientific format %q: %w", sk.patterns[4], err)
	}
	base := format{nan: s.NaN, infinity: s.Infinity, zero: zero, minGrouping: minGrouping}
	compiled := [4]*format{&n.decimal, &n.percent, &n.currency, &n.accounting}
	for i, name := range [...]string{"decimal", "percent", "currency", "accounting"} {
		f := base
		f.decimal, f.group = s.Decimal, s.Group
		if f.currency = i >= 2; f.currency {
			f.decimal, f.group = s.CurrencyDecimal, s.CurrencyGroup
		}
		if err := compile(&f, sk.patterns[i], s); err != nil {
			return nil, fmt.Errorf("%s format %q: %w", name, sk.patterns[i], err)
		}
		*compiled[i] = f
	}

	// As in ICU, a currency takes its pattern and separators from the locale that
	// sets them, k or a parent, and those that locale doesn't set from its currency
	// format in latn. The other symbols and the digits come from k.
	for _, code := range slices.Sorted(maps.Keys(l.Currencies)) {
		keys := parents(k, g.tags)
		own := k
		for _, p := range keys[1:] {
			if g.locales[p].Currencies[code] != l.Currencies[code] {
				break
			}
			own = p
		}
		o, c := g.locales[own].Systems["latn"], l.Currencies[code]
		p := currencyPattern{
			code:    code,
			pattern: cmp.Or(c.Pattern, o.CurrencyFormat),
			decimal: cmp.Or(c.Decimal,
				o.Symbols["currencyDecimal"], o.Symbols["decimal"]),
			group: cmp.Or(c.Group, o.Symbols["currencyGroup"], o.Symbols["group"]),
		}
		sk.currencies = append(sk.currencies, p)
		f := base
		f.decimal, f.group, f.currency = p.decimal, p.group, true
		if err := compile(&f, p.pattern, s); err != nil {
			return nil, fmt.Errorf("%s: currency format %q: %w", code, p.pattern, err)
		}
		// number.Accounting takes it too, so TRY in tr keeps the currency format
		// of tr there, which has no parentheses.
		if f != n.currency || f != n.accounting {
			n.currencies = append(n.currencies, currencyFormat{code, f})
		}
	}

	compacts := [3]func(ModelSystem) map[string]string{
		func(s ModelSystem) map[string]string { return s.CompactShort },
		func(s ModelSystem) map[string]string { return s.CompactLong },
		func(s ModelSystem) map[string]string { return s.CompactCurrency },
	}
	for i, get := range compacts {
		// As in ICU, the long patterns fall back to the short ones.
		patterns := orMap(get(system), get(latn))
		if len(patterns) == 0 && i == 1 {
			patterns = orMap(system.CompactShort, latn.CompactShort)
		}
		entries, err := compactEntries(patterns, i == 2)
		if err != nil {
			return nil, err
		}
		sk.compact[i] = entries
	}
	return n, nil
}

// checkRangePattern returns an error unless the range pattern p is {0}, text and {1},
// the only form that package number supports.
func checkRangePattern(p string) error {
	infix, ok1 := strings.CutPrefix(p, "{0}")
	infix, ok2 := strings.CutSuffix(infix, "{1}")
	if !ok1 || !ok2 || infix == "" || strings.ContainsAny(infix, "{}'") {
		return fmt.Errorf("%w: range pattern %q", errPattern, p)
	}
	return nil
}

// orMap is [cmp.Or] for maps.
func orMap(m, fallback map[string]string) map[string]string {
	if len(m) == 0 {
		return fallback
	}
	return m
}

// zeroDigit returns the digit zero of the numbering system name, whose digits
// must be 10 consecutive code points or those of hanidec, which package number knows.
// Package number keeps the digit zero in 17 bits.
func zeroDigit(name string, systems *ModelNumberingSystems) (rune, error) {
	system, ok := systems.Supplemental.NumberingSystems[name]
	if !ok || system.Type != "numeric" {
		return 0, fmt.Errorf("no numeric numbering system %q", name)
	}
	if system.Digits == hanidec {
		return '\u3007', nil // '〇'
	}
	zero, _ := utf8.DecodeRuneInString(system.Digits)
	i := 0
	for _, r := range system.Digits {
		if r != zero+rune(i) {
			i = -1
			break
		}
		i++
	}
	if i != 10 {
		return 0, fmt.Errorf("digits of %q aren't consecutive: %q", name, system.Digits)
	}
	if zero >= 1<<17 {
		return 0, fmt.Errorf("digit zero of %q out of range: %U", name, zero)
	}
	return zero, nil
}

const hanidec = "〇一二三四五六七八九"

// pluralForms are the plural forms of compact patterns, in the order of package
// number.
var pluralForms = [...]string{"zero", "one", "two", "few", "many", "other", "0", "1"}

// maxMagnitude bounds the powers of 10 of compact patterns, as in ICU.
const maxMagnitude = 20

// compactEntries returns the entries of the compact patterns, keyed
// as 1000-count-one, sorted by power of 10 and plural form. The patterns
// of currency formats hold ¤.
func compactEntries(patterns map[string]string, currency bool) ([]compactEntry, error) {
	var entries []compactEntry
	for key, p := range patterns {
		power, count, ok := strings.Cut(key, "-count-")
		plural := slices.Index(pluralForms[:], count)
		if !ok || plural < 0 || strings.Trim(power, "0") != "1" || power[0] != '1' {
			return nil, fmt.Errorf("invalid compact pattern key %q", key)
		}
		if len(power) > maxMagnitude {
			continue
		}
		if err := checkCompact(p, currency); err != nil {
			return nil, fmt.Errorf("compact pattern %q: %w", p, err)
		}
		entries = append(entries, compactEntry{len(power) - 1, plural, p})
	}
	slices.SortFunc(entries, func(a, b compactEntry) int {
		return cmp.Or(cmp.Compare(a.magnitude, b.magnitude),
			cmp.Compare(a.plural, b.plural))
	})
	// As in ICU, the patterns of a power of 10 must agree on the number of zeros.
	for i := 1; i < len(entries); i++ {
		a, b := entries[i-1], entries[i]
		za, zb := countZeros(a.pattern), countZeros(b.pattern)
		if a.magnitude == b.magnitude && za > 0 && zb > 0 && za != zb {
			return nil, fmt.Errorf("compact patterns %q and %q differ in zeros",
				a.pattern, b.pattern)
		}
	}
	return entries, nil
}

// countZeros counts the first run of zeros in p, as ICU does.
func countZeros(p string) int {
	start := strings.IndexByte(p, '0')
	if start < 0 {
		return 0
	}
	return len(p[start:]) - len(strings.TrimLeft(p[start:], "0"))
}

// checkCompact returns an error if package number can't read the compact
// pattern p: one of digits 0, which a currency pattern surrounds with affixes
// that hold one ¤, and a negative subpattern that sets the affixes.
// The affixes may hold minus and plus signs and quoted text.
func checkCompact(p string, currency bool) error {
	if p == "0" {
		// The pattern of the format without compact notation.
		return nil
	}
	positive, negative, hasNegative := strings.Cut(p, ";")
	subpatterns := []string{positive}
	if hasNegative {
		subpatterns = append(subpatterns, negative)
	}
	for _, sub := range subpatterns {
		prefix, number, suffix, err := split(sub)
		if errors.Is(err, errNoNumber) {
			// The affixes replace the number, as with mille, 1000 in fr.
			prefix, number, suffix, err = sub, "", "", nil
		}
		if err != nil {
			return err
		}
		if strings.Trim(number, "0") != "" {
			return fmt.Errorf("%w: number %q", errPattern, number)
		}
		var signs int
		for _, a := range [...]string{prefix, suffix} {
			_, err := affix(a, ModelSymbols{}, new(int), currency, &signs, true)
			if err != nil {
				return err
			}
		}
		if currency && signs != 1 {
			return fmt.Errorf("%w: %d currency signs", errPattern, signs)
		}
	}
	return nil
}

// checkScientific returns an error if package number can't read the scientific
// pattern p: a number of # alone or of 0 with fraction digits, which an exponent
// such as E0 or E+00 may follow, and affixes without signs other than minus.
// Package number writes one integer digit, as ICU does for these patterns.
func checkScientific(p string) error {
	if strings.Contains(p, ";") {
		return fmt.Errorf("%w: %q", errUnsupported, ';')
	}
	p, exponent := cutExponent(p)
	if digits := strings.TrimPrefix(exponent, "E"); exponent != "" &&
		strings.TrimPrefix(digits, "+") == "" {
		return fmt.Errorf("%w: exponent %q", errPattern, exponent)
	}
	prefix, number, suffix, err := split(p)
	if err != nil {
		return err
	}
	integer, fraction, hasFraction := strings.Cut(number, ".")
	zeros := strings.Repeat("0", strings.Count(fraction, "0"))
	ok := !hasFraction && (integer == "#" || integer == "0") ||
		integer == "0" && fraction != "" && strings.TrimRight(fraction, "#") == zeros
	if !ok {
		return fmt.Errorf("%w: number %q", errPattern, number)
	}
	var scale, signs int
	for _, a := range [...]string{prefix, suffix} {
		if _, err := affix(a, ModelSymbols{}, &scale, false, &signs, false); err != nil {
			return err
		}
	}
	if scale != 0 {
		return fmt.Errorf("%w: %q", errUnsupported, '%')
	}
	return nil
}

// cutExponent returns the subpattern p without the exponent right after
// its number, such as E+00, and the exponent.
func cutExponent(p string) (rest, exponent string) {
	quoted := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '\'':
			quoted = !quoted
		case !quoted && c == 'E' && i > 0 &&
			strings.IndexByte("#.0123456789", p[i-1]) >= 0:
			j := i + 1
			if j < len(p) && p[j] == '+' {
				j++
			}
			for j < len(p) && p[j] == '0' {
				j++
			}
			return p[:i] + p[j:], p[i:j]
		}
	}
	return p, ""
}

var (
	errPattern     = errors.New("invalid pattern")
	errNoNumber    = fmt.Errorf("%w: no number", errPattern)
	errUnsupported = errors.New("unsupported pattern character")
)

// compile sets the affixes, digits, grouping and scale of f by the [number pattern],
// with the symbols s in the affixes. If f is a currency format, each subpattern
// must have one currency sign, which stays. compile supports no significant
// digits, exponents, rounding increments or padding.
//
// [number pattern]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Format_Patterns
func compile(f *format, pattern string, s ModelSymbols) error {
	positive, negative, hasNegative := strings.Cut(pattern, ";")
	prefix, number, suffix, err := split(positive)
	if err != nil {
		return err
	}
	// The affixes of the positive and negative subpatterns as written.
	raw := [4]string{prefix, suffix}
	var signs int
	f.posPrefix, err = affix(prefix, s, &f.scale, f.currency, &signs, false)
	if err != nil {
		return err
	}
	f.posSuffix, err = affix(suffix, s, &f.scale, f.currency, &signs, false)
	if err != nil {
		return err
	}
	if f.currency && signs != 1 {
		return fmt.Errorf("%w: %d currency signs", errPattern, signs)
	}
	if hasNegative {
		// The negative subpattern sets only the affixes.
		prefix, _, suffix, err := split(negative)
		if err != nil {
			return err
		}
		raw[2], raw[3] = prefix, suffix
		var scale, signs int
		f.negPrefix, err = affix(prefix, s, &scale, f.currency, &signs, false)
		if err != nil {
			return err
		}
		f.negSuffix, err = affix(suffix, s, &scale, f.currency, &signs, false)
		if err != nil {
			return err
		}
		if f.currency && signs != 1 {
			return fmt.Errorf("%w: %d currency signs", errPattern, signs)
		}
	} else {
		f.negPrefix = s.MinusSign + f.posPrefix
		f.negSuffix = f.posSuffix
	}
	approx, err := approxAffixes(raw, hasNegative, s, f.currency)
	if err != nil {
		return err
	}
	if derivedApprox(f, s.ApproximatelySign, s.MinusSign) != approx {
		return fmt.Errorf("minus sign %q doesn't locate the approximately sign in %q",
			s.MinusSign, pattern)
	}

	integer, fraction, _ := strings.Cut(number, ".")
	if strings.Contains(fraction, ",") || strings.Contains(fraction, ".") {
		return fmt.Errorf("%w: separator in the fraction", errPattern)
	}
	groups := strings.Split(integer, ",")
	digits := strings.Join(groups, "")
	f.minInt = strings.Count(digits, "0")
	if digits == "" || strings.TrimLeft(digits, "#") != strings.Repeat("0", f.minInt) {
		return fmt.Errorf("%w: integer digits %q", errPattern, integer)
	}
	f.minFrac = strings.Count(fraction, "0")
	f.maxFrac = len(fraction)
	if strings.TrimRight(fraction, "#") != strings.Repeat("0", f.minFrac) {
		return fmt.Errorf("%w: fraction digits %q", errPattern, fraction)
	}
	if n := len(groups); n > 1 {
		f.primary = len(groups[n-1])
		f.secondary = f.primary
		if n > 2 {
			f.secondary = len(groups[n-2])
		}
		if f.primary == 0 || f.secondary == 0 {
			return fmt.Errorf("%w: empty group in %q", errPattern, integer)
		}
	}
	return nil
}

// approxAffixes returns the affixes of positive and negative numbers with the
// approximately sign, as ICU's PatternStringUtils::patternInfoToStringBuilder builds
// them from raw, the affixes of the subpatterns as written. Where the negative
// subpattern has a minus sign, the approximately sign replaces it for positive
// numbers and precedes it for negative ones. Otherwise it comes first, except for
// negative numbers with a subpattern of their own.
func approxAffixes(
	raw [4]string, hasNegative bool, s ModelSymbols, currency bool,
) ([4]string, error) {
	pos, neg := s, s
	pos.MinusSign = s.ApproximatelySign
	neg.MinusSign = s.ApproximatelySign + s.MinusSign
	posRaw, posSign := raw[:2], pos.MinusSign
	if hasNegative && (hasMinus(raw[2]) || hasMinus(raw[3])) {
		posRaw, posSign = raw[2:], ""
	}
	negRaw, negSign := raw[:2], neg.MinusSign
	if hasNegative {
		negRaw, negSign = raw[2:], ""
	}
	var out [4]string
	var scale, signs int
	for i, a := range [...]string{posRaw[0], posRaw[1], negRaw[0], negRaw[1]} {
		syms, sign := pos, posSign
		if i >= 2 {
			syms, sign = neg, negSign
		}
		v, err := affix(a, syms, &scale, currency, &signs, false)
		if err != nil {
			return out, err
		}
		if i%2 == 0 {
			v = sign + v
		}
		out[i] = v
	}
	return out, nil
}

// derivedApprox returns the affixes of f with the approximately sign a as package
// number derives them from the minus sign m, in Format.approxAffixes.
func derivedApprox(f *format, a, m string) [4]string {
	neg := [2]string{f.negPrefix, f.negSuffix}
	for i, s := range neg {
		if j := strings.Index(s, m); j >= 0 {
			pos := neg
			pos[i] = s[:j] + a + s[j+len(m):]
			neg[i] = s[:j] + a + s[j:]
			return [4]string{pos[0], pos[1], neg[0], neg[1]}
		}
	}
	return [4]string{a + f.posPrefix, f.posSuffix, f.negPrefix, f.negSuffix}
}

// hasMinus reports whether the affix a, as written, has a minus sign outside quotes.
func hasMinus(a string) bool {
	quoted := false
	for i := 0; i < len(a); i++ {
		switch {
		case a[i] == '\'':
			quoted = !quoted
		case !quoted && a[i] == '-':
			return true
		}
	}
	return false
}

// split returns the prefix, number and suffix of the subpattern p.
// Quotes in the affixes stay.
func split(p string) (prefix, number, suffix string, err error) {
	start, end := -1, -1
	quoted := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case strings.IndexByte("#0123456789,.", c) >= 0:
			if end >= 0 && end < i {
				return "", "", "", fmt.Errorf("%w: number split by %q",
					errPattern, p[end:i])
			}
			if start < 0 {
				start = i
			}
			end = i + 1
		case c == '@' || c == '*' || c == 'E' && i == end:
			// E is an exponent right after the number, and a letter elsewhere.
			return "", "", "", fmt.Errorf("%w: %q", errUnsupported, c)
		}
	}
	if quoted {
		return "", "", "", fmt.Errorf("%w: unterminated quote", errPattern)
	}
	if start < 0 {
		return "", "", "", errNoNumber
	}
	if strings.ContainsAny(p[start:end], "123456789") {
		return "", "", "", fmt.Errorf("%w: rounding increment", errUnsupported)
	}
	return p[:start], p[start:end], p[end:], nil
}

// affix returns the affix a with its special characters replaced by the symbols s,
// and its quotes removed. A percent sign sets scale to 2. A currency sign stays
// if currency, and adds 1 to signs. A plus sign is an error unless plus.
func affix(
	a string, s ModelSymbols, scale *int, currency bool, signs *int, plus bool,
) (string, error) {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(a); {
		r, size := utf8.DecodeRuneInString(a[i:])
		i += size
		switch {
		case r == '\'' && strings.HasPrefix(a[i:], "'"):
			// Two quotes stand for one, in quoted text too.
			b.WriteByte('\'')
			i++
		case r == '\'':
			quoted = !quoted
		case quoted && r == '¤' && currency:
			return "", fmt.Errorf("%w: quoted currency sign", errPattern)
		case quoted:
			b.WriteRune(r)
		case r == '%':
			b.WriteString(s.PercentSign)
			*scale = 2
		case r == '-':
			b.WriteString(s.MinusSign)
		case r == '+' && plus:
			b.WriteString(s.PlusSign)
		case r == '¤' && currency:
			b.WriteRune(r)
			*signs++
		case r == '+', r == '‰', r == '¤':
			return "", fmt.Errorf("%w: %q", errUnsupported, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String(), nil
}

// write writes the Go source of the keys of g to b.
func (g *generator) write(b *bytes.Buffer, pkgName string) error {
	t := newTables()
	ids := make(map[string]formatIDs, len(g.keys))
	accounting := make(map[string]int, len(g.keys))
	skeletons := make(map[string]int, len(g.keys))
	ranges := make(map[string]int, len(g.keys))
	for _, k := range slices.Sorted(maps.Keys(g.keys)) {
		n := g.keys[k]
		ids[k] = formatIDs{
			t.format(n.decimal), t.format(n.percent), t.format(n.currency),
			t.currencies(n.currencies),
		}
		accounting[k] = t.accounting(n)
		skeletons[k] = t.skeleton(&n.skeleton)
		ranges[k] = t.rangesOf(n.ranges)
	}

	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gennumber. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", g.systems.Supplemental.Version.CLDRVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	if err := writeFormats(writef, "formats", t.formats); err != nil {
		return err
	}

	writef("var currencyFormats = [...][]currencyFormat{\n")
	for _, list := range t.currencyLists {
		writef("{")
		for _, c := range list {
			writef("{%q, %d},", c.code, c.format)
		}
		writef("},\n")
	}
	writef("}\n\n")

	table, err := phash.New(slices.Collect(maps.Keys(ids)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var formatsByID = [...]formatIDs{\n")
	for j := range table.Len() {
		i := ids[table.Key(j)]
		writef("{%d, %d, %d, %d}, // %s\n",
			i.decimal, i.percent, i.currency, i.currencies, table.Key(j))
	}
	writef("}\n\n")

	// Decimal finds und itself, in its default numbering system.
	und, ok := ids["und"]
	if !ok {
		return errors.New("no data of the root locale und")
	}
	layout, err := formatLayout(t.formats[und.decimal])
	if err != nil {
		return err
	}
	writef("// root is the format of the zero Format, Decimal(locale.Root).\n")
	writef("var root = Format{f: &formats[%d], layout: %#x | %d<<rangeShift}\n\n",
		und.decimal, layout, ranges["und"])

	writef("var numberingSystems = [...]numberingSystem{\n")
	systems := g.systems.Supplemental.NumberingSystems
	for _, name := range slices.Sorted(maps.Keys(systems)) {
		zero := '0'
		if systems[name].Type == "numeric" {
			if zero, err = zeroDigit(name, g.systems); err != nil {
				return err
			}
		}
		writef("{%q, %+q},\n", name, zero)
	}
	writef("}\n\n")

	writef("// Only Accounting uses accountingFormats and accountingByID.\n\n")
	if err := writeFormats(writef, "accountingFormats", t.accountingFormats); err != nil {
		return err
	}
	writef("var accountingByID = [...]uint8{\n")
	for j := range table.Len() {
		writef("%d, // %s\n", accounting[table.Key(j)], table.Key(j))
	}
	writef("}\n\n")

	writef("// The tables below are those of skeletons only.\n\n")
	writef("var skeletonsByID = [...]uint16{\n")
	for j := range table.Len() {
		writef("%d, // %s\n", skeletons[table.Key(j)], table.Key(j))
	}
	writef("}\n\n")
	if err := t.writeSkeletons(writef); err != nil {
		return err
	}
	writef("\n")
	return t.writeRanges(writef, &table, ranges)
}

// writeFormats writes formats as the table name.
func writeFormats(writef func(string, ...any), name string, formats []format) error {
	writef("var %s = [...]format{\n", name)
	for _, f := range formats {
		writef("{\n")
		writef("posPrefix: %q, posSuffix: %q, negPrefix: %q, negSuffix: %q,\n",
			f.posPrefix, f.posSuffix, f.negPrefix, f.negSuffix)
		writef("decimal: %q, group: %q, nan: %q, infinity: %q, zero: %+q,\n",
			f.decimal, f.group, f.nan, f.infinity, f.zero)
		if f.currency {
			writef("currency: true,\n")
		}
		writef("minInt: %d, scale: %d,\n", f.minInt, f.scale)
		layout, err := formatLayout(f)
		if err != nil {
			return err
		}
		writef("layout: %#x, // %d, %d, %d, %d, %d\n", layout,
			f.minFrac, f.maxFrac, f.primary, f.secondary, f.minGrouping)
		writef("},\n")
	}
	writef("}\n\n")
	return nil
}

// formatLayout returns the layout of f, a byte per size from the lowest up.
func formatLayout(f format) (int, error) {
	sizes := []int{f.minFrac, f.maxFrac, f.primary, f.secondary, f.minGrouping}
	layout := 0
	for i, n := range sizes {
		if n < 0 || n > 0xff {
			return 0, fmt.Errorf("format sizes %v out of range", sizes)
		}
		layout |= n << (8 * i)
	}
	return layout, nil
}
