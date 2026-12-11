// Package numskel parses [number skeletons], such as "compact-short currency/EUR",
// as ICU 79's NumberFormatter does, for packages number and unit.
// Names in comments, such as parseStem, are those of ICU.
//
// [number skeletons]: https://unicode-org.github.io/icu/userguide/format_parse/numbers/skeletons.html
package numskel

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/errs"
)

var (
	// Syntax and Unsupported are the errors that packages number and unit
	// export for invalid skeletons and for those that they don't support.
	// Their errors wrap them as package errs describes.
	Syntax      = errs.Text{Msg: "invalid skeleton"}
	Unsupported = errs.Text{Msg: "unsupported"}

	// ErrSyntax is the error of an invalid skeleton.
	ErrSyntax error = &Syntax
	// ErrRange wraps [ErrSyntax] for digit counts beyond the limits of ICU.
	ErrRange error = &errs.Wrap{
		Msg: "invalid skeleton: number of digits out of range",
		Err: &Syntax,
	}
)

// Notation is a notation stem, such as compact-short.
type Notation uint8

const (
	Simple Notation = iota
	CompactShort
	CompactLong
	Scientific
	Engineering
)

// Unit is what numbers count.
type Unit uint8

const (
	NoUnit Unit = iota
	BaseUnit
	Percent
	Permille
	Currency
	// MeasureUnit is a unit of [Skeleton.MeasureUnit].
	MeasureUnit
)

// PrecisionType is how numbers round, as ICU's Precision::RoundingType.
type PrecisionType uint8

const (
	// DefaultPrecision is the precision of a skeleton without one.
	DefaultPrecision PrecisionType = iota
	Unlimited
	Fraction
	Significant
	FractionSignificant
	Increment
	CurrencyStandard
	CurrencyCash
)

// Precision is the rounding of numbers.
type Precision struct {
	Type PrecisionType
	// MinFrac and MaxFrac are the fraction digits of Fraction and FractionSignificant,
	// and MinSig and MaxSig the significant digits of Significant and
	// FractionSignificant. A maximum of -1 is unlimited.
	MinFrac, MaxFrac int
	MinSig, MaxSig   int
	// Relaxed tells whether FractionSignificant rounds to the more precise of its
	// fraction and significant digits, and Retain whether it keeps the digits that
	// the less precise one shows, as withMinDigits and withMaxDigits.
	Relaxed, Retain bool
	// Increment is IncrementMantissa × 10^IncrementMagnitude.
	IncrementMantissa  uint64
	IncrementMagnitude int
	// HideIfWhole hides the fraction digits of whole numbers.
	HideIfWhole bool
}

// CompactPrecision is the default precision of compact notation,
// precision-integer/@@*.
var CompactPrecision = Precision{
	Type: FractionSignificant, MinSig: 1, MaxSig: 2, Relaxed: true, Retain: true,
}

// RoundingMode is a rounding mode, in the order of UNumberFormatRoundingMode.
type RoundingMode uint8

const (
	Ceiling RoundingMode = iota
	Floor
	Down
	Up
	HalfEven
	HalfDown
	HalfUp
	Unnecessary
	HalfOdd
	HalfCeiling
	HalfFloor
)

// Grouping is the grouping strategy of the integer digits.
type Grouping uint8

const (
	GroupAuto Grouping = iota
	GroupOff
	GroupMin2
	GroupOnAligned
	GroupThousands
	// GroupDefault is the grouping of a skeleton without one: GroupMin2
	// in compact notation, and GroupAuto otherwise.
	GroupDefault
)

// UnitWidth is the width of units and currencies.
type UnitWidth uint8

const (
	WidthShort UnitWidth = iota
	WidthNarrow
	WidthFullName
	WidthISOCode
	WidthHidden
	WidthFormal
	WidthVariant
)

// SignDisplay is when the sign shows, in the order of UNumberSignDisplay.
type SignDisplay uint8

const (
	SignAuto SignDisplay = iota
	SignAlways
	SignNever
	SignAccounting
	SignAccountingAlways
	SignExceptZero
	SignAccountingExceptZero
	SignNegative
	SignAccountingNegative
)

// Accounting reports whether s is one of the accounting sign displays.
func (s SignDisplay) Accounting() bool {
	switch s {
	case SignAccounting, SignAccountingAlways, SignAccountingExceptZero,
		SignAccountingNegative:
		return true
	}
	return false
}

