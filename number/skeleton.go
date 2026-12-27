package number

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/currencyhook"
	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/numberhook"
	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

var (
	// ErrSyntax is wrapped by the errors of [Skeleton] and [Pattern] for skeletons
	// and patterns that ICU rejects or fails to format by.
	ErrSyntax error = &numskel.Syntax
	// ErrUnsupported is wrapped by the errors of [Skeleton] and [Pattern] for
	// skeletons and patterns that they don't support, which ICU may.
	ErrUnsupported error = &numskel.Unsupported
	// ErrUnit is wrapped by the errors of [Skeleton] for skeletons that name a unit.
	ErrUnit = errors.New("names a unit")
)

var (
	errUsage = &errs.Wrap{
		Msg: "unsupported: usage without a unit", Err: &numskel.Unsupported,
	}
	errRounding = &errs.Wrap{
		Msg: "unsupported: rounding-mode-unnecessary", Err: &numskel.Unsupported,
	}
	errCurrency = &errs.Wrap{
		Msg: "unsupported: unknown currency", Err: &numskel.Unsupported,
	}
	errScale = &errs.Wrap{
		Msg: "unsupported: scale of more than 34 digits", Err: &numskel.Unsupported,
	}
	errScalePower = &errs.Wrap{
		Msg: "unsupported: scale with a power of 10 over 999 or under -999",
		Err: &numskel.Unsupported,
	}
)

// Skeleton returns the format of the locale that tag identifies by the
// [number skeleton] s, as ICU's NumberFormatter formats it:
//
//	en := locale.MustParse("en")
//	f, _ := number.Skeleton(en, "compact-short")
//	s, _ := f.Format(1234567) // 1.2M
//	f, _ = number.Skeleton(en, "currency/EUR sign-accounting")
//	s, _ = f.Format(-5) // (€5.00)
//
// For a skeleton that names its unit, Skeleton returns the format of the numbers
// alone, with an error that wraps [ErrUnit], and leaves the unit to
// [github.com/romshark/cldr/unit.Skeleton]. Units of measure name theirs, with or
// without a usage, and so do currencies with unit-width-full-name, and percent and
// permille with unit-width-full-name or in compact notation.
//
// Skeleton doesn't support rounding-mode-unnecessary, currencies that
// [currency.Parse] rejects, a usage without a unit of measure, or a scale with
// a power of 10 over 999 or under -999, such as scale/1E1000.
// [Format.WithFractionDigits] and [Format.WithGrouping] don't change its formats.
//
// [number skeleton]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
func Skeleton(tag locale.Tag, s string) (Format, error) {
	sk, err := numskel.Parse(s)
	if err == nil {
		var f Format
		if f, err = newSkeleton(tag, &sk); err == nil {
			return f, nil
		}
		if errors.Is(err, ErrUnit) {
			return f, SkeletonError{s, err}
		}
	}
	return Format{}, SkeletonError{s, err}
}

// ValidateSkeleton returns the error of [Skeleton] for s, unless it wraps
// [ErrUnit], without making a format. The error doesn't depend on the locale.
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
//	if err := number.SkeletonValidityError(s); !err.IsZero() {
//		fmt.Println(err) // number: skeleton "currency/EU": invalid skeleton
//	}
//
// Don't return it as an error without checking [SkeletonError.IsZero],
// since its zero value isn't nil:
//
//	func check(s string) error {
//		return number.SkeletonValidityError(s) // Wrong: never nil, even if s is valid.
//	}
func SkeletonValidityError(s string) SkeletonError {
	sk, err := numskel.Parse(s)
	if err == nil {
		_, err = validate(&sk)
	}
	if err == nil && sk.Scale != "" {
		_, err = parseScale(sk.Scale)
	}
	if err != nil {
		return SkeletonError{s, err}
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
		return "number: valid skeleton"
	}
	return fmt.Sprintf("number: skeleton %q: %v", e.input, e.err)
}

// Unwrap returns the reason of e, which is or wraps [ErrSyntax], [ErrUnsupported]
// or, from [Skeleton], [ErrUnit]. Unlike errors.Is(e, ErrUnsupported),
// errors.Is(e.Unwrap(), ErrUnsupported) doesn't allocate.
func (e SkeletonError) Unwrap() error { return e.err }

// skeletonAppender is [*skeletonFormat]. An interface, unlike a pointer, keeps the
// code and types of skeletons out of programs that call neither [Skeleton] nor
// [Scientific], and unlike a method value, it doesn't allocate.
type skeletonAppender interface {
	append(f Format, dst []byte, neg bool, d decimal, special string, s *side) (
		[]byte, plural.Operands,
	)
}

// skeletonPair allocates a format by a skeleton with its [skeletonFormat] at once.
type skeletonPair struct {
	f format
	x skeletonFormat
}

// skeletonFormat holds the settings of a skeleton that [format] lacks.
type skeletonFormat struct {
	notation numskel.Notation
	// compactPatterns indexes compactAffixes by power of 10 and plural form.
	compactPatterns [maxMagnitude][numPluralForms]int16
	compactAffixes  []affixes
	multipliers     [maxMagnitude]int8
	largest         int
	cardinal        func(plural.Operands) string
	// names holds the currency names by plural form for ¤¤¤ of [Pattern], or nil.
	names        *[pluralOther + 1]string
	minExponent  int
	exponentSign numskel.SignDisplay
	// interval is the period of the exponents of [Pattern], such as 3 for ##0.##E0,
	// and requireMinInt tells whether every mantissa has that many integer digits,
	// as in 00.###E0.
	interval      int
	requireMinInt bool

	precision numskel.Precision
	// layoutPrecision tells whether the fraction digits of [Format.WithFractionDigits]
	// replace precision, as in formats by [Scientific].
	layoutPrecision bool
	mode            numskel.RoundingMode
	// minInt and maxInt bound the integer digits, maxInt unless -1.
	minInt, maxInt int
	// scale is the power of 10 that multiplies numbers, and multiplier
	// the number that then multiplies them, if not nil.
	scale      int
	multiplier *quantity
	primary    int
	secondary  int
	minGroup   int
	sign       numskel.SignDisplay
	alwaysDot  bool
	affixes    affixes
	plus       string
	minus      string
	exp        string
	// padWidth is the code points to which pad fills numbers with their affixes
	// at padPos, as in *x#,##0.
	padWidth int
	pad      rune
	padPos   padPosition
}

// padPosition is where padding goes, as UNumberFormatPadPosition.
type padPosition uint8

const (
	padBeforePrefix padPosition = iota
	padAfterPrefix
	padBeforeSuffix
	padAfterSuffix
)

