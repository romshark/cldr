package number

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/currencyhook"
	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/numskel"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/plural"
)

var (
	errPatternSpecial = &errs.Wrap{
		Msg: "invalid pattern: unquoted special character", Err: &numskel.Syntax,
	}
	errPatternQuote = &errs.Wrap{
		Msg: "invalid pattern: unterminated quote", Err: &numskel.Syntax,
	}
	errPatternPad = &errs.Wrap{
		Msg: "invalid pattern: * without a pad character", Err: &numskel.Syntax,
	}
	errPatternPads = &errs.Wrap{
		Msg: "invalid pattern: more than one *", Err: &numskel.Syntax,
	}
	errPatternDigit = &errs.Wrap{
		Msg: "invalid pattern: misplaced #, 0 or @", Err: &numskel.Syntax,
	}
	errPatternGrouping = &errs.Wrap{
		Msg: "invalid pattern: misplaced grouping separator", Err: &numskel.Syntax,
	}
	errPatternSigns = &errs.Wrap{
		Msg: "unsupported: mixed currency signs", Err: &numskel.Unsupported,
	}
)

// Pattern returns the format of the [number pattern] p in the locale that tag
// identifies, as ICU message arguments such as {n, number, #,##0.00} make it:
//
//	f, _ := number.Pattern(locale.MustParse("de"), "#,##0.00 'kg'")
//	s, _ := f.Format(1234.5) // 1.234,50 kg
//
// As in ICU, the locale gives the symbols and digits, and p the rest, so that
// #,##0 groups 1234 as 1.234 also in es. ¤ stands for the currency of the keyword cu
// or the region of tag, or else for the unknown currency XXX, such as € in de-DE
// and XXX in de. ¤¤ writes its code, ¤¤¤ its [currency.Code.PluralName]
// for the number, and ¤¤¤¤ U+FFFD:
//
//	f, _ = number.Pattern(locale.MustParse("en-US"), "#,##0 ¤¤¤")
//	s, _ = f.Format(1) // 1 US dollar
//	s, _ = f.Format(5) // 5 US dollars
//
// [Format.WithFractionDigits] and [Format.WithGrouping] don't change its formats,
// and [Format.WithSymbol] doesn't change ¤¤¤.
//
// Its errors wrap [ErrSyntax] for the patterns that ICU rejects, such as 0#, and
// [ErrUnsupported] for patterns that mix ¤ of different lengths.
//
// [number pattern]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Number_Patterns
func Pattern(tag locale.Tag, p string) (Format, error) {
	info, signs, err := parseNumberPattern(p)
	if err != nil {
		return Format{}, PatternError{p, err}
	}
	return newPattern(tag, &info, signs), nil
}

// ValidatePattern returns the error of [Pattern] for p.
// The error doesn't depend on the locale.
//
// To avoid allocating the error, use [PatternValidityError].
func ValidatePattern(p string) error {
	if err := PatternValidityError(p); !err.IsZero() {
		return err
	}
	return nil
}

// PatternValidityError is like [ValidatePattern], but doesn't allocate the error.
// It returns the zero [PatternError] if p is valid:
//
//	if err := number.PatternValidityError(p); !err.IsZero() {
//		fmt.Println(err) // number: pattern "0#": invalid pattern: misplaced #, 0 or @
//	}
//
// Don't return it as an error without checking [PatternError.IsZero],
// since its zero value isn't nil.
func PatternValidityError(p string) PatternError {
	if _, _, err := parseNumberPattern(p); err != nil {
		return PatternError{p, err}
	}
	return PatternError{}
}

// PatternError is the error of [Pattern] and [PatternValidityError].
// Zero value means that the pattern is valid.
type PatternError struct {
	input string
	err   error
}

// IsZero reports whether e is zero, which means that the pattern is valid.
func (e PatternError) IsZero() bool { return e.err == nil }

// Error constructs and returns the message of e.
func (e PatternError) Error() string {
	if e.IsZero() {
		return "number: valid pattern"
	}
	return fmt.Sprintf("number: pattern %q: %v", e.input, e.err)
}

// Unwrap returns the reason of e, which wraps [ErrSyntax] or [ErrUnsupported].
// Unlike errors.Is(e, ErrUnsupported), errors.Is(e.Unwrap(), ErrUnsupported)
// doesn't allocate.
func (e PatternError) Unwrap() error { return e.err }

// patternInfo is a number pattern as ICU's PatternParser parses it.
type patternInfo struct {
	pos, neg subpattern
	hasNeg   bool
}

