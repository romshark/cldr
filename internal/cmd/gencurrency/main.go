package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds currencies.json and names.json, which the package doc tells how
// to extract, and the files of CLDR:
//
// https://github.com/unicode-org/cldr/blob/main/common/validity/currency.xml
// https://github.com/unicode-org/cldr/blob/main/common/validity/region.xml
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/currencyData.json
//
//go:embed currency.xml region.xml currencyData.json currencies.json names.json
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelCurrencyData struct {
	Supplemental struct {
		Version      ModelVersion `json:"version"`
		CurrencyData struct {
			Fractions map[string]ModelFraction `json:"fractions"`
			Regions   map[string][]ModelUse    `json:"region"`
		} `json:"currencyData"`
	} `json:"supplemental"`
}

// ModelUse holds a currency of a region by code, with its attributes, such as
// _from. They are a map, so that gencurrency can reject those it doesn't know.
type ModelUse map[string]map[string]string

// ModelFraction holds the fraction digits of a currency and its rounding increment
// in units of the last digit, 0 for none, and those for cash, empty if the same.
type ModelFraction struct {
	Digits       string `json:"_digits"`
	Rounding     string `json:"_rounding"`
	CashDigits   string `json:"_cashDigits,omitempty"`
	CashRounding string `json:"_cashRounding,omitempty"`
}

// ModelCurrencies holds the symbols of each locale that differ from those
// of its parent by truncation.
type ModelCurrencies struct {
	Symbols map[string]map[string]ModelSymbols `json:"symbols"`
}

// ModelSymbols holds the symbol and the narrow, formal and variant symbols
// of a currency, each nil if inherited. An empty symbol other than Symbol
// means none.
type ModelSymbols struct {
	Symbol  *string `json:"symbol"`
	Narrow  *string `json:"narrow"`
	Formal  *string `json:"formal"`
	Variant *string `json:"variant"`
}

// resolvedSymbols holds the symbols of a currency in a locale,
// inherited or not, in the order of [ModelSymbols]. An empty symbol other
// than the first means none.
type resolvedSymbols [4]string