// Skeleton holds the options of a number skeleton.
type Skeleton struct {
	Notation Notation
	// MinExponentDigits and ExponentSign are those of scientific notation.
	MinExponentDigits int
	ExponentSign      SignDisplay

	Unit Unit
	// Currency is the code of a Currency, as written.
	Currency string
	// MeasureUnit is a unit of measure, and PerUnit one that divides it,
	// as a type and subtype, such as length-meter, or as an identifier
	// if Identifier, such as meter-per-second.
	MeasureUnit, PerUnit string
	Identifier           bool

	Precision    Precision
	RoundingMode RoundingMode
	// MinInt is the least number of integer digits, and MaxInt the most,
	// or -1 for no limit.
	MinInt, MaxInt int
	// Scale multiplies numbers if not empty, as a decimal number such as 0.5.
	Scale           string
	Grouping        Grouping
	NumberingSystem string
	UnitWidth       UnitWidth
	SignDisplay     SignDisplay
	DecimalAlways   bool
	// Usage is the usage of the unit, which converts it, if any.
	Usage string
}

// NamesUnit reports whether sk names a unit, which package unit writes and package
// number doesn't. Units of measure do, and so do currencies with full names and,
// as in ICU, percent and permille with full names or in compact notation.
func (sk *Skeleton) NamesUnit() bool {
	switch sk.Unit {
	case MeasureUnit:
		return true
	case Percent, Permille:
		return sk.UnitWidth == WidthFullName ||
			sk.Notation == CompactShort || sk.Notation == CompactLong
	case Currency:
		return sk.UnitWidth == WidthFullName
	}
	return false
}

// maxDigits is the most digits of the options of ICU, kMaxIntFracSig.
const maxDigits = 999