// maxMagnitude bounds the powers of 10 of compact patterns, as in ICU.
const maxMagnitude = 20

// The plural forms of compact patterns: the plural categories, then explicit 0 and 1.
const (
	pluralOther    = 5
	pluralZero     = 6
	pluralOne      = 7
	numPluralForms = 8
)

// Compact patterns that aren't in compactAffixes.
const (
	noPattern       = -1 // None, as for a plural form that takes the pattern of other.
	fallbackPattern = -2 // The pattern 0, which writes the number without compacting it.
)

// The sign types of affixes, as PatternSignType. A sign type plus signApprox
// indexes its affixes with the approximately sign, as in ~5.
const (
	signPos = iota
	signNeg
	signPosSign
	signApprox
)

// affixes holds the prefixes and suffixes of a pattern by sign type,
// which hold ¤ for the currency symbol. noBody tells whether the affixes
// replace the number, as the compact pattern mille in fr does.
type affixes struct {
	prefix, suffix [2 * signApprox]string
	noBody         bool
}

// validated holds what [validate] looks up for [newSkeleton].
type validated struct {
	system string // The numbering system, if any, and its digit zero.
	zero   rune
	code   currency.Code
}

// validate checks sk as [newSkeleton] does, except for [ErrUnit] and the scale,
// which [parseScale] checks.
func validate(sk *numskel.Skeleton) (v validated, err error) {
	var ok bool
	if sk.NumberingSystem != "" {
		v.system, v.zero, ok = numberingSystemNamed(sk.NumberingSystem)
		if !ok || v.zero == 0 {
			return v, ErrSyntax
		}
	}
	if sk.Usage != "" && sk.Unit != numskel.MeasureUnit {
		return v, errUsage
	}
	if sk.RoundingMode == numskel.Unnecessary {
		return v, errRounding
	}
	if sk.Unit == numskel.Currency {
		if v.code, ok = parseCurrency(sk.Currency); !ok {
			return v, errCurrency
		}
	}
	return v, nil
}

// parseCurrency is [currency.Parse] without its error.
func parseCurrency(s string) (currency.Code, bool) {
	return currencyhook.Parse.(func(string) (currency.Code, bool))(s)
}

// parseScale returns the multiplier of scale/s. ICU takes larger powers of 10,
// but then a short skeleton writes megabytes of digits.
func parseScale(s string) (quantity, error) {
	m := parseQuantity(s)
	if m.n > precisionDigits {
		return m, errScale
	}
	if p := m.magnitude(); p > maxDigits || p < -maxDigits {
		return m, errScalePower
	}
	return m, nil
}

func init() { numberhook.Skeleton = skeletonHook{} }

// skeletonHook is [numberhook.Skeleton].
type skeletonHook struct{}

func (skeletonHook) Skeleton(tag locale.Tag, sk numskel.Skeleton) (Format, error) {
	return newSkeleton(tag, &sk)
}

// newSkeleton is [Skeleton] for the parsed skeleton sk.
func newSkeleton(tag locale.Tag, sk *numskel.Skeleton) (Format, error) {
	v, err := validate(sk)
	if err != nil {
		return Format{}, err
	}
	var i int
	var zero rune
	if sk.NumberingSystem != "" {
		i, zero = lookupSystem(tag, v.system, v.zero)
	} else {
		i, zero = lookup(tag)
	}
	data := skeletons[skeletonsByID[i]]
	if zero != 0 {
		data.zero = zero
	}
	syms := &skeletonSymbols[data.symbols]

	compact := sk.Notation == numskel.CompactShort || sk.Notation == numskel.CompactLong
	isCurrency := sk.Unit == numskel.Currency
	isPercent := sk.Unit == numskel.Percent || sk.Unit == numskel.Permille
	fullName := sk.UnitWidth == numskel.WidthFullName
	// As in ICU, a percent or permille with full names or in compact notation
	// is a unit of measure, with the decimal pattern.
	isUnit := sk.Unit == numskel.MeasureUnit || isPercent && (fullName || compact)
	code := v.code

	pair := &skeletonPair{
		x: skeletonFormat{
			notation: sk.Notation, minExponent: sk.MinExponentDigits,
			exponentSign: sk.ExponentSign, precision: sk.Precision, mode: sk.RoundingMode,
			minInt: sk.MinInt, maxInt: sk.MaxInt,
			sign: sk.SignDisplay, alwaysDot: sk.DecimalAlways,
			plus: syms.plus, minus: syms.minus, exp: syms.exponential,
		},
		f: format{
			decimal: syms.decimal, group: syms.group, nan: syms.nan,
			infinity: syms.infinity, zero: data.zero, currency: isCurrency, minInt: 1,
		},
	}
	x, ff := &pair.x, &pair.f
	ff.x = x

	var pattern string
	if isCurrency {
		ff.decimal, ff.group = syms.currencyDecimal, syms.currencyGroup
		for _, c := range currencyPatterns[data.currencies] {
			if c.code == code.String() {
				pattern = skeletonPatterns[c.pattern]
				ff.decimal, ff.group = c.decimal, c.group
			}
		}
	}
	if pattern == "" {
		style := 0
		switch {
		case isUnit:
		case isPercent:
			style = 1
		case !isCurrency || fullName:
		case sk.SignDisplay.Accounting():
			style = 3
		default:
			style = 2
		}
		pattern = skeletonPatterns[data.patterns[style]]
	}
	raw := parsePattern(pattern)
	x.affixes = raw.affixes(syms, sk.Unit == numskel.Permille)
	if fullName && isCurrency {
		// A unit pattern places the name of the currency instead.
		x.affixes = dropCurrency(x.affixes)
	}

	switch sk.Grouping {
	case numskel.GroupDefault, numskel.GroupAuto,
		numskel.GroupMin2, numskel.GroupOnAligned:
		x.primary, x.secondary = raw.primary, raw.secondary
		x.minGroup = int(data.minGrouping)
		if sk.Grouping == numskel.GroupMin2 ||
			sk.Grouping == numskel.GroupDefault && compact {
			x.minGroup = max(2, x.minGroup)
		}
		if sk.Grouping == numskel.GroupOnAligned {
			x.minGroup = 1
			if x.primary == 0 {
				x.primary, x.secondary = 3, 3
			}
		}
	case numskel.GroupThousands:
		x.primary, x.secondary, x.minGroup = 3, 3, 1
	}

	if sk.Scale != "" {
		m, err := parseScale(sk.Scale)
		if err != nil {
			return Format{}, err
		}
		if m.n == 1 && m.digits[0] == '1' && !m.neg {
			x.scale = m.point - 1
		} else {
			x.multiplier = &m
		}
	}

	if p := &x.precision; p.Type == numskel.DefaultPrecision {
		switch {
		case compact:
			*p = numskel.CompactPrecision
		case isCurrency:
			p.Type = numskel.CurrencyStandard
		default:
			*p = numskel.Precision{Type: numskel.Fraction, MaxFrac: 6}
		}
	}
	switch p := &x.precision; p.Type {
	case numskel.CurrencyStandard, numskel.CurrencyCash:
		// Without a currency, ICU takes XXX, which has 2 digits.
		digits, increment := 2, 0
		if isCurrency {
			digits = code.Digits()
			if p.Type == numskel.CurrencyCash {
				digits, increment = code.CashRounding()
			}
		}
		hide := p.HideIfWhole
		*p = numskel.Precision{Type: numskel.Fraction, MinFrac: digits, MaxFrac: digits}
		if increment > 1 {
			// ICU takes the increment as a double, without trailing zeros:
			// 0.50 shows 1 fraction digit.
			for increment%10 == 0 {
				increment /= 10
				digits--
			}
			*p = numskel.Precision{
				Type: numskel.Increment, IncrementMantissa: uint64(increment),
				IncrementMagnitude: -digits,
			}
		}
		p.HideIfWhole = hide
	}

	if compact {
		style := 0
		switch {
		case isCurrency && !fullName:
			style = 2
		case sk.Notation == numskel.CompactLong:
			style = 1
		}
		x.setCompact(int(data.compact[style]), syms)
		x.cardinal, _ = plural.LocaleFuncs(tag)
	}

	f := Format{f: ff, layout: ff.layout | localeLayout(i, 0)}
	if isCurrency {
		switch sk.UnitWidth {
		case numskel.WidthNarrow:
			f.symbol = code.NarrowSymbol(tag)
		case numskel.WidthISOCode:
			f.symbol = code.String()
		case numskel.WidthFormal:
			f.symbol = code.FormalSymbol(tag)
		case numskel.WidthVariant:
			f.symbol = code.VariantSymbol(tag)
		case numskel.WidthHidden:
		default:
			f.symbol = code.Symbol(tag)
		}
	}
	if sk.NamesUnit() {
		return f, ErrUnit
	}
	return f, nil
}