// subpattern is the positive or negative part of a pattern, as ParsedSubpatternInfo.
type subpattern struct {
	// The affixes and the digits as written, and the pad character with its quotes.
	prefix, suffix, integer, fraction, pad string
	padPos                                 padPosition
	hasPad                                 bool
	// groupingSizes holds the sizes of the groups of digits, 16 bits each from the
	// lowest group, or -1 past the separators, as ICU counts them.
	groupingSizes                                        uint64
	intTotal, intNumerals, intAtSigns, intTrailingHashes int
	fracTotal, fracNumerals, fracHashes                  int
	hasDecimal, currencyDecimal                          bool
	expZeros                                             int
	expPlus                                              bool
	width                                                int // Without the affixes.
	percent, perMille                                    bool
}

// parseNumberPattern parses p as ICU's PatternParser does. It also returns the number
// of ¤ of the currency signs of the affixes, at most 4, or 0 for none.
func parseNumberPattern(p string) (info patternInfo, signs int, err error) {
	// As in ICU, the empty pattern shows up to 6 fraction digits.
	if p == "" {
		p = "0.######"
	}
	s := patternParser{p: p}
	if err = s.subpattern(&info.pos); err != nil {
		return info, 0, err
	}
	if s.is(';') {
		s.i++
		// A trailing ; starts no negative subpattern.
		if s.i < len(p) {
			info.hasNeg = true
			if err = s.subpattern(&info.neg); err != nil {
				return info, 0, err
			}
		}
	}
	if s.i < len(p) {
		return info, 0, errPatternSpecial
	}
	signs, err = info.currencySigns()
	return info, signs, err
}

// currencySigns returns the number of ¤ of the currency signs of the affixes of info,
// at most 4, or 0 for none. Formats have one currency symbol, which the affixes
// can't mix with signs of other lengths or quoted ones.
func (info *patternInfo) currencySigns() (int, error) {
	signs, quoted := 0, false
	for _, a := range [...]string{
		info.pos.prefix, info.pos.suffix, info.neg.prefix, info.neg.suffix,
	} {
		inQuotes, found := false, false
		for i := 0; i < len(a); {
			switch {
			case strings.HasPrefix(a[i:], "''"):
				i += 2
			case a[i] == '\'':
				inQuotes = !inQuotes
				i++
			case strings.HasPrefix(a[i:], "¤"):
				n := 0
				for strings.HasPrefix(a[i:], "¤") {
					n++
					i += len("¤")
				}
				switch {
				case inQuotes:
					quoted = true
				case found || signs != 0 && min(n, 4) != signs:
					return 0, errPatternSigns
				default:
					found, signs = true, min(n, 4)
				}
			default:
				i++
			}
		}
	}
	if quoted && signs != 0 {
		return 0, errPatternSigns
	}
	return signs, nil
}

type patternParser struct {
	p string
	i int
}

// is reports whether the next character is c.
func (s *patternParser) is(c byte) bool { return s.i < len(s.p) && s.p[s.i] == c }

// subpattern parses a subpattern into sp, as consumeSubpattern.
func (s *patternParser) subpattern(sp *subpattern) (err error) {
	sp.groupingSizes = 0x0000_ffff_ffff_0000
	if err = s.padding(sp, padBeforePrefix); err != nil {
		return err
	}
	if sp.prefix, err = s.affix(sp); err != nil {
		return err
	}
	if err = s.padding(sp, padAfterPrefix); err != nil {
		return err
	}
	if err = s.number(sp); err != nil {
		return err
	}
	if err = s.exponent(sp); err != nil {
		return err
	}
	if err = s.padding(sp, padBeforeSuffix); err != nil {
		return err
	}
	if sp.suffix, err = s.affix(sp); err != nil {
		return err
	}
	return s.padding(sp, padAfterSuffix)
}

// padding parses the pad character after a *, if any.
func (s *patternParser) padding(sp *subpattern, pos padPosition) error {
	if !s.is('*') {
		return nil
	}
	if sp.hasPad {
		return errPatternPads
	}
	sp.hasPad, sp.padPos = true, pos
	s.i++
	start := s.i
	if s.i == len(s.p) {
		return errPatternPad
	}
	if err := s.literal(); err != nil {
		return err
	}
	sp.pad = s.p[start:s.i]
	return nil
}

// affix returns the literals up to the next special character.
func (s *patternParser) affix(sp *subpattern) (string, error) {
	start := s.i
	for s.i < len(s.p) {
		switch c := s.p[s.i]; {
		case c == '#', c == '@', c == ';', c == '*', c == '.', c == ',',
			'0' <= c && c <= '9':
			return s.p[start:s.i], nil
		case c == '%':
			sp.percent = true
		case strings.HasPrefix(s.p[s.i:], "‰"):
			sp.perMille = true
		}
		if err := s.literal(); err != nil {
			return "", err
		}
	}
	return s.p[start:], nil
}