// stemNamed returns the stem or concise stem s, such as K, and reports whether
// s is one. A switch, unlike a map, takes no code at init.
func stemNamed(s string) (stem, bool) {
	switch s {
	case "compact-short", "K":
		return stem{notationStem, uint8(CompactShort)}, true
	case "compact-long", "KK":
		return stem{notationStem, uint8(CompactLong)}, true
	case "scientific":
		return stem{notationStem, uint8(Scientific)}, true
	case "engineering":
		return stem{notationStem, uint8(Engineering)}, true
	case "notation-simple":
		return stem{notationStem, uint8(Simple)}, true
	case "base-unit":
		return stem{unitStem, uint8(BaseUnit)}, true
	case "percent", "%":
		return stem{unitStem, uint8(Percent)}, true
	case "permille":
		return stem{unitStem, uint8(Permille)}, true
	case "precision-integer":
		return stem{precisionStem, uint8(Fraction)}, true
	case "precision-unlimited":
		return stem{precisionStem, uint8(Unlimited)}, true
	case "precision-currency-standard":
		return stem{precisionStem, uint8(CurrencyStandard)}, true
	case "precision-currency-cash":
		return stem{precisionStem, uint8(CurrencyCash)}, true
	case "rounding-mode-ceiling":
		return stem{roundingStem, uint8(Ceiling)}, true
	case "rounding-mode-floor":
		return stem{roundingStem, uint8(Floor)}, true
	case "rounding-mode-down":
		return stem{roundingStem, uint8(Down)}, true
	case "rounding-mode-up":
		return stem{roundingStem, uint8(Up)}, true
	case "rounding-mode-half-even":
		return stem{roundingStem, uint8(HalfEven)}, true
	case "rounding-mode-half-odd":
		return stem{roundingStem, uint8(HalfOdd)}, true
	case "rounding-mode-half-ceiling":
		return stem{roundingStem, uint8(HalfCeiling)}, true
	case "rounding-mode-half-floor":
		return stem{roundingStem, uint8(HalfFloor)}, true
	case "rounding-mode-half-down":
		return stem{roundingStem, uint8(HalfDown)}, true
	case "rounding-mode-half-up":
		return stem{roundingStem, uint8(HalfUp)}, true
	case "rounding-mode-unnecessary":
		return stem{roundingStem, uint8(Unnecessary)}, true
	case "integer-width-trunc":
		return stem{kind: integerWidthTruncStem}, true
	case "group-off", ",_":
		return stem{groupingStem, uint8(GroupOff)}, true
	case "group-min2", ",?":
		return stem{groupingStem, uint8(GroupMin2)}, true
	case "group-auto":
		return stem{groupingStem, uint8(GroupAuto)}, true
	case "group-on-aligned", ",!":
		return stem{groupingStem, uint8(GroupOnAligned)}, true
	case "group-thousands":
		return stem{groupingStem, uint8(GroupThousands)}, true
	case "latin":
		return stem{kind: latinStem}, true
	case "unit-width-narrow":
		return stem{unitWidthStem, uint8(WidthNarrow)}, true
	case "unit-width-short":
		return stem{unitWidthStem, uint8(WidthShort)}, true
	case "unit-width-full-name":
		return stem{unitWidthStem, uint8(WidthFullName)}, true
	case "unit-width-iso-code":
		return stem{unitWidthStem, uint8(WidthISOCode)}, true
	case "unit-width-formal":
		return stem{unitWidthStem, uint8(WidthFormal)}, true
	case "unit-width-variant":
		return stem{unitWidthStem, uint8(WidthVariant)}, true
	case "unit-width-hidden":
		return stem{unitWidthStem, uint8(WidthHidden)}, true
	case "sign-auto":
		return stem{signStem, uint8(SignAuto)}, true
	case "sign-always", "+!":
		return stem{signStem, uint8(SignAlways)}, true
	case "sign-never", "+_":
		return stem{signStem, uint8(SignNever)}, true
	case "sign-accounting", "()":
		return stem{signStem, uint8(SignAccounting)}, true
	case "sign-accounting-always", "()!":
		return stem{signStem, uint8(SignAccountingAlways)}, true
	case "sign-except-zero", "+?":
		return stem{signStem, uint8(SignExceptZero)}, true
	case "sign-accounting-except-zero", "()?":
		return stem{signStem, uint8(SignAccountingExceptZero)}, true
	case "sign-negative", "+-":
		return stem{signStem, uint8(SignNegative)}, true
	case "sign-accounting-negative", "()-":
		return stem{signStem, uint8(SignAccountingNegative)}, true
	case "decimal-auto":
		return stem{kind: decimalStem}, true
	case "decimal-always":
		return stem{decimalStem, 1}, true
	case "precision-increment":
		return stem{kind: incrementStem}, true
	case "measure-unit":
		return stem{kind: measureUnitStem}, true
	case "per-measure-unit":
		return stem{kind: perMeasureUnitStem}, true
	case "unit":
		return stem{kind: identifierUnitStem}, true
	case "usage":
		return stem{kind: usageStem}, true
	case "currency":
		return stem{kind: currencyStem}, true
	case "integer-width":
		return stem{kind: integerWidthStem}, true
	case "numbering-system":
		return stem{kind: numberingSystemStem}, true
	case "scale":
		return stem{kind: scaleStem}, true
	case "%x100":
		return stem{kind: percent100Stem}, true
	}
	return stem{}, false
}

type stemKind uint8

const (
	notationStem stemKind = iota
	unitStem
	percent100Stem
	precisionStem
	roundingStem
	integerWidthTruncStem
	groupingStem
	latinStem
	unitWidthStem
	signStem
	decimalStem
	incrementStem
	measureUnitStem
	perMeasureUnitStem
	identifierUnitStem
	usageStem
	currencyStem
	integerWidthStem
	numberingSystemStem
	scaleStem
)

type stem struct {
	kind  stemKind
	value uint8
}

// state is what the next option of a stem sets, as ICU's ParseState.
type state uint8

const (
	stateNull state = iota
	stateScientific
	stateFractionPrecision
	statePrecision
	stateIncrementPrecision
	stateMeasureUnit
	statePerMeasureUnit
	stateIdentifierUnit
	stateUnitUsage
	stateCurrencyUnit
	stateIntegerWidth
	stateNumberingSystem
	stateScale
)

// requiresOption reports whether a stem in state s must have an option.
func (s state) requiresOption() bool { return s >= stateIncrementPrecision }

// seen marks the options a skeleton sets, as ICU's SeenMacroProps.
type seen struct {
	notation, unit, perUnit, precision, roundingMode, grouper, integerWidth,
	symbols, unitWidth, sign, decimal, scale, usage bool
}

// mark sets *b, and returns ErrSyntax if it was set, as CHECK_NULL.
func mark(b *bool) error {
	if *b {
		return ErrSyntax
	}
	*b = true
	return nil
}