func dropCurrency(a affixes) affixes {
	for i := range a.prefix {
		a.prefix[i] = strings.ReplaceAll(a.prefix[i], "¤", "")
		a.suffix[i] = strings.ReplaceAll(a.suffix[i], "¤", "")
	}
	return a
}

// scientificFormats holds the formats of [Scientific] by index in [skeletons],
// made on first use so that Scientific doesn't allocate.
var scientificFormats [len(skeletons)]atomic.Pointer[format]

// patternPrecision, as the most fraction digits of a format by [Scientific],
// stands for the precision of its pattern until [Format.WithFractionDigits].
const patternPrecision = math.MaxUint8

// newScientific returns the scientific format of data, with the precision that
// ICU's NumberPropertyMapper gives its pattern, which gennumber has checked.
func newScientific(data *skeletonData) *format {
	syms := &skeletonSymbols[data.symbols]
	p := skeletonPatterns[data.patterns[4]]
	raw := parsePattern(p)
	// The number of [#E0] is #E0, since it ends at its last digit.
	_, number, _ := splitPattern(p)
	mantissa, exponent, hasExponent := strings.Cut(number, "E")
	_, fraction, _ := strings.Cut(mantissa, ".")
	minFrac := strings.Count(fraction, "0")
	pair := &skeletonPair{x: skeletonFormat{
		layoutPrecision: true, mode: numskel.HalfEven, minInt: 1, maxInt: -1,
		primary: raw.primary, secondary: raw.secondary, minGroup: int(data.minGrouping),
		affixes: raw.affixes(syms, false),
		plus:    syms.plus, minus: syms.minus, exp: syms.exponential,
	}}
	x := &pair.x
	switch {
	case !hasExponent:
		// # of lo writes integers.
		x.precision = numskel.Precision{
			Type: numskel.Fraction, MinFrac: minFrac, MaxFrac: len(fraction),
		}
	case mantissa == "#":
		x.precision = numskel.Precision{Type: numskel.Unlimited}
	default:
		x.precision = numskel.Precision{
			Type: numskel.Significant, MinSig: 1 + minFrac, MaxSig: 1 + len(fraction),
		}
	}
	if hasExponent {
		x.notation = numskel.Scientific
		if e, ok := strings.CutPrefix(exponent, "+"); ok {
			x.exponentSign, exponent = numskel.SignAlways, e
		}
		x.minExponent = len(exponent)
	}
	pair.f = format{
		decimal: syms.decimal, group: syms.group, nan: syms.nan, infinity: syms.infinity,
		zero: data.zero, minInt: 1, x: x,
		layout: newLayout(0, patternPrecision, 0, 0, 0),
	}
	return &pair.f
}

// setCompact takes the compact patterns of x from [compactSets].
func (x *skeletonFormat) setCompact(set int, syms *symbols) {
	for i := range x.compactPatterns {
		for j := range x.compactPatterns[i] {
			x.compactPatterns[i][j] = noPattern
		}
	}
	entries := compactEntries[compactSets[set]:compactSets[set+1]]
	// The patterns of the set, each once, in the order of compactAffixes.
	keys := make([]uint16, 0, 64)
	for _, e := range entries {
		if compactPatterns[e.pattern].String() != "0" &&
			!slices.Contains(keys, e.pattern) {
			keys = append(keys, e.pattern)
		}
	}
	x.compactAffixes = make([]affixes, len(keys))
	for i, k := range keys {
		raw := parsePattern(compactPatterns[k].String())
		x.compactAffixes[i] = raw.affixes(syms, false)
	}
	for _, e := range entries {
		p := compactPatterns[e.pattern].String()
		mag := int(e.magnitude)
		x.largest = max(x.largest, mag)
		if p == "0" {
			x.compactPatterns[mag][e.plural] = fallbackPattern
			continue
		}
		x.compactPatterns[mag][e.plural] = int16(slices.Index(keys, e.pattern))
		if zeros := countZeros(p); zeros > 0 && x.multipliers[mag] == 0 {
			x.multipliers[mag] = int8(zeros - mag - 1)
		}
	}
}

// countZeros counts the first run of zeros in p, as ICU does.
func countZeros(p string) int {
	n := 0
	for i := 0; i < len(p); i++ {
		if p[i] == '0' {
			n++
		} else if n > 0 {
			break
		}
	}
	return n
}