// literal skips a character or quoted text, as consumeLiteral.
func (s *patternParser) literal() error {
	if s.is('\'') {
		end := strings.IndexByte(s.p[s.i+1:], '\'')
		if end < 0 {
			return errPatternQuote
		}
		s.i += end + 2
		return nil
	}
	_, size := utf8.DecodeRuneInString(s.p[s.i:])
	s.i += size
	return nil
}

// number parses the digits and separators, as consumeFormat.
func (s *patternParser) number(sp *subpattern) error {
	if err := s.integer(sp); err != nil {
		return err
	}
	switch j := s.i + len("¤"); {
	case s.is('.'):
		s.i++
	case strings.HasPrefix(s.p[s.i:], "¤") && j < len(s.p) &&
		(s.p[j] == '#' || '0' <= s.p[j] && s.p[j] <= '9'):
		// The currency symbol is the decimal separator, as in 12$50 for CVE.
		s.i = j
		sp.currencyDecimal = true
	default:
		return nil
	}
	sp.hasDecimal = true
	sp.width++
	return s.fraction(sp)
}

// integer parses the digits and separators before the decimal separator,
// as consumeIntegerFormat.
func (s *patternParser) integer(sp *subpattern) error {
	start := s.i
loop:
	for ; s.i < len(s.p); s.i++ {
		switch c := s.p[s.i]; {
		case c == ',':
			sp.groupingSizes <<= 16
			sp.width++
			continue
		case c == '#' && sp.intNumerals > 0, c == '@' && sp.intNumerals > 0,
			c == '@' && sp.intTrailingHashes > 0,
			'0' <= c && c <= '9' && sp.intAtSigns > 0:
			return errPatternDigit
		case c == '#' && sp.intAtSigns > 0:
			sp.intTrailingHashes++
		case c == '#':
		case c == '@':
			sp.intAtSigns++
		case '0' <= c && c <= '9':
			sp.intNumerals++
		default:
			break loop
		}
		sp.groupingSizes++
		sp.intTotal++
		sp.width++
	}
	sp.integer = s.p[start:s.i]
	g1, g2, g3 := int16(sp.groupingSizes), int16(sp.groupingSizes>>16),
		int16(sp.groupingSizes>>32)
	// A trailing separator, or two in a row.
	if g1 == 0 && g2 != -1 || g2 == 0 && g3 != -1 {
		return errPatternGrouping
	}
	return nil
}

// fraction parses the digits after the decimal separator, as consumeFractionFormat.
func (s *patternParser) fraction(sp *subpattern) error {
	start := s.i
loop:
	for ; s.i < len(s.p); s.i++ {
		switch c := s.p[s.i]; {
		case c == '#':
			sp.fracHashes++
		case '0' <= c && c <= '9' && sp.fracHashes > 0:
			return errPatternDigit
		case '0' <= c && c <= '9':
			sp.fracNumerals++
		default:
			break loop
		}
		sp.fracTotal++
		sp.width++
	}
	sp.fraction = s.p[start:s.i]
	return nil
}

// exponent parses the exponent, if any, as consumeExponent.
func (s *patternParser) exponent(sp *subpattern) error {
	if !s.is('E') {
		return nil
	}
	if sp.groupingSizes&0xffff_0000 != 0xffff_0000 {
		return errPatternGrouping
	}
	s.i++
	sp.width++
	if s.is('+') {
		s.i++
		sp.expPlus = true
		sp.width++
	}
	for s.is('0') {
		s.i++
		sp.expZeros++
		sp.width++
	}
	return nil
}

// maxDigits bounds the integer and significant digits, as kMaxIntFracSig,
// and the power of 10 of a scale.
const maxDigits = 999