// Parse returns the options of the skeleton s, as parseSkeleton.
func Parse(s string) (Skeleton, error) {
	sk := Skeleton{MinInt: 1, MaxInt: -1, Grouping: GroupDefault, RoundingMode: HalfEven}
	var seen seen
	st := stateNull
	// Tokens end at white space and options at slashes; the end of s,
	// which stands for a space, ends the last token.
	start := 0
	for i := 0; i <= len(s); {
		r, size := ' ', 1
		if i < len(s) {
			r, size = utf8.DecodeRuneInString(s[i:])
		}
		isToken, isOption := isWhiteSpace(r), r == '/'
		if !isToken && !isOption {
			i += size
			continue
		}
		var err error
		switch {
		case i > start && st == stateNull:
			st, err = sk.parseStem(s[start:i], &seen)
		case i > start:
			st, err = sk.parseOption(st, s[start:i])
		case st != stateNull:
			// A separator after an option separator.
			err = ErrSyntax
		}
		if err != nil {
			return Skeleton{}, err
		}
		if isOption && st == stateNull {
			return Skeleton{}, ErrSyntax
		}
		if isToken && st != stateNull {
			if st.requiresOption() {
				return Skeleton{}, ErrSyntax
			}
			st = stateNull
		}
		i += size
		start = i
	}
	return sk, nil
}

// isWhiteSpace reports whether r is Pattern_White_Space.
func isWhiteSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ',
		'\u0085', '\u200e', '\u200f', '\u2028', '\u2029':
		return true
	}
	return false
}

// isWildcard reports whether c is * or its alternative +.
func isWildcard(c byte) bool { return c == '*' || c == '+' }

// parseStem sets the option of the stem t, and returns the state of its options.
func (sk *Skeleton) parseStem(t string, seen *seen) (state, error) {
	// The blueprint stems start with a signal character.
	switch t[0] {
	case '.':
		if err := mark(&seen.precision); err != nil {
			return 0, err
		}
		return stateFractionPrecision, sk.parseFractionStem(t)
	case '@':
		if err := mark(&seen.precision); err != nil {
			return 0, err
		}
		return statePrecision, sk.parseDigitsStem(t)
	case 'E':
		if err := mark(&seen.notation); err != nil {
			return 0, err
		}
		return stateNull, sk.parseScientificStem(t)
	case '0':
		if err := mark(&seen.integerWidth); err != nil {
			return 0, err
		}
		return stateNull, sk.parseIntegerStem(t)
	}

	st, ok := stemNamed(t)
	if !ok {
		return 0, ErrSyntax
	}
	switch st.kind {
	case notationStem:
		if err := mark(&seen.notation); err != nil {
			return 0, err
		}
		sk.Notation = Notation(st.value)
		sk.MinExponentDigits = 1
		if sk.Notation == Scientific || sk.Notation == Engineering {
			return stateScientific, nil
		}
	case unitStem:
		if err := mark(&seen.unit); err != nil {
			return 0, err
		}
		sk.Unit = Unit(st.value)
	case percent100Stem:
		if err := mark(&seen.scale); err != nil {
			return 0, err
		}
		if err := mark(&seen.unit); err != nil {
			return 0, err
		}
		sk.Scale, sk.Unit = "100", Percent
	case precisionStem:
		if err := mark(&seen.precision); err != nil {
			return 0, err
		}
		sk.Precision = Precision{Type: PrecisionType(st.value)}
		if sk.Precision.Type == Fraction {
			// precision-integer, which takes options such as @##.
			return stateFractionPrecision, nil
		}
		return statePrecision, nil
	case roundingStem:
		if err := mark(&seen.roundingMode); err != nil {
			return 0, err
		}
		sk.RoundingMode = RoundingMode(st.value)
	case integerWidthTruncStem:
		if err := mark(&seen.integerWidth); err != nil {
			return 0, err
		}
		sk.MinInt, sk.MaxInt = 0, 0
	case groupingStem:
		if err := mark(&seen.grouper); err != nil {
			return 0, err
		}
		sk.Grouping = Grouping(st.value)
	case latinStem:
		if err := mark(&seen.symbols); err != nil {
			return 0, err
		}
		sk.NumberingSystem = "latn"
	case unitWidthStem:
		if err := mark(&seen.unitWidth); err != nil {
			return 0, err
		}
		sk.UnitWidth = UnitWidth(st.value)
	case signStem:
		if err := mark(&seen.sign); err != nil {
			return 0, err
		}
		sk.SignDisplay = SignDisplay(st.value)
	case decimalStem:
		if err := mark(&seen.decimal); err != nil {
			return 0, err
		}
		sk.DecimalAlways = st.value == 1
	case incrementStem:
		return stateIncrementPrecision, mark(&seen.precision)
	case measureUnitStem:
		return stateMeasureUnit, mark(&seen.unit)
	case perMeasureUnitStem:
		return statePerMeasureUnit, mark(&seen.perUnit)
	case identifierUnitStem:
		if err := mark(&seen.unit); err != nil {
			return 0, err
		}
		return stateIdentifierUnit, mark(&seen.perUnit)
	case usageStem:
		return stateUnitUsage, mark(&seen.usage)
	case currencyStem:
		if err := mark(&seen.unit); err != nil {
			return 0, err
		}
		return stateCurrencyUnit, mark(&seen.perUnit)
	case integerWidthStem:
		return stateIntegerWidth, mark(&seen.integerWidth)
	case numberingSystemStem:
		return stateNumberingSystem, mark(&seen.symbols)
	case scaleStem:
		return stateScale, mark(&seen.scale)
	}
	return stateNull, nil
}