// rawPattern holds the affixes of a number pattern as written,
// and its grouping sizes.
type rawPattern struct {
	pos, neg                [2]string // The prefix and suffix.
	hasNeg, noBody          bool
	posHasPlus, negHasMinus bool
	primary, secondary      int
}

// parsePattern parses the pattern p, which gennumber has checked.
func parsePattern(p string) rawPattern {
	var r rawPattern
	positive, negative, hasNeg := cutUnquoted(p, ';')
	var number string
	r.pos[0], number, r.pos[1] = splitPattern(positive)
	r.noBody = number == ""
	r.posHasPlus = hasToken(r.pos[0], '+') || hasToken(r.pos[1], '+')
	if hasNeg && negative != "" {
		r.hasNeg = true
		r.neg[0], _, r.neg[1] = splitPattern(negative)
		r.negHasMinus = hasToken(r.neg[0], '-') || hasToken(r.neg[1], '-')
	}
	integer, _, _ := strings.Cut(number, ".")
	if i := strings.LastIndexByte(integer, ','); i >= 0 {
		r.primary, r.secondary = len(integer)-i-1, len(integer)-i-1
		if j := strings.LastIndexByte(integer[:i], ','); j >= 0 {
			r.secondary = i - j - 1
		}
	}
	return r
}

// cutUnquoted is [strings.Cut] for the first c outside quotes.
func cutUnquoted(s string, c byte) (before, after string, found bool) {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			quoted = !quoted
		case c:
			if !quoted {
				return s[:i], s[i+1:], true
			}
		}
	}
	return s, "", false
}

func splitPattern(p string) (prefix, number, suffix string) {
	start, end := -1, -1
	quoted := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\'':
			quoted = !quoted
		case quoted:
		case c == '#' || '0' <= c && c <= '9' || c == ',' || c == '.' || c == '@':
			if start < 0 {
				start = i
			}
			end = i + 1
		}
	}
	if start < 0 {
		return p, "", ""
	}
	return p[:start], p[start:end], p[end:]
}

// hasToken reports whether c occurs unquoted in the affix a.
func hasToken(a string, c byte) bool {
	quoted := false
	for i := 0; i < len(a); i++ {
		switch {
		case a[i] == '\'':
			quoted = !quoted
		case !quoted && a[i] == c:
			return true
		}
	}
	return false
}

// affixes returns the affixes of r for each sign type, with and without the
// approximately sign, as patternInfoToStringBuilder builds them.
func (r *rawPattern) affixes(s *symbols, perMille bool) affixes {
	a := affixes{noBody: r.noBody}
	var prefixes, suffixes affixMemo
	for t := range len(a.prefix) {
		sign, approx := t%signApprox, t >= signApprox
		plusReplaces := sign == signPosSign && !r.posHasPlus
		useNeg := r.hasNeg &&
			(sign == signNeg || r.negHasMinus && (plusReplaces || approx))
		raw := r.pos
		if useNeg {
			raw = r.neg
		}
		// What - becomes, as in ICU's signSymbols, with ~ for the approximately sign.
		minus := "-"
		switch {
		case approx && plusReplaces:
			minus = "~+"
		case approx && sign == signNeg:
			minus = "~-"
		case approx:
			minus = "~"
		case plusReplaces:
			minus = "+"
		}
		prefix := prefixes.unescape(raw[0], s, minus, perMille)
		if !useNeg && (sign == signNeg || plusReplaces || approx) {
			// As a - before the prefix would.
			prefix = unescape("-", s, minus, perMille) + prefix
		}
		a.prefix[t] = prefix
		a.suffix[t] = suffixes.unescape(raw[1], s, minus, perMille)
	}
	return a
}

// affixMemo unescapes the prefixes or suffixes of the sign types of a pattern,
// which share them, each once unless it holds -, which depends on the sign type.
type affixMemo struct{ raw, unescaped string }

func (m *affixMemo) unescape(raw string, s *symbols, minus string, perMille bool) string {
	if raw != m.raw || strings.Contains(raw, "-") {
		m.raw, m.unescaped = raw, unescape(raw, s, minus, perMille)
	}
	return m.unescaped
}

// unescape replaces the special characters of the affix a, except ¤, with the
// symbols s, as AffixUtils::unescape. As in ICU, - becomes minus, such as ~-,
// whose signs become symbols unless quoted, and % becomes ‰ if perMille, even quoted.
func unescape(a string, s *symbols, minus string, perMille bool) string {
	// Affixes that are a single symbol, as most are, take it without allocating.
	switch a {
	case "-":
		switch minus {
		case "-":
			return s.minus
		case "+":
			return s.plus
		case "~":
			return s.approx
		case "~-":
			return s.approxMinus
		case "~+":
			return s.approxPlus
		}
	case "%":
		if perMille {
			return s.perMille
		}
		return s.percent
	case "‰":
		return s.perMille
	}
	if !strings.ContainsAny(a, "'-+~%‰") && !strings.Contains(a, "¤¤") {
		return a
	}
	var buf [64]byte
	b := buf[:0]
	quoted := false
	for i := 0; i < len(a); {
		r, size := utf8.DecodeRuneInString(a[i:])
		i += size
		switch {
		case r == '\'' && i < len(a) && a[i] == '\'':
			b = append(b, '\'')
			i++
		case r == '\'':
			quoted = !quoted
		case r == '-' && quoted:
			b = append(b, minus...)
		case r == '%' && perMille && quoted:
			b = append(b, "‰"...)
		case quoted:
			b = utf8.AppendRune(b, r)
		case r == '-':
			for _, c := range minus {
				b = append(b, sign(s, c)...)
			}
		case r == '+', r == '~':
			b = append(b, sign(s, r)...)
		case r == '%' && !perMille:
			b = append(b, s.percent...)
		case r == '%', r == '‰':
			b = append(b, s.perMille...)
		case r == '¤':
			for i < len(a) && strings.HasPrefix(a[i:], "¤") {
				i += len("¤")
			}
			b = append(b, "¤"...)
		default:
			b = utf8.AppendRune(b, r)
		}
	}
	// Many affixes come out as they were, as ¤- does where the minus sign is -.
	if string(b) == a {
		return a
	}
	return string(b)
}

// sign returns the symbol of c, which is -, + or ~.
func sign(s *symbols, c rune) string {
	switch c {
	case '+':
		return s.plus
	case '~':
		return s.approx
	}
	return s.minus
}