func main() {
	fOut := flag.String("out", "currency_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "currency", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the currency data in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	validity, err := gen.ReadXML[gen.ModelValidity](fsys, "currency.xml")
	if err != nil {
		return err
	}
	regions, err := gen.ReadXML[gen.ModelValidity](fsys, "region.xml")
	if err != nil {
		return err
	}
	data, err := gen.ReadJSON[ModelCurrencyData](fsys, "currencyData.json")
	if err != nil {
		return err
	}
	currencies, err := gen.ReadJSON[ModelCurrencies](fsys, "currencies.json")
	if err != nil {
		return err
	}
	names, err := gen.ReadJSON[ModelNames](fsys, "names.json")
	if err != nil {
		return err
	}
	if v := data.Supplemental.Version; names.Version != v {
		return fmt.Errorf("names.json is of CLDR %s, currencyData.json of %s",
			names.Version.CLDRVersion, v.CLDRVersion)
	}
	var buffer bytes.Buffer
	err = write(&buffer, pkgName, &validity, &regions, &data, &currencies, names.Locales)
	if err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// code is a currency code of the validity data.
type code struct {
	code   string
	inUse  bool // Whether its status is regular.
	digits int
	// The fraction digits and the rounding increment, 0 for none, for cash.
	cashDigits, cashIncrement int
}

// localeSymbols holds the symbols of a locale that differ from those it inherits.
type localeSymbols struct {
	symbols, narrow, formal, variant []symbol
}

// list returns the list of the symbols of kind i, in the order of [ModelSymbols].
func (s *localeSymbols) list(i int) *[]symbol {
	return [...]*[]symbol{&s.symbols, &s.narrow, &s.formal, &s.variant}[i]
}

// symbolKinds names the symbols of each kind, in the order of [ModelSymbols].
var symbolKinds = [...]string{"", "narrow", "formal", "variant"}

// symbol is the symbol of the currency at index code.
type symbol struct {
	code   int
	symbol string
}

func write(
	b *bytes.Buffer, pkgName string, validity, regions *gen.ModelValidity,
	data *ModelCurrencyData, currencies *ModelCurrencies,
	ownNames map[string]map[string]map[string]string,
) error {
	codes, err := buildCodes(validity)
	if err != nil {
		return err
	}
	if err := setDigits(codes, data.Supplemental.CurrencyData.Fractions); err != nil {
		return err
	}
	symbols, err := buildSymbols(codes, currencies.Symbols)
	if err != nil {
		return err
	}
	localeNames, err := buildNames(codes, ownNames)
	if err != nil {
		return err
	}
	for k := range localeNames {
		if _, ok := symbols[k]; !ok {
			return fmt.Errorf("%s: names, but no symbols", k)
		}
	}
	uses, err := buildUses(codes, data.Supplemental.CurrencyData.Regions)
	if err != nil {
		return err
	}
	regular, err := gen.RegularRegions(*regions)
	if err != nil {
		return err
	}

	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gencurrency. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", data.Supplemental.Version.CLDRVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	writef("// The currencies in use, and XXX, which stands for none.\n")
	writef("var (\n")
	byCode := slices.SortedFunc(slices.Values(codes), func(a, b code) int {
		return strings.Compare(a.code, b.code)
	})
	en := "en"
	if _, ok := ownNames[en]; !ok {
		en = truncate(en, ownNames)
	}
	english := resolveNames(ownNames)[en]
	for _, c := range byCode {
		if c.inUse {
			i := slices.IndexFunc(codes, func(d code) bool { return d.code == c.code })
			writef("%s = Code{%d} // %s\n", c.code, i, english[c.code]["name"])
		}
	}
	writef(")\n\n")

	writef("var cashRoundings = [...]cashRounding{\n")
	for i, c := range codes {
		if c.cashDigits != c.digits || c.cashIncrement != 0 {
			writef("{%d, %d, %d}, // %s\n", i, c.cashDigits, c.cashIncrement, c.code)
		}
	}
	writef("}\n\n")

	writef("const codes = \"")
	for _, c := range codes {
		writef("%s", c.code)
	}
	writef("\"\n\n")
	writef("const digits = \"")
	for _, c := range codes {
		writef("%d", c.digits)
	}
	writef("\"\n\n")

	// locales lists the other locales with symbols or names of their own.
	var locales []string
	index := make(map[string]int)
	for _, k := range slices.Sorted(maps.Keys(symbols)) {
		s := symbols[k]
		if k != "und" && (s.symbols != nil || s.narrow != nil ||
			s.formal != nil || s.variant != nil || localeNames[k] != nil) {
			index[k] = len(locales)
			locales = append(locales, k)
		}
	}

	// The symbols are substrings of one string, as string headers would take
	// most of their size. Each is there once, and so are those inside others.
	var names strings.Builder
	text := func(s string) string {
		i := strings.Index(names.String(), s)
		if i < 0 {
			i = names.Len()
			names.WriteString(s)
		}
		if i >= 1<<16 || len(s) >= 1<<8 {
			panic("symbols too long")
		}
		return fmt.Sprintf("{%d, %d}", i, len(s))
	}
	var tables strings.Builder
	writeTable := func(format string, args ...any) {
		fmt.Fprintf(&tables, format, args...)
	}

	// The root locale, where most lookups end, has its symbols by code.
	writeRoot := func(name string, list []symbol) {
		writeTable("var %s = [len(codes) / 3]symbolText{\n", name)
		for _, s := range list {
			writeTable("%d: %s, // %q\n", s.code, text(s.symbol), s.symbol)
		}
		writeTable("}\n\n")
	}
	writeRoot("rootSymbols", symbols["und"].symbols)
	writeRoot("rootNarrowSymbols", symbols["und"].narrow)

	// nearest returns the index in locales of tag or its nearest parent there,
	// or root.
	nearest := func(tag locale.Tag) string {
		for ; tag != locale.Root; tag = tag.Parent() {
			if i, ok := index[tag.String()]; ok {
				return strconv.Itoa(i)
			}
		}
		return "root"
	}

	writeSymbols := func(name string, list func(localeSymbols) []symbol) {
		writeTable("var %s = [...]symbol{\n", name)
		for _, k := range locales {
			for _, s := range list(symbols[k]) {
				writeTable("{%d, symbolText%s}, // %q\n",
					s.code, text(s.symbol), s.symbol)
			}
		}
		writeTable("}\n\n")
	}
	writeSymbols("symbols", func(s localeSymbols) []symbol { return s.symbols })
	writeSymbols("narrowSymbols", func(s localeSymbols) []symbol { return s.narrow })

	// The formal and variant symbols are few, so they list their locales,
	// root last.
	writeAlt := func(name string, list func(localeSymbols) []symbol) {
		writeTable("var %s = [...]altSymbol{\n", name)
		for i, k := range append(locales, "und") {
			id := strconv.Itoa(i)
			if k == "und" {
				id = "root"
			}
			for _, s := range list(symbols[k]) {
				writeTable("{%s, %d, symbolText%s}, // %s %q\n",
					id, s.code, text(s.symbol), k, s.symbol)
			}
		}
		writeTable("}\n\n")
	}
	writeAlt("formalSymbols", func(s localeSymbols) []symbol { return s.formal })
	writeAlt("variantSymbols", func(s localeSymbols) []symbol { return s.variant })
	writef("const symbolNames = %q\n\n", names.String())
	writef("%s", tables.String())
	if err := writeNames(writef, locales, localeNames); err != nil {
		return err
	}

	writef("var locales = [...]localeSymbols{\n")
	var n, nn int
	for _, k := range locales {
		s := symbols[k]
		writef("{%d, %d, %d, %d, %s}, // %s\n", n, n+len(s.symbols), nn, nn+len(s.narrow),
			nearest(locale.MustParse(k).Parent()), k)
		n += len(s.symbols)
		nn += len(s.narrow)
	}
	writef("}\n\n")

	// Package currency looks up a tag and then its parents. Registering every
	// locale, and the likely region of each locale without one, such as en-US
	// for en, saves common tags the lookups of their parents.
	byID := make(map[string]string, len(symbols))
	for k := range symbols {
		byID[k] = nearest(locale.MustParse(k))
	}
	for k := range symbols {
		if tag, ok := likelyRegion(locale.MustParse(k)); ok {
			if _, ok := byID[tag.String()]; !ok {
				byID[tag.String()] = nearest(tag)
			}
		}
	}
	ids, err := phash.New(slices.Collect(maps.Keys(byID)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", ids)
	writef("var localesByID = [...]uint16{\n")
	for i := range ids.Len() {
		writef("%s, // %s\n", byID[ids.Key(i)], ids.Key(i))
	}
	writef("}\n\n")

	writef("var uses = [...]use{\n")
	for _, u := range uses {
		from, to := "noStart", "noEnd"
		if u.from != noStart {
			from = strconv.Itoa(u.from)
		}
		if u.to != noEnd {
			to = strconv.Itoa(u.to)
		}
		comment := strings.TrimSpace(u.region + " " + codes[u.code].code + " " + u.period)
		writef("{'%c'<<8 | '%c', %d, %s, %s, %t}, // %s\n", u.region[0], u.region[1],
			u.code, from, to, u.tender, comment)
	}
	writef("}\n\n")

	writef("var regularRegions = [...]uint64{\n")
	for _, w := range regular {
		if w == 0 {
			writef("0,\n")
		} else {
			writef("%#x,\n", w)
		}
	}
	writef("}\n")
	return nil
}

// likelyRegion returns tag with the region that [locale.Tag.Maximize] adds,
// such as en-US for en and zh-Hant-TW for zh-Hant. It reports false for the root
// locale, a tag with subtags other than a language and a script,
// or a tag without a likely region.
func likelyRegion(tag locale.Tag) (locale.Tag, bool) {
	base := tag.Language()
	if s := tag.Script(); s != "" {
		base += "-" + s
	}
	r := tag.Maximize().Region()
	if tag == locale.Root || r == "" || locale.MustParse(base) != tag {
		return locale.Tag{}, false
	}
	return locale.MustParse(base + "-" + r), true
}

// buildCodes returns the currency codes of v with every status:
// XXX, which package currency makes the zero code, and the others sorted.
func buildCodes(v *gen.ModelValidity) ([]code, error) {
	var codes []code
	for _, id := range v.IDs {
		if id.Type != "currency" {
			continue
		}
		for r := range strings.FieldsSeq(id.Codes) {
			expanded, err := gen.ExpandRange(r)
			if err != nil {
				return nil, err
			}
			for _, c := range expanded {
				if len(c) != 3 || strings.Trim(c, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
					return nil, fmt.Errorf("invalid currency code %q", c)
				}
				codes = append(codes, code{code: c, inUse: id.IDStatus == "regular"})
			}
		}
	}
	slices.SortFunc(codes, func(a, b code) int { return strings.Compare(a.code, b.code) })
	for i := 1; i < len(codes); i++ {
		if codes[i].code == codes[i-1].code {
			return nil, fmt.Errorf("duplicate currency code %q", codes[i].code)
		}
	}
	i := slices.IndexFunc(codes, func(c code) bool { return c.code == "XXX" })
	if i < 0 {
		return nil, errors.New("no currency code XXX")
	}
	// XXX gets a variable, as the zero Code.
	xxx := code{code: "XXX", inUse: true}
	return append([]code{xxx}, slices.Delete(codes, i, i+1)...), nil
}

var errUnsupported = errors.New("unsupported")

// setDigits sets the fraction digits of codes, and those for cash,
// from fractions, which lists those that differ from the entry DEFAULT.
func setDigits(codes []code, fractions map[string]ModelFraction) error {
	def, ok := fractions["DEFAULT"]
	if !ok {
		return errors.New("no default fractions")
	}
	known := make(map[string]bool, len(codes))
	for _, c := range codes {
		known[c.code] = true
	}
	for k, f := range fractions {
		if !known[k] && k != "DEFAULT" {
			return fmt.Errorf("fractions of unknown currency %q", k)
		}
		if f.Rounding != "0" {
			return fmt.Errorf("%w: rounding increment %q of %s",
				errUnsupported, f.Rounding, k)
		}
	}
	for i := range codes {
		f, ok := fractions[codes[i].code]
		if !ok {
			f = def
		}
		c := &codes[i]
		d, err := strconv.Atoi(f.Digits)
		if err != nil || d < 0 || d > 9 {
			return fmt.Errorf("invalid digits %q of %s", f.Digits, c.code)
		}
		c.digits = d
		c.cashDigits = d
		if f.CashDigits != "" {
			d, err := strconv.Atoi(f.CashDigits)
			if err != nil || d < 0 || d > 9 {
				return fmt.Errorf("invalid cash digits %q of %s", f.CashDigits, c.code)
			}
			c.cashDigits = d
		}
		if f.CashRounding != "" {
			// An increment of 1 would round to the digits, as none does.
			n, err := strconv.Atoi(f.CashRounding)
			if err != nil || n < 0 || n == 1 || n > 255 {
				return fmt.Errorf("invalid cash rounding %q of %s",
					f.CashRounding, c.code)
			}
			c.cashIncrement = n
		}
	}
	return nil
}

// buildSymbols returns, by tag, the symbols of each locale of own that differ
// from those it inherits through [locale.Tag.Parent]. own holds those that
// differ from the parent by truncation. The symbols of und default to the codes.
func buildSymbols(
	codes []code, own map[string]map[string]ModelSymbols,
) (map[string]localeSymbols, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no symbols of the root locale und")
	}
	index := make(map[string]int, len(codes))
	for i, c := range codes {
		index[c.code] = i
	}
	for l, symbols := range own {
		for c := range symbols {
			if _, ok := index[c]; !ok {
				return nil, fmt.Errorf("%s: symbols of unknown currency %q", l, c)
			}
		}
	}
	resolved := resolve(codes, own)

	tags := make(map[string]string, len(own))
	for _, l := range slices.Sorted(maps.Keys(own)) {
		tag, err := locale.Parse(l)
		if err != nil {
			return nil, err
		}
		if k, ok := tags[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", k, l)
		}
		tags[tag.String()] = l
	}

	byTag := make(map[string]localeSymbols)
	for k, l := range tags {
		tag := locale.MustParse(k)
		inherited := make([]resolvedSymbols, len(codes))
		for i, c := range codes {
			inherited[i][0] = c.code
		}
		var parent string
		if tag != locale.Root {
			p := tag.Parent()
			for tags[p.String()] == "" {
				p = p.Parent()
			}
			parent = tags[p.String()]
			inherited = resolved[parent]
		}
		var s localeSymbols
		for i, r := range resolved[l] {
			for j, v := range r {
				switch {
				case v == inherited[i][j]:
				case v == "" && j > 0:
					return nil, fmt.Errorf("%s: no %s symbol of %s, which %s has",
						l, symbolKinds[j], codes[i].code, parent)
				default:
					*s.list(j) = append(*s.list(j), symbol{i, v})
				}
			}
		}
		byTag[k] = s
	}
	return byTag, nil
}

// resolve returns the symbols of each locale of own, with those it inherits
// through truncation, by the indexes of codes.
func resolve(
	codes []code, own map[string]map[string]ModelSymbols,
) map[string][]resolvedSymbols {
	resolved := make(map[string][]resolvedSymbols, len(own))
	var symbolsOf func(l string) []resolvedSymbols
	symbolsOf = func(l string) []resolvedSymbols {
		if r, ok := resolved[l]; ok {
			return r
		}
		r := make([]resolvedSymbols, len(codes))
		if l == "und" {
			for i, c := range codes {
				r[i][0] = c.code
			}
		} else {
			copy(r, symbolsOf(truncate(l, own)))
		}
		for i, c := range codes {
			s := own[l][c.code]
			for j, v := range [...]*string{s.Symbol, s.Narrow, s.Formal, s.Variant} {
				if v != nil {
					r[i][j] = *v
				}
			}
		}
		resolved[l] = r
		return r
	}
	for l := range own {
		symbolsOf(l)
	}
	return resolved
}

// truncate returns the parent of the locale l by truncation, as the extraction
// of currencies.json and names.json does: l without its last subtags, down to
// a locale of own, or und.
func truncate[V any](l string, own map[string]V) string {
	for {
		i := strings.LastIndexByte(l, '-')
		if i < 0 {
			return "und"
		}
		l = l[:i]
		if _, ok := own[l]; ok {
			return l
		}
	}
}