// parseOption sets the option t of a stem in state st,
// and returns the state of the next option.
func (sk *Skeleton) parseOption(st state, t string) (state, error) {
	switch st {
	case stateCurrencyUnit:
		// ICU takes any 3 invariant characters, not only known codes.
		if len(t) != 3 || !isInvariant(t) {
			return 0, ErrSyntax
		}
		sk.Unit, sk.Currency = Currency, t
		return stateNull, nil
	case stateMeasureUnit, statePerMeasureUnit:
		if !strings.Contains(t, "-") || !isInvariant(t) {
			return 0, ErrSyntax
		}
		if st == stateMeasureUnit {
			sk.Unit, sk.MeasureUnit = unitOf(t), t
		} else {
			sk.PerUnit = t
		}
		return stateNull, nil
	case stateIdentifierUnit:
		if !isInvariant(t) {
			return 0, ErrSyntax
		}
		sk.Unit, sk.MeasureUnit, sk.Identifier = MeasureUnit, t, true
		switch t {
		case "percent":
			sk.Unit = Percent
		case "permille":
			sk.Unit = Permille
		}
		return stateNull, nil
	case stateUnitUsage:
		if !isInvariant(t) {
			return 0, ErrSyntax
		}
		sk.Usage = t
		return stateNull, nil
	case stateIncrementPrecision:
		return statePrecision, sk.parseIncrementOption(t)
	case stateIntegerWidth:
		return stateNull, sk.parseIntegerWidthOption(t)
	case stateNumberingSystem:
		if !isInvariant(t) {
			return 0, ErrSyntax
		}
		sk.NumberingSystem = t
		return stateNull, nil
	case stateScale:
		if !isDecimal(t) {
			return 0, ErrSyntax
		}
		sk.Scale = t
		return stateNull, nil
	}

	if st == stateScientific {
		if ok, err := sk.parseExponentWidthOption(t); ok || err != nil {
			return stateScientific, err
		}
		if s, ok := stemNamed(t); ok && s.kind == signStem {
			sk.ExponentSign = SignDisplay(s.value)
			return stateScientific, nil
		}
	}
	if st == stateFractionPrecision {
		if ok, err := sk.parseFracSigOption(t); ok || err != nil {
			return statePrecision, err
		}
		st = statePrecision
	}
	if st == statePrecision && t == "w" {
		sk.Precision.HideIfWhole = true
		return stateNull, nil
	}
	return 0, ErrSyntax
}

// unitOf returns the unit of the measure unit t. As in ICU, concentr-percent
// and concentr-permille are the stems percent and permille.
func unitOf(t string) Unit {
	switch t {
	case "concentr-percent":
		return Percent
	case "concentr-permille":
		return Permille
	}
	return MeasureUnit
}

// isInvariant reports whether s holds only characters of the invariant
// character set of ICU, as SKELETON_UCHAR_TO_CHAR requires.
func isInvariant(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			strings.IndexByte(" \"%&'()*+,-./:;<=>?_", c) >= 0
		if !ok {
			return false
		}
	}
	return true
}

// isDecimal reports whether s is a finite decimal number as decNumber reads it,
// such as -1.5, .5 or 2E3.
func isDecimal(s string) bool {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	mantissa, exponent, hasExponent := CutExponent(s)
	integer, fraction, _ := strings.Cut(mantissa, ".")
	if integer == "" && fraction == "" || !allDigits(integer) || !allDigits(fraction) {
		return false
	}
	if hasExponent {
		if exponent != "" && (exponent[0] == '+' || exponent[0] == '-') {
			exponent = exponent[1:]
		}
		return exponent != "" && allDigits(exponent)
	}
	return true
}