// newPattern is [Pattern] for the parsed pattern info, whose currency signs have
// that many ¤. It maps the pattern to properties as patternInfoToProperties,
// and those to a format as NumberPropertyMapper.
func newPattern(tag locale.Tag, info *patternInfo, signs int) Format {
	i, zero := lookup(tag)
	data := skeletons[skeletonsByID[i]]
	if zero != 0 {
		data.zero = zero
	}
	syms := &skeletonSymbols[data.symbols]
	pos := &info.pos
	pair := &skeletonPair{
		x: skeletonFormat{
			mode: numskel.HalfEven, minGroup: 1,
			plus: syms.plus, minus: syms.minus, exp: syms.exponential,
		},
		f: format{
			decimal: syms.decimal, group: syms.group, nan: syms.nan,
			infinity: syms.infinity, zero: data.zero, currency: signs > 0, minInt: 1,
		},
	}
	x, ff := &pair.x, &pair.f
	ff.x = x
	f := Format{f: ff, layout: localeLayout(i, 0)}

	if signs > 0 || pos.currencyDecimal {
		code := localeCurrency(tag)
		ff.decimal, ff.group = syms.currencyDecimal, syms.currencyGroup
		for _, c := range currencyPatterns[data.currencies] {
			if c.code == code.String() {
				ff.decimal, ff.group = c.decimal, c.group
			}
		}
		if pos.currencyDecimal {
			ff.decimal = code.Symbol(tag)
		}
		switch signs {
		case 1:
			f.symbol = code.Symbol(tag)
		case 2:
			f.symbol = code.String()
		case 3:
			x.names = &[pluralOther + 1]string{
				code.PluralName(tag, plural.Zero),
				code.PluralName(tag, plural.One),
				code.PluralName(tag, plural.Two),
				code.PluralName(tag, plural.Few),
				code.PluralName(tag, plural.Many),
				code.PluralName(tag, plural.Other),
			}
			x.cardinal, _ = plural.LocaleFuncs(tag)
			f.symbol = x.names[pluralOther]
		case 4:
			f.symbol = "\ufffd"
		}
	}

	raw := rawPattern{
		pos:        [2]string{pos.prefix, pos.suffix},
		hasNeg:     info.hasNeg,
		neg:        [2]string{info.neg.prefix, info.neg.suffix},
		posHasPlus: hasToken(pos.prefix, '+') || hasToken(pos.suffix, '+'),
		negHasMinus: info.hasNeg &&
			(hasToken(info.neg.prefix, '-') || hasToken(info.neg.suffix, '-')),
	}
	x.affixes = raw.affixes(syms, false)

	g1, g2, g3 := int16(pos.groupingSizes), int16(pos.groupingSizes>>16),
		int16(pos.groupingSizes>>32)
	if g2 != -1 {
		x.primary, x.secondary = int(g1), int(g1)
		if g3 != -1 {
			x.secondary = int(g2)
		}
	}
	switch {
	case pos.percent:
		x.scale = 2
	case pos.perMille:
		x.scale = 3
	}
	x.alwaysDot = pos.hasDecimal && pos.fracTotal == 0
	if pos.hasPad {
		x.padWidth = pos.width + affixLength(pos.prefix) + affixLength(pos.suffix)
		x.pad = padRune(pos.pad)
		x.padPos = pos.padPos
	}
	x.setDigits(pos)
	return f
}