// signType returns the sign type of a number, as resolveSignDisplay.
func signType(display numskel.SignDisplay, neg, zero bool) int {
	switch display {
	case numskel.SignAuto, numskel.SignAccounting:
		if neg {
			return signNeg
		}
	case numskel.SignAlways, numskel.SignAccountingAlways:
		if neg {
			return signNeg
		}
		return signPosSign
	case numskel.SignExceptZero, numskel.SignAccountingExceptZero:
		switch {
		case zero:
		case neg:
			return signNeg
		default:
			return signPosSign
		}
	case numskel.SignNegative, numskel.SignAccountingNegative:
		if neg && !zero {
			return signNeg
		}
	}
	return signPos
}

// skeletonBuffer is what [appendSkeleton] pools.
type skeletonBuffer struct {
	b []byte
	s side
}

var skeletonBuffers = sync.Pool{New: func() any { return new(skeletonBuffer) }}

// appendSkeleton calls x.append with a pooled buffer and side, since passing dst
// or s through an interface would move them to the heap.
func appendSkeleton(
	x skeletonAppender, f Format, dst []byte, neg bool,
	d decimal, special string, s *side,
) ([]byte, plural.Operands) {
	b := skeletonBuffers.Get().(*skeletonBuffer)
	var o plural.Operands
	var bs *side
	if s != nil {
		bs = &b.s
	}
	b.b, o = x.append(f, b.b[:0], neg, d, special, bs)
	dst = append(dst, b.b...)
	if s != nil {
		*s = b.s
	}
	skeletonBuffers.Put(b)
	return dst, o
}

// append is [Format.append] for a skeleton. It writes special,
// the symbol of NaN or infinity, instead of d if not empty.
func (x *skeletonFormat) append(
	f Format, dst []byte, neg bool, d decimal, special string, s *side,
) ([]byte, plural.Operands) {
	var q quantity
	q.neg = neg
	a := &x.affixes
	p := &x.precision
	if x.layoutPrecision {
		if maxF := f.layout.maxFrac(); maxF != patternPrecision {
			lp := numskel.Precision{
				Type: numskel.Fraction, MinFrac: f.layout.minFrac(), MaxFrac: maxF,
			}
			p = &lp
		}
	}
	if special == "" {
		q.set(&d)
		q.shift(x.scale)
		if x.multiplier != nil {
			q.multiply(x.multiplier)
		}
		switch x.notation {
		case numskel.CompactShort, numskel.CompactLong:
			mag, mult := 0, 0
			if q.n == 0 {
				x.round(&q, p)
			} else {
				mult = x.chooseMultiplier(&q, p, x.compactMultiplier)
				if q.n > 0 {
					mag = q.point - 1
				}
				mag -= mult
			}
			if i := x.compactPattern(mag, &q); i >= 0 {
				a = &x.compactAffixes[i]
			}
			q.exponent = -mult
		case numskel.Scientific, numskel.Engineering:
			switch {
			case q.n == 0 && x.requireMinInt && p.Type == numskel.Significant:
				// As ICU writes 00.000E0 for 0 by the pattern 00.000E0.
				q.minFrac = max(p.MinSig-x.interval, 0)
			case q.n == 0:
				x.round(&q, p)
			default:
				q.exponent = -x.chooseMultiplier(&q, p, x.scientificMultiplier)
			}
		default:
			x.round(&q, p)
		}
	}
	t := signType(x.sign, q.neg, q.n == 0 && special == "" || special == f.f.nan)

	if special == "" {
		q.minInt = max(q.minInt, x.minInt)
		if x.maxInt >= 0 {
			q.truncate(x.maxInt)
		}
	}
	width := max(q.point, q.minInt)
	if q.n == 0 {
		width = q.minInt
	}
	v := max(q.n-q.point, q.minFrac, 0)
	dot := v > 0 || x.alwaysDot
	if x.names != nil {
		// As in ICU, NaN and the infinities take the name in other.
		form := pluralOther
		if special == "" {
			form = pluralForm(x.cardinal(q.operands(v)))
		}
		f.symbol = x.names[form]
	}
	firstDigit := special == "" && !a.noBody && (width > 0 || !dot)
	lastDigit := special == "" && !a.noBody && (v > 0 || !dot ||
		x.notation == numskel.Scientific || x.notation == numskel.Engineering)

	prefix, suffix := a.prefix[t], a.suffix[t]
	switch {
	case s != nil:
		*s = side{
			prefix: prefix, suffix: suffix, symbol: f.symbol,
			approxPrefix: a.prefix[t+signApprox], approxSuffix: a.suffix[t+signApprox],
			hasApprox: true, neg: q.neg, first: firstDigit, last: lastDigit,
			exponent: special == "" &&
				(x.notation == numskel.Scientific || x.notation == numskel.Engineering),
		}
		prefix, suffix = "", ""
	case x.padWidth > 0:
		b := body{q: &q, width: width, v: v, dot: dot, special: special, none: a.noBody}
		dst = x.appendPadded(f, dst, prefix, suffix, firstDigit, lastDigit, &b)
		return dst, q.operands(v)
	}
	dst = f.appendAffix(dst, prefix, true, firstDigit)
	switch {
	case special != "":
		// q is 0, and so are its operands.
		dst = append(dst, special...)
	case !a.noBody:
		dst = x.appendDigits(f, dst, &q, width, v, dot)
	}
	return f.appendAffix(dst, suffix, false, lastDigit), q.operands(v)
}

// body is the number between the affixes, as [skeletonFormat.appendDigits] writes it.
type body struct {
	q        *quantity
	width, v int
	dot      bool
	special  string // Written instead of q.
	none     bool   // Nothing is written.
}

// appendPadded appends the affixes and b padded to the width of the pattern.
func (x *skeletonFormat) appendPadded(
	f Format, dst []byte, prefix, suffix string, firstDigit, lastDigit bool, b *body,
) []byte {
	// As ICU, which counts the affixes without currency spacing.
	start := len(dst)
	dst = x.appendBody(f, dst, b)
	pad := x.padWidth - runeCount(dst[start:]) -
		f.affixRunes(prefix) - f.affixRunes(suffix)
	dst = dst[:start]
	// Currency spacing looks at the padding next to the affixes.
	switch padDigit := unicode.IsDigit(x.pad); {
	case pad > 0 && x.padPos == padAfterPrefix:
		firstDigit = padDigit
	case pad > 0 && x.padPos == padBeforeSuffix:
		lastDigit = padDigit
	}
	dst = x.appendPad(dst, pad, padBeforePrefix)
	dst = f.appendAffix(dst, prefix, true, firstDigit)
	dst = x.appendPad(dst, pad, padAfterPrefix)
	dst = x.appendBody(f, dst, b)
	dst = x.appendPad(dst, pad, padBeforeSuffix)
	dst = f.appendAffix(dst, suffix, false, lastDigit)
	return x.appendPad(dst, pad, padAfterSuffix)
}