// CutExponent cuts the decimal number s around e or E, as [strings.Cut] does.
func CutExponent(s string) (mantissa, exponent string, found bool) {
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		return s[:i], s[i+1:], true
	}
	return s, "", false
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// parseFractionStem parses a stem such as .00##, as parseFractionStem.
func (sk *Skeleton) parseFractionStem(t string) error {
	i := 1
	minFrac := 0
	for i < len(t) && t[i] == '0' {
		minFrac++
		i++
	}
	maxFrac := minFrac
	if i < len(t) {
		if isWildcard(t[i]) {
			maxFrac = -1
			i++
		} else {
			for i < len(t) && t[i] == '#' {
				maxFrac++
				i++
			}
		}
	}
	if i < len(t) {
		return ErrSyntax
	}
	if minFrac > maxDigits || maxFrac > maxDigits {
		return ErrRange
	}
	if maxFrac == -1 && minFrac == 0 {
		sk.Precision = Precision{Type: Unlimited}
	} else {
		sk.Precision = Precision{Type: Fraction, MinFrac: minFrac, MaxFrac: maxFrac}
	}
	return nil
}

// parseDigits parses the significant digits that start t, such as @@#,
// and returns them and the rest of t.
func parseDigits(t string) (minSig, maxSig int, rest string) {
	i := 0
	for i < len(t) && t[i] == '@' {
		minSig++
		i++
	}
	maxSig = minSig
	if i < len(t) {
		if isWildcard(t[i]) {
			maxSig = -1
			i++
		} else {
			for i < len(t) && t[i] == '#' {
				maxSig++
				i++
			}
		}
	}
	return minSig, maxSig, t[i:]
}

// parseDigitsStem parses a stem such as @@#, as parseDigitsStem.
func (sk *Skeleton) parseDigitsStem(t string) error {
	minSig, maxSig, rest := parseDigits(t)
	if rest != "" {
		return ErrSyntax
	}
	if minSig > maxDigits || maxSig > maxDigits {
		return ErrRange
	}
	sk.Precision = Precision{Type: Significant, MinSig: minSig, MaxSig: maxSig}
	return nil
}

// parseFracSigOption parses an option such as @@#r of a fraction stem,
// as parseFracSigOption, and reports whether t is one.
func (sk *Skeleton) parseFracSigOption(t string) (bool, error) {
	if t[0] != '@' {
		return false, nil
	}
	minSig, maxSig, rest := parseDigits(t)
	p := &sk.Precision
	switch {
	case rest != "":
		if maxSig == -1 || len(rest) != 1 || rest != "r" && rest != "s" {
			return false, ErrSyntax
		}
		if maxSig < minSig || maxSig > maxDigits {
			return false, ErrRange
		}
		p.MinSig, p.MaxSig, p.Relaxed = minSig, maxSig, rest == "r"
	case maxSig == -1:
		// withMinDigits
		if minSig > maxDigits {
			return false, ErrRange
		}
		p.MinSig, p.MaxSig, p.Relaxed, p.Retain = 1, minSig, true, true
	case minSig == 1:
		// withMaxDigits
		if maxSig > maxDigits {
			return false, ErrRange
		}
		p.MinSig, p.MaxSig, p.Retain = 1, maxSig, true
	default:
		return false, ErrSyntax
	}
	p.Type = FractionSignificant
	return true, nil
}

// parseScientificStem parses a stem such as EE+!00, as parseScientificStem.
func (sk *Skeleton) parseScientificStem(t string) error {
	i := 1
	if i == len(t) {
		return ErrSyntax
	}
	sk.Notation = Scientific
	if t[i] == 'E' {
		sk.Notation = Engineering
		if i++; i == len(t) {
			return ErrSyntax
		}
	}
	if t[i] == '+' {
		if i++; i == len(t) {
			return ErrSyntax
		}
		switch t[i] {
		case '!':
			sk.ExponentSign = SignAlways
		case '?':
			sk.ExponentSign = SignExceptZero
		default:
			return ErrSyntax
		}
		if i++; i == len(t) {
			return ErrSyntax
		}
	}
	digits := 0
	for ; i < len(t); i++ {
		if t[i] != '0' {
			return ErrSyntax
		}
		digits++
	}
	if digits > maxDigits {
		return ErrRange
	}
	sk.MinExponentDigits = digits
	return nil
}