// setDigits sets the integer digits and the precision of x by sp.
func (x *skeletonFormat) setDigits(sp *subpattern) {
	// The properties, -1 if unset.
	minInt, minFrac := sp.intNumerals, sp.fracNumerals
	switch {
	case sp.intTotal == 0 && sp.fracTotal > 0:
		// Such as .##.
		minInt, minFrac = 0, max(1, sp.fracNumerals)
	case sp.intNumerals == 0 && sp.fracNumerals == 0:
		// Such as #.##.
		minInt = 1
	}
	maxInt, maxFrac, minSig, maxSig := -1, sp.fracTotal, -1, -1
	if sp.intAtSigns > 0 {
		minFrac, maxFrac = -1, -1
		minSig, maxSig = sp.intAtSigns, sp.intAtSigns+sp.intTrailingHashes
	}
	if sp.expZeros > 0 {
		minInt, maxInt = 1, -1
		if sp.intAtSigns == 0 {
			minInt, maxInt = sp.intNumerals, sp.intTotal
		}
	}
	pMinInt, pMaxInt, pMinFrac, pMaxFrac := minInt, maxInt, minFrac, maxFrac

	// As NumberPropertyMapper, which keeps a digit before the decimal separator
	// unless the pattern has fraction digits.
	if minInt == 0 && maxFrac != 0 {
		if minFrac < 0 || minFrac == 0 && maxInt == 0 {
			minFrac = 1
		}
		if maxFrac >= 0 {
			maxFrac = max(maxFrac, minFrac)
		}
		if maxInt > maxDigits {
			maxInt = -1
		}
	} else {
		minFrac = max(minFrac, 0)
		if maxFrac >= 0 {
			maxFrac = max(maxFrac, minFrac)
		}
		if minInt <= 0 || minInt > maxDigits {
			minInt = 1
		}
		switch {
		case maxInt < 0:
		case maxInt < minInt:
			maxInt = minInt
		case maxInt > maxDigits:
			maxInt = -1
		}
	}
	switch m, mag, ok := increment(sp); {
	case ok && sp.intAtSigns == 0:
		x.precision = numskel.Precision{
			Type: numskel.Increment, IncrementMantissa: m, IncrementMagnitude: mag,
			MinFrac: minFrac,
		}
	case minSig >= 0:
		minSig = min(max(minSig, 1), maxDigits)
		if maxSig = min(maxSig, maxDigits); maxSig < minSig {
			maxSig = minSig
		}
		x.precision = numskel.Precision{
			Type: numskel.Significant, MinSig: minSig, MaxSig: maxSig,
		}
	default:
		x.precision = numskel.Precision{
			Type: numskel.Fraction, MinFrac: minFrac, MaxFrac: maxFrac,
		}
	}

	if sp.expZeros > 0 {
		x.notation = numskel.Scientific
		x.minExponent = sp.expZeros
		if sp.expPlus {
			x.exponentSign = numskel.SignAlways
		}
		// As ICU, for reasons it doesn't know.
		if maxInt > 8 {
			maxInt = minInt
		} else if maxInt > minInt && minInt > 1 {
			minInt = 1
		}
		x.interval = maxInt
		x.requireMinInt = maxInt == minInt
		if x.precision.Type == numskel.Fraction {
			switch {
			case pMinInt == 0 && pMaxFrac == 0:
				// Such as #E0.
				x.precision = numskel.Precision{Type: numskel.Unlimited}
			case pMinInt == 0 && pMinFrac == 0:
				// Such as #.##E0.
				x.precision = numskel.Precision{
					Type: numskel.Significant, MinSig: 1, MaxSig: pMaxFrac + 1,
				}
			default:
				maxSig := pMinInt + pMaxFrac
				if pMaxInt > pMinInt && pMinInt > 1 {
					pMinInt = 1
				}
				x.precision = numskel.Precision{
					Type: numskel.Significant, MinSig: pMinInt + pMinFrac, MaxSig: maxSig,
				}
			}
		}
	}
	x.minInt, x.maxInt = minInt, maxInt
}

// increment returns the rounding increment of the digits 1 to 9 of sp as
// m × 10^mag, by way of a float64, as ICU takes it, and reports whether it has one.
func increment(sp *subpattern) (m uint64, mag int, ok bool) {
	var buf [64]byte
	b := buf[:0]
	nonzero := false
	for _, part := range [...]string{sp.integer, ".", sp.fraction} {
		for i := range len(part) {
			if c := part[i]; '0' <= c && c <= '9' || c == '.' {
				b = append(b, c)
				nonzero = nonzero || '1' <= c && c <= '9'
			}
		}
	}
	if !nonzero {
		return 0, 0, false
	}
	x, err := strconv.ParseFloat(string(b), 64)
	if err != nil || math.IsInf(x, 0) {
		return 0, 0, false
	}
	// The shortest digits of x, such as 1.5e-01 for 15 × 10⁻².
	b = strconv.AppendFloat(buf[:0], x, 'e', -1, 64)
	digits := 0
	for i, c := range b {
		switch {
		case '0' <= c && c <= '9':
			m = m*10 + uint64(c-'0')
			digits++
		case c == 'e':
			exp, _ := strconv.Atoi(string(b[i+1:]))
			return m, exp - digits + 1, true
		}
	}
	return 0, 0, false
}

// affixLength returns the number of code points of the affix a without its quotes,
// as AffixUtils::estimateLength.
func affixLength(a string) int {
	n := 0
	for i := 0; i < len(a); {
		r, size := utf8.DecodeRuneInString(a[i:])
		i += size
		if r == '\'' {
			if i == len(a) || a[i] != '\'' {
				continue
			}
			i++
		}
		n++
	}
	return n
}

// padRune returns the pad character of the literal s, which is a character or text
// in quotes, such as 'ab', whose first character pads.
func padRune(s string) rune {
	switch {
	case s == "''":
		return '\''
	case s[0] == '\'':
		s = s[1:]
	}
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// localeCurrency returns the currency of tag as ICU's ucurr_forLocale finds it,
// which unlike [currency.ForLocale] doesn't infer the region, and else XXX.
// It ignores an invalid cu, which ICU takes for a currency.
func localeCurrency(tag locale.Tag) currency.Code {
	_, cu := parseCurrency(tag.Keyword("cu"))
	_, rg := currencyhook.KeywordRegion(tag.Keyword("rg"))
	if cu || rg || tag.Region() != "" {
		if c, ok := currency.ForLocale(tag, time.Now()); ok {
			return c
		}
	}
	c, _ := parseCurrency("XXX")
	return c
}