// appendBody appends b.
func (x *skeletonFormat) appendBody(f Format, dst []byte, b *body) []byte {
	switch {
	case b.special != "":
		return append(dst, b.special...)
	case !b.none:
		return x.appendDigits(f, dst, b.q, b.width, b.v, b.dot)
	}
	return dst
}

// appendPad appends n pad characters if pos is the position of the padding.
func (x *skeletonFormat) appendPad(dst []byte, n int, pos padPosition) []byte {
	if x.padPos != pos {
		return dst
	}
	for range n {
		dst = utf8.AppendRune(dst, x.pad)
	}
	return dst
}

// runeCount returns the number of code points of the UTF-8 text b.
func runeCount(b []byte) int {
	n := 0
	for _, c := range b {
		if c&0xc0 != 0x80 {
			n++
		}
	}
	return n
}

// affixRunes returns the number of code points of the affix a with the currency
// symbol of f.
func (f Format) affixRunes(a string) int {
	n := utf8.RuneCountInString(a)
	if f.f.currency && strings.Contains(a, "¤") {
		n += utf8.RuneCountInString(f.symbol) - 1
	}
	return n
}

// appendDigits appends q with width integer digits, v fraction digits,
// a decimal separator if dot, and its exponent in scientific notation.
func (x *skeletonFormat) appendDigits(
	f Format, dst []byte, q *quantity, width, v int, dot bool,
) []byte {
	ff, zero := f.f, f.zero()
	// next counts down the digits before the next separator, if any.
	next := -1
	if x.primary > 0 && width >= x.primary+x.minGroup {
		if next = (width - x.primary) % x.secondary; next == 0 {
			next = x.secondary
		}
	}
	start := len(dst)
	for i := range width {
		dst = appendDigit(dst, zero, q.digit(q.point-width+i))
		if next--; next == 0 && i < width-1 {
			dst = appendString(dst, ff.group)
			if next = x.secondary; width-1-i == x.primary {
				next = x.primary
			}
		}
	}
	if dot {
		dst = appendString(dst, ff.decimal)
	}
	for j := range v {
		dst = appendDigit(dst, zero, q.digit(q.point+j))
	}
	if len(dst) == start {
		dst = appendDigit(dst, zero, '0')
	}
	if x.notation == numskel.Scientific || x.notation == numskel.Engineering {
		dst = append(dst, x.exp...)
		e := q.exponent
		switch {
		case e < 0 && x.exponentSign != numskel.SignNever:
			dst = append(dst, x.minus...)
		case e >= 0 && x.exponentSign == numskel.SignAlways:
			dst = append(dst, x.plus...)
		}
		e = max(e, -e)
		var buf [20]byte
		i := len(buf)
		for ; e > 0; e /= 10 {
			i--
			buf[i] = byte('0' + e%10)
		}
		for range x.minExponent - (len(buf) - i) {
			dst = appendDigit(dst, zero, '0')
		}
		for _, c := range buf[i:] {
			dst = appendDigit(dst, zero, c)
		}
	}
	return dst
}

// round rounds q by the precision p, as RoundingImpl::apply.
func (x *skeletonFormat) round(q *quantity, p *numskel.Precision) {
	const unlimited = -1 << 30
	minFrac := 0
	switch p.Type {
	case numskel.Fraction:
		if p.MaxFrac >= 0 {
			q.round(-p.MaxFrac, x.mode)
		}
		minFrac = p.MinFrac
	case numskel.Significant:
		if p.MaxSig >= 0 {
			q.round(q.magnitude()-p.MaxSig+1, x.mode)
		}
		minFrac = max(0, -(q.magnitude() - p.MinSig + 1))
		if q.n == 0 && p.MinSig > 0 {
			q.minInt = max(q.minInt, 1)
		}
	case numskel.FractionSignificant:
		mag1, mag2 := unlimited, unlimited
		if p.MaxFrac >= 0 {
			mag1 = -p.MaxFrac
		}
		if p.MaxSig >= 0 {
			mag2 = q.magnitude() - p.MaxSig + 1
		}
		mag := max(mag1, mag2)
		if p.Relaxed {
			mag = min(mag1, mag2)
		}
		if q.n > 0 {
			upper := q.magnitude()
			q.round(mag, x.mode)
			if q.n > 0 && q.magnitude() != upper && mag1 == mag2 {
				mag2++
			}
		}
		display1, display2 := -unlimited, q.magnitude()-p.MinSig+1
		if p.MinFrac > 0 {
			display1 = -p.MinFrac
		}
		var display int
		switch {
		case p.Retain:
			display = min(display1, display2)
		case p.Relaxed == (mag2 <= mag1):
			display = display2
		default:
			display = display1
		}
		minFrac = max(0, -display)
	case numskel.Increment:
		q.roundIncrement(p.IncrementMantissa, p.IncrementMagnitude, x.mode)
		minFrac = max(0, -p.IncrementMagnitude, p.MinFrac)
	}
	if !p.HideIfWhole || q.n > q.point {
		q.minFrac = minFrac
	}
}

// chooseMultiplier multiplies q by the power of 10 that multiplier returns for its
// magnitude and rounds it by p, as chooseMultiplierAndApply. It returns the power.
func (x *skeletonFormat) chooseMultiplier(
	q *quantity, p *numskel.Precision, multiplier func(int) int,
) int {
	mag := q.point - 1
	m := multiplier(mag)
	q.shift(m)
	x.round(q, p)
	if q.n == 0 || q.point-1 == mag+m {
		return m
	}
	// Rounding carried q to the next power of 10, as 999.9 to 1000.
	m2 := multiplier(mag + 1)
	if m2 == m {
		return m
	}
	q.shift(m2 - m)
	x.round(q, p)
	return m2
}

// compactMultiplier returns the power of 10 that multiplies a number of the
// magnitude in compact notation, as CompactData::getMultiplier.
func (x *skeletonFormat) compactMultiplier(mag int) int {
	if mag < 0 {
		return 0
	}
	return int(x.multipliers[min(mag, x.largest)])
}

// scientificMultiplier returns the power of 10 that multiplies a number of the
// magnitude in scientific notation, as ScientificHandler::getMultiplier.
func (x *skeletonFormat) scientificMultiplier(mag int) int {
	interval := x.interval
	if x.notation == numskel.Engineering {
		interval = 3
	}
	shown := 1
	switch {
	case x.requireMinInt:
		shown = interval
	case interval > 1:
		shown = (mag%interval+interval)%interval + 1
	}
	return shown - mag - 1
}

