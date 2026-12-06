package main

import (
	"bytes"
	"cmp"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds numbers.json, which the package doc tells how to extract,
// and the file of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/numberingSystems.json
//
//go:embed numbers.json numberingSystems.json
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

// ModelNumbers holds the number data of a locale in its default numbering system.
type ModelNumbers struct {
	NumberingSystem       string       `json:"numberingSystem"`
	MinimumGroupingDigits string       `json:"minimumGroupingDigits"`
	Symbols               ModelSymbols `json:"symbols"`
	DecimalFormat         string       `json:"decimalFormat"`
	PercentFormat         string       `json:"percentFormat"`
	CurrencyFormat        string       `json:"currencyFormat"`
	// CurrencySpacing is nil if it is that of the root locale.
	CurrencySpacing *ModelCurrencySpacing `json:"currencySpacing"`
	// Currencies holds the pattern or separators of the currencies that have
	// their own, such as EUR in en-150, by code.
	Currencies map[string]ModelCurrencyFormat `json:"currencies"`
}

// ModelCurrencyFormat holds the pattern and separators of a currency,
// each empty if those of the locale.
type ModelCurrencyFormat struct {
	Pattern string `json:"pattern"`
	Decimal string `json:"decimal"`
	Group   string `json:"group"`
}

type ModelSymbols struct {
	Decimal     string `json:"decimal"`
	Group       string `json:"group"`
	PercentSign string `json:"percentSign"`
	MinusSign   string `json:"minusSign"`
	Infinity    string `json:"infinity"`
	NaN         string `json:"nan"`
	// CurrencyDecimal and CurrencyGroup are empty if they are Decimal and Group.
	CurrencyDecimal string `json:"currencyDecimal"`
	CurrencyGroup   string `json:"currencyGroup"`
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
	numbers, err := gen.ReadJSON[map[string]ModelNumbers](fsys, "numbers.json")
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, &systems, numbers); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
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

// currencyFormat is the index of the format of the currency with the code.
type currencyFormat struct {
	code   string
	format int
}

func write(
	b *bytes.Buffer, pkgName string,
	systems *ModelNumberingSystems, numbers map[string]ModelNumbers,
) error {
	und, ok := numbers["und"]
	if !ok {
		return errors.New("no numbers of the root locale und")
	}
	if s := und.CurrencySpacing; s == nil || s.BeforeCurrency != spacing ||
		s.AfterCurrency != spacing {
		return errors.New("unsupported currencySpacing of und")
	}
	// formats lists the formats of the locales without duplicates.
	var formats []format
	index := map[format]int{}
	id := func(f format) int {
		i, ok := index[f]
		if !ok {
			i = len(formats)
			index[f] = i
			formats = append(formats, f)
		}
		return i
	}
	// tags maps the tags of the locales to their keys in numbers.
	tags := make(map[string]string, len(numbers))
	for _, k := range slices.Sorted(maps.Keys(numbers)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		if _, ok := tags[tag.String()]; ok {
			return fmt.Errorf("locales %q and %q have the same tag", tag, k)
		}
		if k != "und" && numbers[k].CurrencySpacing != nil {
			return fmt.Errorf("%s: currencySpacing differs from und", k)
		}
		tags[tag.String()] = k
	}
	// currencyFormats lists the lists of currency formats of the locales,
	// without duplicates.
	currencyFormats := [][]currencyFormat{nil}
	ids := make(map[string]formatIDs, len(numbers))
	for _, t := range slices.Sorted(maps.Keys(tags)) {
		k := tags[t]
		decimal, percent, currency, err := formatsOf(numbers[k], systems)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		cf, err := currencyFormatsOf(k, numbers, tags, systems, id)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		cf = slices.DeleteFunc(cf, func(c currencyFormat) bool {
			return c.format == id(currency)
		})
		i := slices.IndexFunc(currencyFormats, func(f []currencyFormat) bool {
			return slices.Equal(f, cf)
		})
		if i < 0 {
			i = len(currencyFormats)
			currencyFormats = append(currencyFormats, cf)
		}
		ids[t] = formatIDs{id(decimal), id(percent), id(currency), i}
	}
	// Package number looks up a tag and then its parents. The tags with the likely
	// region of a locale, such as en-US for en, are common but aren't in the data:
	// registering them with the formats they inherit saves the lookups of their parents.
	likely := make(map[string]formatIDs)
	for k := range ids {
		if tag, ok := likelyRegion(locale.MustParse(k)); ok {
			if _, ok := ids[tag.String()]; !ok {
				likely[tag.String()] = inherited(tag, ids)
			}
		}
	}
	maps.Copy(ids, likely)

	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gennumber. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", systems.Supplemental.Version.CLDRVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	writef("var formats = [...]format{\n")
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
		// The layout of package number holds a byte each from the lowest.
		sizes := []int{f.minFrac, f.maxFrac, f.primary, f.secondary, f.minGrouping}
		layout := 0
		for i, n := range sizes {
			if n < 0 || n > 0xff {
				return fmt.Errorf("format sizes %v out of range", sizes)
			}
			layout |= n << (8 * i)
		}
		writef("layout: %#x, // %d, %d, %d, %d, %d\n", layout,
			f.minFrac, f.maxFrac, f.primary, f.secondary, f.minGrouping)
		writef("},\n")
	}
	writef("}\n\n")

	writef("var currencyFormats = [...][]currencyFormat{\n")
	for _, list := range currencyFormats {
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

// inherited returns the formats of the nearest parent of tag in ids.
func inherited(tag locale.Tag, ids map[string]formatIDs) formatIDs {
	for {
		tag = tag.Parent()
		if f, ok := ids[tag.String()]; ok {
			return f
		}
	}
}

// formatsOf returns the decimal, percent and currency formats of n.
func formatsOf(
	n ModelNumbers, systems *ModelNumberingSystems,
) (decimal, percent, currency format, err error) {
	s := n.Symbols
	decimal, err = formatOf(n, systems, "decimal", n.DecimalFormat, s.Decimal, s.Group)
	if err != nil {
		return format{}, format{}, format{}, err
	}
	percent, err = formatOf(n, systems, "percent", n.PercentFormat, s.Decimal, s.Group)
	if err != nil {
		return format{}, format{}, format{}, err
	}
	currency, err = formatOf(n, systems, "currency", n.CurrencyFormat,
		cmp.Or(s.CurrencyDecimal, s.Decimal), cmp.Or(s.CurrencyGroup, s.Group))
	if err != nil {
		return format{}, format{}, format{}, err
	}
	return decimal, percent, currency, nil
}

// formatOf returns the format of n with the pattern of the kind name,
// such as decimal, and the separators decimal and group.
func formatOf(
	n ModelNumbers, systems *ModelNumberingSystems, name, pattern, decimal, group string,
) (format, error) {
	zero, err := zeroDigit(n.NumberingSystem, systems)
	if err != nil {
		return format{}, err
	}
	minGrouping, err := strconv.Atoi(n.MinimumGroupingDigits)
	if err != nil || minGrouping < 1 {
		return format{}, fmt.Errorf(
			"invalid minimumGroupingDigits %q", n.MinimumGroupingDigits)
	}
	f := format{
		decimal: decimal, group: group, nan: n.Symbols.NaN, infinity: n.Symbols.Infinity,
		zero: zero, currency: name == "currency", minGrouping: minGrouping,
	}
	if err := compile(&f, pattern, n.Symbols); err != nil {
		return format{}, fmt.Errorf("%s format %q: %w", name, pattern, err)
	}
	return f, nil
}

// currencyFormatsOf returns the formats of the currencies that have their own
// in the locale k, sorted by code, with the indexes that id returns.
// As in ICU, a currency takes its pattern and separators from the locale that
// sets them, k or a parent, and those that locale doesn't set from its currency format.
// The other symbols come from k.
func currencyFormatsOf(
	k string, numbers map[string]ModelNumbers, tags map[string]string,
	systems *ModelNumberingSystems, id func(format) int,
) ([]currencyFormat, error) {
	var formats []currencyFormat
	for _, code := range slices.Sorted(maps.Keys(numbers[k].Currencies)) {
		// own is the locale that sets the format of the currency.
		own := k
		for own != "und" {
			p := locale.MustParse(own).Parent()
			for tags[p.String()] == "" {
				p = p.Parent()
			}
			parent := tags[p.String()]
			if numbers[parent].Currencies[code] != numbers[own].Currencies[code] {
				break
			}
			own = parent
		}
		n, c := numbers[own], numbers[own].Currencies[code]
		f, err := formatOf(numbers[k], systems, "currency",
			cmp.Or(c.Pattern, n.CurrencyFormat),
			cmp.Or(c.Decimal, n.Symbols.CurrencyDecimal, n.Symbols.Decimal),
			cmp.Or(c.Group, n.Symbols.CurrencyGroup, n.Symbols.Group))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", code, err)
		}
		formats = append(formats, currencyFormat{code, id(f)})
	}
	return formats, nil
}

// zeroDigit returns the digit zero of the numbering system name,
// whose digits must be 10 consecutive code points.
func zeroDigit(name string, systems *ModelNumberingSystems) (rune, error) {
	system, ok := systems.Supplemental.NumberingSystems[name]
	if !ok || system.Type != "numeric" {
		return 0, fmt.Errorf("no numeric numbering system %q", name)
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
	return zero, nil
}

var (
	errPattern     = errors.New("invalid pattern")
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
	var signs int
	if f.posPrefix, err = affix(prefix, s, &f.scale, f.currency, &signs); err != nil {
		return err
	}
	if f.posSuffix, err = affix(suffix, s, &f.scale, f.currency, &signs); err != nil {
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
		var scale, signs int
		if f.negPrefix, err = affix(prefix, s, &scale, f.currency, &signs); err != nil {
			return err
		}
		if f.negSuffix, err = affix(suffix, s, &scale, f.currency, &signs); err != nil {
			return err
		}
		if f.currency && signs != 1 {
			return fmt.Errorf("%w: %d currency signs", errPattern, signs)
		}
	} else {
		f.negPrefix = s.MinusSign + f.posPrefix
		f.negSuffix = f.posSuffix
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
		case strings.IndexByte("@E*", c) >= 0:
			return "", "", "", fmt.Errorf("%w: %q", errUnsupported, c)
		}
	}
	if quoted {
		return "", "", "", fmt.Errorf("%w: unterminated quote", errPattern)
	}
	if start < 0 {
		return "", "", "", fmt.Errorf("%w: no number", errPattern)
	}
	if strings.ContainsAny(p[start:end], "123456789") {
		return "", "", "", fmt.Errorf("%w: rounding increment", errUnsupported)
	}
	return p[:start], p[start:end], p[end:], nil
}

// affix returns the affix a with its special characters replaced by the symbols s,
// and its quotes removed. A percent sign sets scale to 2. A currency sign stays
// if currency, and adds 1 to signs.
func affix(
	a string, s ModelSymbols, scale *int, currency bool, signs *int,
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