// parseExponentWidthOption parses an option such as *ee of scientific notation,
// as parseExponentWidthOption, and reports whether t is one.
func (sk *Skeleton) parseExponentWidthOption(t string) (bool, error) {
	if !isWildcard(t[0]) {
		return false, nil
	}
	n := len(t) - 1
	if strings.Count(t[1:], "e") != n {
		return false, nil
	}
	if n < 1 || n > maxDigits {
		return false, ErrRange
	}
	sk.MinExponentDigits = n
	return true, nil
}

// parseIntegerStem parses a stem such as 000, as parseIntegerStem.
func (sk *Skeleton) parseIntegerStem(t string) error {
	if strings.Trim(t, "0") != "" {
		return ErrSyntax
	}
	if len(t) > maxDigits {
		return ErrRange
	}
	sk.MinInt, sk.MaxInt = len(t), -1
	return nil
}

// parseIntegerWidthOption parses an option such as *00 or ##0 of integer-width,
// as parseIntegerWidthOption.
func (sk *Skeleton) parseIntegerWidthOption(t string) error {
	i, minInt, maxInt := 0, 0, 0
	if isWildcard(t[0]) {
		maxInt = -1
		i++
	} else {
		for i < len(t) && t[i] == '#' {
			maxInt++
			i++
		}
	}
	for i < len(t) && t[i] == '0' {
		minInt++
		i++
	}
	if i < len(t) {
		return ErrSyntax
	}
	if maxInt != -1 {
		maxInt += minInt
	}
	if minInt > maxDigits || maxInt > maxDigits {
		return ErrRange
	}
	sk.MinInt, sk.MaxInt = minInt, maxInt
	return nil
}

// parseIncrementOption parses the increment t of precision-increment, such as 0.50,
// as parseIncrementOption: the sign doesn't matter, and the characters after the
// point, exponent included, set the magnitude, so 5.0E1 is 50000 × 10⁻³.
func (sk *Skeleton) parseIncrementOption(t string) error {
	if !isInvariant(t) || !isDecimal(t) {
		return ErrSyntax
	}
	number, exponent, _ := CutExponent(strings.TrimLeft(t, "+-"))
	integer, fraction, _ := strings.Cut(number, ".")
	magnitude, ok := parseExponent(exponent)
	if !ok {
		return ErrRange
	}
	// The mantissa is the digits lo to hi of integer and fraction as one number,
	// without leading and trailing zeros, times 10^zeros.
	n := len(integer) + len(fraction)
	digit := func(i int) byte {
		if i < len(integer) {
			return integer[i]
		}
		return fraction[i-len(integer)]
	}
	lo, hi, zeros := 0, n, 0
	for lo < n && digit(lo) == '0' {
		lo++
	}
	for hi > lo && digit(hi-1) == '0' {
		hi--
	}
	magnitude += n - hi - len(fraction)
	if i := strings.IndexByte(t, '.'); i >= 0 {
		// The digits shift to the magnitude, and those below it drop.
		m := i - len(t) + 1
		if shift := magnitude - m; shift >= 0 {
			zeros = shift
		} else {
			hi = max(hi+shift, lo)
		}
		magnitude = m
	}
	if lo == hi {
		return ErrRange
	}
	var mantissa uint64
	for i := lo; i < hi+zeros; i++ {
		var d uint64
		if i < hi {
			d = uint64(digit(i) - '0')
		}
		if mantissa > (math.MaxUint64-d)/10 {
			return ErrRange
		}
		mantissa = mantissa*10 + d
	}
	sk.Precision = Precision{
		Type: Increment, IncrementMantissa: mantissa, IncrementMagnitude: magnitude,
	}
	return nil
}

// parseExponent returns the exponent e, or 0 if e is empty, and reports whether
// it is at most maxDigits in magnitude.
func parseExponent(e string) (int, bool) {
	neg := e != "" && e[0] == '-'
	if e != "" && (e[0] == '+' || e[0] == '-') {
		e = e[1:]
	}
	n := 0
	for i := 0; i < len(e); i++ {
		if n = n*10 + int(e[i]-'0'); n > maxDigits {
			return 0, false
		}
	}
	if neg {
		n = -n
	}
	return n, true
}