// compactPattern returns the index in compactAffixes of the pattern of q, whose
// magnitude without compact notation is mag, or a negative number for none,
// as CompactData::getPattern.
func (x *skeletonFormat) compactPattern(mag int, q *quantity) int {
	if mag < 0 {
		return noPattern
	}
	mag = min(mag, x.largest)
	patterns := &x.compactPatterns[mag]
	if q.n <= q.point {
		// Explicit 0 and 1 match integers by their last 18 digits, as in ICU.
		switch i := q.int64(); {
		case i == 0 && patterns[pluralZero] != noPattern:
			return int(patterns[pluralZero])
		case i == 1 && patterns[pluralOne] != noPattern:
			return int(patterns[pluralOne])
		}
	}
	form := pluralOther
	if x.cardinal != nil {
		form = pluralForm(x.cardinal(q.operands(max(q.n-q.point, q.minFrac, 0))))
	}
	i := patterns[form]
	if i == noPattern {
		i = patterns[pluralOther]
	}
	return int(i)
}

// pluralForm returns the plural form of the category c.
func pluralForm(c string) int {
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
	return pluralOther
}

// precisionDigits is the precision of the products and quotients of ICU's DecNum.
const precisionDigits = 34

// quantity is the number that a skeleton format writes, as DecimalQuantity:
// 0.d₁d₂…dₙ × 10^point × 10^exponent, whose digits are ASCII without leading or
// trailing zeros, negative if neg. The number 0 has no digits and point 0.
type quantity struct {
	// Room for the products before they round.
	digits   [2*precisionDigits + 20]byte
	n, point int
	neg      bool
	exponent int
	// minInt and minFrac pad the integer and fraction digits with zeros.
	minInt, minFrac int
}

func (q *quantity) set(d *decimal) {
	q.n = copy(q.digits[:], d.digits[:d.n])
	q.point = d.point
}

// parseQuantity parses the decimal number s, such as -1.5E3, which numskel has checked.
func parseQuantity(s string) quantity {
	var q quantity
	if s[0] == '+' || s[0] == '-' {
		q.neg = s[0] == '-'
		s = s[1:]
	}
	mantissa, exponent, _ := numskel.CutExponent(s)
	integer, fraction, _ := strings.Cut(mantissa, ".")
	// As strings.TrimLeft(integer+fraction, "0").
	integer = strings.TrimLeft(integer, "0")
	q.point = len(integer)
	if integer == "" {
		digits := strings.TrimLeft(fraction, "0")
		q.point = len(digits) - len(fraction)
		fraction = digits
	}
	e := 0
	if exponent != "" {
		sign := 1
		if exponent[0] == '+' || exponent[0] == '-' {
			if exponent[0] == '-' {
				sign = -1
			}
			exponent = exponent[1:]
		}
		for i := 0; i < len(exponent) && e < 1<<20; i++ {
			e = e*10 + int(exponent[i]-'0')
		}
		e *= sign
	}
	q.point += e
	if n := len(integer) + len(fraction); n > len(q.digits) {
		// More digits than a scale may have, which the caller rejects.
		q.n = n
		return q
	}
	q.n = copy(q.digits[:], integer)
	q.n += copy(q.digits[q.n:], fraction)
	q.trim()
	return q
}

// digit returns the digit i of q, or '0' outside its digits.
func (q *quantity) digit(i int) byte {
	if i < 0 || i >= q.n {
		return '0'
	}
	return q.digits[i]
}

// magnitude returns the power of 10 of the first digit of q, or 0 for 0.
func (q *quantity) magnitude() int {
	if q.n == 0 {
		return 0
	}
	return q.point - 1
}

// shift multiplies q by 10^k.
func (q *quantity) shift(k int) {
	if q.n > 0 {
		q.point += k
	}
}

func (q *quantity) trim() {
	for q.n > 0 && q.digits[q.n-1] == '0' {
		q.n--
	}
	if q.n == 0 {
		q.point = 0
	}
}

// The sections of the dropped digits of a rounding, as roundingutils::Section.
const (
	sectionLower = iota
	sectionMidpoint
	sectionUpper
)

// roundDown reports whether a number rounds toward 0 by the mode,
// as getRoundingDirection.
func roundDown(mode numskel.RoundingMode, even, neg bool, section int) bool {
	switch mode {
	case numskel.Up:
		return false
	case numskel.Down:
		return true
	case numskel.Ceiling:
		return neg
	case numskel.Floor:
		return !neg
	}
	if section != sectionMidpoint {
		return section == sectionLower
	}
	switch mode {
	case numskel.HalfUp:
		return false
	case numskel.HalfDown:
		return true
	case numskel.HalfOdd:
		return !even
	case numskel.HalfCeiling:
		return neg
	case numskel.HalfFloor:
		return !neg
	}
	return even
}

// round rounds q to a multiple of 10^mag by the mode, as roundToMagnitude.
func (q *quantity) round(mag int, mode numskel.RoundingMode) {
	keep := q.point - mag
	if q.n == 0 || keep >= q.n {
		return
	}
	section := sectionLower
	if keep >= 0 {
		switch c := q.digits[keep]; {
		case c > '5' || c == '5' && keep+1 < q.n:
			section = sectionUpper
		case c == '5':
			section = sectionMidpoint
		}
	}
	even := keep <= 0 || q.digits[keep-1]&1 == 0
	down := roundDown(mode, even, q.neg, section)
	if keep <= 0 {
		q.n, q.point = 0, mag
	} else {
		q.n = keep
	}
	if !down {
		q.increment(mag)
	}
	q.trim()
}

// increment adds 10^mag to q, whose last digit has at least that magnitude.
func (q *quantity) increment(mag int) {
	if q.n == 0 {
		q.digits[0], q.n, q.point = '1', 1, mag+1
		return
	}
	for q.point-q.n > mag {
		q.digits[q.n] = '0'
		q.n++
	}
	i := q.n - 1
	for i >= 0 && q.digits[i] == '9' {
		q.digits[i] = '0'
		i--
	}
	if i >= 0 {
		q.digits[i]++
		return
	}
	copy(q.digits[1:q.n+1], q.digits[:q.n])
	q.digits[0] = '1'
	q.n++
	q.point++
}

// roundIncrement rounds q to a multiple of m × 10^k by the mode, as ICU does:
// by dividing, rounding to an integer and multiplying, each to 34 digits.
func (q *quantity) roundIncrement(m uint64, k int, mode numskel.RoundingMode) {
	if m == 1 {
		q.round(k, mode)
		return
	}
	q.shift(-k)
	q.divide(m)
	q.round(0, mode)
	q.multiplyUint(m)
	q.shift(k)
}

// divide divides q by m, rounding half to even to 34 digits as decNumber does.
func (q *quantity) divide(m uint64) {
	if q.n == 0 {
		return
	}
	var out [precisionDigits + 1]byte
	n, first, j := 0, 0, 0
	var r uint64
	for ; ; j++ {
		r = r*10 + uint64(q.digit(j)-'0')
		d := r / m
		r -= d * m
		if n == 0 && d == 0 {
			continue
		}
		if n == 0 {
			first = j
		}
		out[n] = byte('0' + d)
		n++
		if n == len(out) || j >= q.n-1 && r == 0 {
			break
		}
	}
	point := q.point - first
	if n == len(out) {
		// Round half to even with the dropped digit and what follows it:
		// a remainder, or the last digit of q, which isn't 0.
		n--
		c, sticky := out[n], r != 0 || j < q.n-1
		up := c > '5' || c == '5' && (sticky || out[n-1]&1 == 1)
		copy(q.digits[:], out[:n])
		q.n, q.point = n, point
		if up {
			q.increment(point - n)
		}
	} else {
		q.n = copy(q.digits[:], out[:n])
		q.point = point
	}
	q.trim()
}

// multiplyUint multiplies q by m, rounding half to even to 34 digits.
func (q *quantity) multiplyUint(m uint64) {
	if q.n == 0 {
		return
	}
	var out [len(q.digits)]byte
	i := len(out)
	var carry uint64
	for j := q.n - 1; j >= 0; j-- {
		carry += uint64(q.digits[j]-'0') * m
		i--
		out[i] = byte('0' + carry%10)
		carry /= 10
	}
	for carry > 0 {
		i--
		out[i] = byte('0' + carry%10)
		carry /= 10
	}
	q.point += len(out) - i - q.n
	q.n = copy(q.digits[:], out[i:])
	q.trim()
	q.roundDigits()
}

// multiply multiplies q by m, as Scale::applyTo: a product of more than 34 digits,
// which decNumber rounds, leaves q as it is.
func (q *quantity) multiply(m *quantity) {
	// As in ICU, zero keeps its sign.
	if q.n == 0 {
		return
	}
	if m.n == 0 {
		q.neg = q.neg != m.neg
		q.n, q.point = 0, 0
		return
	}
	q.trim()
	var prod [len(q.digits) + precisionDigits]int
	for i := q.n - 1; i >= 0; i-- {
		for j := m.n - 1; j >= 0; j-- {
			prod[i+j+1] += int(q.digits[i]-'0') * int(m.digits[j]-'0')
		}
	}
	n := q.n + m.n
	for i := n - 1; i > 0; i-- {
		prod[i-1] += prod[i] / 10
		prod[i] %= 10
	}
	start := 0
	if prod[0] == 0 {
		start = 1
	}
	if n-start > precisionDigits {
		return
	}
	q.neg = q.neg != m.neg
	q.point += m.point - start
	q.n = n - start
	for i := range q.n {
		q.digits[i] = byte('0' + prod[start+i])
	}
	q.trim()
}

func (q *quantity) roundDigits() {
	if q.n > precisionDigits {
		q.round(q.point-precisionDigits, numskel.HalfEven)
	}
}

// truncate removes the integer digits of q from the power of 10 maxInt up,
// as applyMaxInteger.
func (q *quantity) truncate(maxInt int) {
	if q.n == 0 || q.point <= maxInt {
		return
	}
	drop := q.point - maxInt
	if drop >= q.n {
		q.n, q.point = 0, 0
		return
	}
	copy(q.digits[:], q.digits[drop:q.n])
	q.n -= drop
	q.point = maxInt
	for q.n > 0 && q.digits[0] == '0' {
		copy(q.digits[:], q.digits[1:q.n])
		q.n--
		q.point--
	}
	q.trim()
}

// int64 returns the integer q, with its last 18 integer digits, as toLong(true).
func (q *quantity) int64() int64 {
	var i int64
	for j := max(q.point-18, 0); j < q.point; j++ {
		i = i*10 + int64(q.digit(j)-'0')
	}
	if q.neg {
		return -i
	}
	return i
}

// operands returns the operands of q × 10^exponent with v fraction digits
// before the exponent applies.
func (q *quantity) operands(v int) plural.Operands {
	o := plural.Operands{C: q.exponent}
	point := q.point + q.exponent
	for j := max(point-18, 0); j < point; j++ {
		o.I = o.I*10 + uint64(q.digit(j)-'0')
	}
	if point > 18 {
		o.I += pow18
	}
	o.V = max(v-q.exponent, 0)
	for j := range o.V {
		if o.F > pow18 {
			break
		}
		o.F = o.F*10 + uint64(q.digit(point+j)-'0')
	}
	o.T = o.F
	for o.T > 0 && o.T%10 == 0 {
		o.T /= 10
	}
	return o
}

// skeletonData is the data of a locale in a numbering system that only skeletons
// and [Scientific] use. Its patterns are those of the decimal, percent, currency,
// accounting and scientific formats.
type skeletonData struct {
	symbols     uint16    // In [skeletonSymbols].
	patterns    [5]uint16 // In [skeletonPatterns].
	compact     [3]uint16 // Short, long and currency, in [compactSets].
	currencies  uint16    // In [currencyPatterns].
	minGrouping uint8
	zero        rune
}

type symbols struct {
	decimal, group, currencyDecimal, currencyGroup string
	percent, perMille, plus, minus, approx         string
	// The approximately sign with the minus or plus sign, as [unescape] returns
	// them for the affixes of sign types with the approximately sign.
	approxMinus, approxPlus    string
	exponential, infinity, nan string
}

// currencyPattern overrides the pattern, an index in [skeletonPatterns],
// and the separators of a locale for the currency code.
type currencyPattern struct {
	code           string
	pattern        uint16
	decimal, group string
}

// compactEntry is the index in [compactPatterns] of the compact pattern of a power
// of 10 and a plural form. The entries of a set in [compactSets] run from its
// start to that of the next.
type compactEntry struct {
	magnitude, plural uint8
	pattern           uint16
}

// text is the offset of a string in [compactText], with its length
// in the low textLengthBits bits.
type text uint32

const textLengthBits = 8

func (t text) String() string {
	return compactText[t>>textLengthBits : t>>textLengthBits+t&(1<<textLengthBits-1)]
}
