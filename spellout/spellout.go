package spellout

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/title"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

//go:generate go run ../internal/cmd/genspellout

// Format formats numbers in words by a rule set of a locale, such as twenty-two.
// The zero value is the format of [New] for [locale.Root].
type Format struct {
	num               number.Format // The decimal format of the locale.
	cardinal, ordinal func(plural.Operands) string
	set               uint16 // Index in [ruleSets].
	context           casing.Context
	casing            uint8 // That of localeData.
	rules             title.Rules
}

// ruleSet is a rule set, whose normal rules are rules[first:first+n] by base value.
type ruleSet struct {
	first, n uint16
	special  [6]uint16 // 1 + the index in [rules] of each special rule, or 0.
	flags    uint8
}

// The indexes in ruleSet.special of the special rules.
const (
	negative   = iota // -x
	improper          // x.x
	proper            // 0.x
	integer           // x.0
	infinity          // Inf
	notANumber        // NaN
)

// The flags of rule sets.
const (
	setFraction = 1 << iota // A fraction rule set: base values are denominators.
	setComma                // It has rules in [commaRules].
)

// commaRule replaces a special rule of set where the decimal separator of the
// locale is a comma, as x,x replaces x.x.
type commaRule struct {
	set     uint16
	special uint8
	rule    uint16
}

// rule is a rule whose text has its substitutions and plural text inserted at pos.
type rule struct {
	text   uint32    // For [text].
	base   uint16    // Index in [bases].
	plural uint16    // Index in [plurals], 0 for none.
	subs   [2]uint16 // Indexes in [subs], 0 for none.
	pos    [3]uint8  // Of subs, then of plural.
	info   uint8     // Index in [divisors] | the number of subs before plural << 6.
}

func (r *rule) divisor() int64 { return divisors[r.info&63] }

// The kinds of substitutions, as the subclasses of ICU's NFSubstitution.
const (
	subSame       = iota + 1 // == of any rule.
	subMultiplier            // << of a normal rule.
	subModulus               // >> of a normal rule.
	subIntegral              // << of x.x, 0.x and x.0.
	subFractional            // >> of x.x, 0.x and x.0.
	subAbsolute              // >> of -x.
	subNumerator             // << of a rule of a fraction rule set.
)

// The flags of substitutions.
const (
	flagSelf    = 1 << iota // It formats with the rule set of its rule.
	flagPattern             // It formats with the pattern ref.
	flagDigits              // It formats fractions digit by digit.
	flagSpaces              // It separates the digits by spaces.
	flagZeros               // It writes the leading zeros of numerators.
	flagPred                // It formats with the rule ref rules back, for >>>.
)

// sub is a substitution. Unless flagSelf, flagPattern or flagPred,
// it formats with the rule set ref.
type sub struct {
	kind, flags uint8
	ref         uint16
}

// pattern is a decimal format pattern, such as #,##0.#. If point, the decimal
// separator shows without fraction digits.
type pattern struct {
	minInt, minFrac, maxFrac, primary, secondary uint8
	point                                        bool
}

// pluralTexts holds the texts of a plural pattern for [text], by category:
// zero, one, two, few, many and other.
type pluralTexts struct {
	texts   [6]uint32
	ordinal bool
}

// setName names a public rule set of a locale.
type setName struct {
	name uint32 // For [text].
	set  uint16
}

// localeData holds the n public rule sets of a locale from [setNames][first],
// the default first, and the index in [durations] of its duration rule sets.
// casing has two bits from the [context transforms] of number-spellout:
// whether the locale capitalizes numbers in menus, and on their own.
//
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
type localeData struct {
	first, n, duration uint16
	casing             uint8
}

// durationData holds the n public duration rule sets of a locale from
// [setNames][first], the default first.
type durationData struct{ first, n uint16 }

// text returns the text of ref, the offset in [texts] << 8 | the length.
func text(ref uint32) string { return texts[ref>>8 : ref>>8+ref&0xff] }

var (
	errNoRuleSet         = errors.New("no rule set")
	errNoDurationRuleSet = errors.New("no duration rule set")
)

// New returns the format of the default rule set of tag, spellout-numbering:
//
//	en := locale.MustParse("en")
//	spellout.New(en).Format(1234) // one thousand two hundred thirty-four
func New(tag locale.Tag) Format {
	l, rules := lookup(tag)
	return newFormat(tag, l, rules, spelloutSets(l)[0].set)
}

// WithRuleSet is like [New], but formats by the rule set name, one of [RuleSets]:
//
//	f, _ := spellout.WithRuleSet(locale.MustParse("en"), "spellout-ordinal")
//	f.Format(22) // twenty-second
//
// Unlike ICU messages, which write it as %spellout-ordinal and fall back to the default,
// it fails if tag lacks the rule set.
func WithRuleSet(tag locale.Tag, name string) (Format, error) {
	l, rules := lookup(tag)
	return withRuleSet(tag, l, rules, spelloutSets(l), name, errNoRuleSet)
}

// RuleSets returns the names of the rule sets of tag for [WithRuleSet],
// the default first:
//
//	spellout.RuleSets(locale.MustParse("en"))
//	// [spellout-numbering spellout-numbering-year spellout-numbering-verbose
//	//  spellout-cardinal spellout-cardinal-verbose
//	//  spellout-ordinal spellout-ordinal-verbose]
func RuleSets(tag locale.Tag) []string {
	l, _ := lookup(tag)
	return names(spelloutSets(l))
}

// HasRuleSet reports whether [WithRuleSet] accepts name for tag:
//
//	en := locale.MustParse("en")
//	spellout.HasRuleSet(en, "spellout-ordinal")           // true
//	spellout.HasRuleSet(en, "spellout-cardinal-feminine") // false
func HasRuleSet(tag locale.Tag, name string) bool {
	l, _ := lookup(tag)
	_, ok := findSet(spelloutSets(l), name)
	return ok
}

// Duration returns the format of tag for durations in seconds,
// as ICU formats {d, duration}:
//
//	d := spellout.Duration(locale.MustParse("en"))
//	d.Format(62)   // 1:02
//	d.Format(3661) // 1:01:01
func Duration(tag locale.Tag) Format {
	l, rules := lookup(tag)
	return newFormat(tag, l, rules, durationSets(l)[0].set)
}

// DurationWithRuleSet is like [Duration], but formats by the rule set name,
// one of [DurationRuleSets], as ICU formats {d, duration, %name}:
//
//	f, _ := spellout.DurationWithRuleSet(locale.MustParse("en"), "with-words")
//	f.Format(3661) // 1 hour, 1 minute, 1 second
//
// Like [WithRuleSet], it fails if tag lacks the rule set.
func DurationWithRuleSet(tag locale.Tag, name string) (Format, error) {
	l, rules := lookup(tag)
	return withRuleSet(tag, l, rules, durationSets(l), name, errNoDurationRuleSet)
}

// DurationRuleSets returns the names of the duration rule sets of tag for
// [DurationWithRuleSet], the default first:
//
//	spellout.DurationRuleSets(locale.MustParse("en"))
//	// [duration with-words in-numerals]
func DurationRuleSets(tag locale.Tag) []string {
	l, _ := lookup(tag)
	return names(durationSets(l))
}

// HasDurationRuleSet reports whether [DurationWithRuleSet] accepts name for tag:
//
//	spellout.HasDurationRuleSet(locale.MustParse("en"), "with-words") // true
//	spellout.HasDurationRuleSet(locale.MustParse("de"), "with-words") // false
func HasDurationRuleSet(tag locale.Tag, name string) bool {
	l, _ := lookup(tag)
	_, ok := findSet(durationSets(l), name)
	return ok
}

// spelloutSets returns the public rule sets of the locale at index l
// in [locales], the default first.
func spelloutSets(l uint16) []setName {
	d := locales[l]
	return setNames[d.first : d.first+d.n]
}

// durationSets returns the public duration rule sets of the locale at index l
// in [locales], the default first.
func durationSets(l uint16) []setName {
	d := durations[locales[l].duration]
	return setNames[d.first : d.first+d.n]
}

func withRuleSet(
	tag locale.Tag, l uint16, rules title.Rules, sets []setName, name string, err error,
) (Format, error) {
	if set, ok := findSet(sets, name); ok {
		return newFormat(tag, l, rules, set), nil
	}
	return Format{}, fmt.Errorf("spellout: %s has %w %q", tag, err, name)
}

func findSet(sets []setName, name string) (uint16, bool) {
	for _, s := range sets {
		if text(s.name) == name {
			return s.set, true
		}
	}
	return 0, false
}

func names(sets []setName) []string {
	names := make([]string, len(sets))
	for i, s := range sets {
		names[i] = text(s.name)
	}
	return names
}

// newFormat returns the format of tag by the rule set set of the locale
// at index l in [locales], capitalizing by rules.
func newFormat(tag locale.Tag, l uint16, rules title.Rules, set uint16) Format {
	f := Format{
		num:    number.Decimal(tag),
		set:    set,
		casing: locales[l].casing,
		rules:  rules,
	}
	f.cardinal, f.ordinal = plural.LocaleFuncs(tag)
	return f
}

// For returns f with numbers capitalized for c, the context of
// a [CLDR context transform], as ICU's RuleBasedNumberFormat does:
//
//	f := spellout.New(locale.MustParse("en"))
//	f.Format(22)                           // twenty-two
//	f.For(casing.Menu).Format(22)          // Twenty-two
//	f = spellout.New(locale.MustParse("fr"))
//	f.For(casing.Menu).Format(22)          // vingt-deux
//	f.For(casing.SentenceStart).Format(22) // Vingt-deux
//
// The zero [casing.Context], [casing.MidSentence], writes numbers as they are.
//
// [CLDR context transform]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
func (f Format) For(c casing.Context) Format {
	f.context = c
	return f
}

// capitalize capitalizes dst[start:] in the context of f.
func (f *Format) capitalize(dst []byte, start int) []byte {
	switch f.context {
	case casing.Menu, casing.StandAlone:
		if f.casing>>(f.context-casing.Menu)&1 == 0 {
			return dst
		}
	case casing.SentenceStart:
	default:
		return dst
	}
	return title.Bytes(dst, start, f.rules)
}

// lookup returns the index in [locales] of tag or its nearest parent there,
// and the casing rules of the language of tag, which ICU capitalizes by.
func lookup(tag locale.Tag) (uint16, title.Rules) {
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	rules := title.RulesOf(key)
	for {
		// Drop the extensions and private use, which start with a singleton.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if i, ok := phash.Find(&localeIDs, key); ok {
			return localesByID[i], rules
		}
		tag = tag.Parent()
		key, _ = tag.AppendText(buf[:0])
	}
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append[T number.Value](dst []byte, x T) []byte {
	// Only floats keep 1/2, and only unsigned integers wrap 0-1 around.
	var zero, one T = 0, 1
	switch {
	case one/2 != 0 && unsafe.Sizeof(x) == 4:
		return f.AppendFloat(dst, float32To64(float32(x)))
	case one/2 != 0:
		return f.AppendFloat(dst, float64(x))
	case zero-one < zero:
		return f.AppendInt(dst, int64(x))
	default:
		return f.AppendUint(dst, uint64(x))
	}
}

// float32To64 returns the float64 nearest to the shortest decimal of x,
// so that float32(0.1) spells out as 0.1.
func float32To64(x float32) float64 {
	var buf [32]byte
	b := strconv.AppendFloat(buf[:0], float64(x), 'g', -1, 32)
	y, err := strconv.ParseFloat(unsafe.String(&b[0], len(b)), 64)
	if err != nil {
		return float64(x)
	}
	return y
}

// AppendInt is like [Format.FormatInt],
// but appends to dst and returns the extended buffer.
func (f Format) AppendInt(dst []byte, x int64) []byte {
	// As in ICU, which can't negate it.
	if x != math.MinInt64 {
		if b, ok := f.appendRules(dst, 0, x, true); ok {
			return f.capitalize(b, len(dst))
		}
	}
	dst, _ = f.num.AppendInt(dst, x)
	return dst
}

// AppendUint is like [Format.FormatUint],
// but appends to dst and returns the extended buffer.
func (f Format) AppendUint(dst []byte, x uint64) []byte {
	// As in ICU, which formats numbers past int64 in digits.
	if x > math.MaxInt64 {
		dst, _ = f.num.AppendUint(dst, x)
		return dst
	}
	return f.AppendInt(dst, int64(x))
}

// AppendFloat is like [Format.FormatFloat],
// but appends to dst and returns the extended buffer.
func (f Format) AppendFloat(dst []byte, x float64) []byte {
	if b, ok := f.appendRules(dst, x, 0, false); ok {
		return f.capitalize(b, len(dst))
	}
	dst, _ = f.num.AppendFloat(dst, x)
	return dst
}

// Format returns x in words, as [Format.FormatInt], [Format.FormatUint] or
// [Format.FormatFloat] does. A float32 formats as its shortest decimal,
// so float32(0.1) is zero point one.
//
// Use [Format.Append] to append to a buffer instead.
func (f Format) Format[T number.Value](x T) string {
	var buf [256]byte
	return string(f.Append(buf[:0], x))
}

// FormatInt returns x in words.
//
// Use [Format.AppendInt] to append to a buffer instead.
func (f Format) FormatInt(x int64) string {
	var buf [256]byte
	return string(f.AppendInt(buf[:0], x))
}

// FormatUint returns x in words.
//
// Use [Format.AppendUint] to append to a buffer instead.
func (f Format) FormatUint(x uint64) string {
	var buf [256]byte
	return string(f.AppendUint(buf[:0], x))
}

// FormatFloat returns x in words. As in ICU, floats past int64 saturate,
// so 1e20 formats as 9,223,372,036,854,775,807 in en.
//
// Use [Format.AppendFloat] to append to a buffer instead.
func (f Format) FormatFloat(x float64) string {
	var buf [256]byte
	return string(f.AppendFloat(buf[:0], x))
}

// The rest of this file ports ICU4J's NFRuleSet, NFRule and NFSubstitution,
// which format longs and doubles in slightly different ways. Where ICU throws,
// the methods report false, and the number formats in digits.
//
// The methods write to buf[n:] as far as it fits and return where their text ends,
// possibly past len(buf), so that [Format.appendRules] can grow buf and format again.
// Returning slices instead would move the buffers to the heap:
// escape analysis takes slices returned through recursive calls as leaking.

// appendRules appends x, or i if isInt, and reports whether the rules formatted it.
func (f *Format) appendRules(dst []byte, x float64, i int64, isInt bool) ([]byte, bool) {
	start := len(dst)
	for {
		buf := dst[start:cap(dst)]
		var n int
		var ok bool
		if isInt {
			n, ok = f.setInt(buf, 0, f.set, i, 0)
		} else {
			n, ok = f.setFloat(buf, 0, f.set, x, 0)
		}
		switch {
		case !ok:
			return dst, false
		case n <= len(buf):
			return dst[:start+n], true
		}
		dst = slices.Grow(dst, n)
	}
}

func put[S string | []byte](buf []byte, n int, s S) int {
	if n < len(buf) {
		copy(buf[n:], s)
	}
	return n + len(s)
}

// maxDepth limits the nesting of rule sets, as ICU's RECURSION_LIMIT does.
const maxDepth = 64

// noRule is the Inf or NaN rule of rule sets without one, which writes the symbol
// of the locale.
const noRule = math.MaxUint16

// setInt writes x by the rule set s, as NFRuleSet.format(long) does.
func (f *Format) setInt(buf []byte, n int, s uint16, x int64, depth int) (int, bool) {
	if depth >= maxDepth {
		return n, false
	}
	r, ok := f.normalRule(s, x)
	if !ok {
		return n, false
	}
	return f.ruleInt(buf, n, s, r, x, depth+1)
}

// setFloat writes x by the rule set s, as NFRuleSet.format(double) does.
func (f *Format) setFloat(
	buf []byte, n int, s uint16, x float64, depth int,
) (int, bool) {
	if depth >= maxDepth {
		return n, false
	}
	r, ok := f.findRule(s, x)
	if !ok {
		return n, false
	}
	return f.ruleFloat(buf, n, s, r, x, depth+1)
}

// normalRule returns the rule of s for x, as NFRuleSet.findNormalRule does.
func (f *Format) normalRule(s uint16, x int64) (uint16, bool) {
	set := &ruleSets[s]
	if set.flags&setFraction != 0 {
		return fractionRule(set, float64(x))
	}
	if x < 0 {
		if r := set.special[negative]; r != 0 {
			return r - 1, true
		}
		x = -x
	}
	if set.n == 0 {
		return f.special(s, integer)
	}
	first := int(set.first)
	lo, hi := first, first+int(set.n)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		switch b := bases[rules[mid].base]; {
		case b == x:
			return uint16(mid), true
		case b > x:
			hi = mid
		default:
			lo = mid + 1
		}
	}
	if hi == first {
		return 0, false
	}
	r := hi - 1
	if rollBack(&rules[r], x) {
		if r == first {
			return 0, false
		}
		r--
	}
	return uint16(r), true
}

// rollBack reports whether the rule before r formats x, as ICU's rollback rule
// does for the two rules that brackets make: by 100: << hundred[ >>], 200 is
// two hundred, not two hundred zero.
func rollBack(r *rule, x int64) bool {
	if !hasModulus(r) {
		return false
	}
	d := r.divisor()
	return d > 0 && x%d == 0 && bases[r.base]%d != 0
}

func hasModulus(r *rule) bool {
	return subs[r.subs[0]].kind == subModulus || subs[r.subs[1]].kind == subModulus
}

// findRule returns the rule of s for x, as NFRuleSet.findRule does.
func (f *Format) findRule(s uint16, x float64) (uint16, bool) {
	set := &ruleSets[s]
	if set.flags&setFraction != 0 {
		return fractionRule(set, x)
	}
	if math.IsNaN(x) {
		if r := set.special[notANumber]; r != 0 {
			return r - 1, true
		}
		return noRule, true
	}
	if x < 0 {
		if r := set.special[negative]; r != 0 {
			return r - 1, true
		}
		x = -x
	}
	if math.IsInf(x, 0) {
		if r := set.special[infinity]; r != 0 {
			return r - 1, true
		}
		return noRule, true
	}
	if x != math.Floor(x) {
		if x < 1 && set.special[proper] != 0 {
			return f.special(s, proper)
		}
		if set.special[improper] != 0 {
			return f.special(s, improper)
		}
	}
	if set.special[integer] != 0 {
		return f.special(s, integer)
	}
	return f.normalRule(s, javaRound(x))
}

// special returns the special rule i of s for the decimal separator of f,
// as NFRuleSet.setBestFractionRule chooses it.
func (f *Format) special(s uint16, i int) (uint16, bool) {
	set := &ruleSets[s]
	r := set.special[i]
	if r == 0 {
		return 0, false
	}
	if set.flags&setComma != 0 && f.commaSeparator() {
		for _, c := range commaRules {
			if c.set == s && int(c.special) == i {
				return c.rule, true
			}
		}
	}
	return r - 1, true
}

// commaSeparator reports whether the decimal separator of f is a comma.
func (f *Format) commaSeparator() bool {
	var buf [32]byte
	_, sep := f.symbols(&buf)
	return string(sep) == ","
}

// symbols returns the digit zero and the decimal separator of f, in buf.
// Decimal formats of positive numbers have no affixes.
func (f *Format) symbols(buf *[32]byte) (zero, sep []byte) {
	b, _ := f.num.WithGrouping(0, 0, 1).WithFractionDigits(1, 1).AppendFloat(buf[:0], 0.5)
	_, n := utf8.DecodeRune(b)
	_, m := utf8.DecodeLastRune(b)
	return b[:n], b[n : len(b)-m]
}

// fractionRule returns the rule of a fraction rule set for x,
// as NFRuleSet.findFractionRuleSetRule does: that whose base value,
// as a denominator, makes the fraction nearest to x.
func fractionRule(set *ruleSet, x float64) (uint16, bool) {
	rs := rules[set.first : set.first+set.n]
	if len(rs) == 0 {
		return 0, false
	}
	lcm := bases[rs[0].base]
	for _, r := range rs[1:] {
		b := bases[r.base]
		g := gcd(lcm, b)
		if g == 0 {
			return 0, false
		}
		lcm = lcm / g * b
	}
	if lcm == 0 {
		return 0, false
	}
	numerator := javaRound(x * float64(lcm))
	difference := int64(math.MaxInt64)
	winner := 0
	for i, r := range rs {
		d := numerator * bases[r.base] % lcm
		d = min(d, lcm-d)
		if d < difference {
			difference, winner = d, i
			if d == 0 {
				break
			}
		}
	}
	// Of two rules of the same base value, the first is for a numerator of 1.
	if winner+1 < len(rs) && rs[winner+1].base == rs[winner].base {
		if n := javaRound(x * float64(bases[rs[winner].base])); n < 1 || n >= 2 {
			winner++
		}
	}
	return set.first + uint16(winner), true
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// ruleInt writes x by the rule r of the rule set s, as NFRule.doFormat(long) does.
func (f *Format) ruleInt(
	buf []byte, n int, s, r uint16, x int64, depth int,
) (int, bool) {
	rl := &rules[r]
	t := text(rl.text)
	at := 0
	for i := range 3 {
		if rl.plural != 0 && i == int(rl.info>>6) {
			n = put(buf, n, t[at:rl.pos[2]])
			at = int(rl.pos[2])
			n = f.putPlural(buf, n, &plurals[rl.plural], x/rl.divisor())
		}
		if i == 2 || rl.subs[i] == 0 {
			break
		}
		n = put(buf, n, t[at:rl.pos[i]])
		at = int(rl.pos[i])
		var ok bool
		if n, ok = f.subInt(buf, n, s, r, &subs[rl.subs[i]], x, depth); !ok {
			return n, false
		}
	}
	return put(buf, n, t[at:]), true
}

// ruleFloat writes x by the rule r of the rule set s,
// as NFRule.doFormat(double) does.
func (f *Format) ruleFloat(
	buf []byte, n int, s, r uint16, x float64, depth int,
) (int, bool) {
	if r == noRule {
		n, _ = putNumber(buf, n, f.num, math.Abs(x), 0, false)
		return n, true
	}
	rl := &rules[r]
	t := text(rl.text)
	at := 0
	for i := range 3 {
		if rl.plural != 0 && i == int(rl.info>>6) {
			n = put(buf, n, t[at:rl.pos[2]])
			at = int(rl.pos[2])
			// Fractions take the plural of their numerator, as in ICU.
			v := x
			if 0 <= v && v < 1 {
				v = float64(javaRound(v * float64(rl.divisor())))
			} else {
				v /= float64(rl.divisor())
			}
			n = f.putPlural(buf, n, &plurals[rl.plural], javaLong(v))
		}
		if i == 2 || rl.subs[i] == 0 {
			break
		}
		n = put(buf, n, t[at:rl.pos[i]])
		at = int(rl.pos[i])
		var ok bool
		if n, ok = f.subFloat(buf, n, s, r, &subs[rl.subs[i]], x, depth); !ok {
			return n, false
		}
	}
	return put(buf, n, t[at:]), true
}

// putPlural writes the text of p for the plural category of x.
func (f *Format) putPlural(buf []byte, n int, p *pluralTexts, x int64) int {
	u := uint64(x)
	if x < 0 {
		u = -u
	}
	sel := f.cardinal
	if p.ordinal {
		sel = f.ordinal
	}
	i := 5
	if sel != nil {
		switch sel(plural.Operands{I: u}) {
		case plural.Zero:
			i = 0
		case plural.One:
			i = 1
		case plural.Two:
			i = 2
		case plural.Few:
			i = 3
		case plural.Many:
			i = 4
		}
	}
	return put(buf, n, text(p.texts[i]))
}

// target returns the rule set that sb of a rule of s formats with.
func target(s uint16, sb *sub) uint16 {
	if sb.flags&flagSelf != 0 {
		return s
	}
	return sb.ref
}

// subInt writes x by sb of the rule r of the rule set s,
// as NFSubstitution.doSubstitution(long) and its overrides do.
func (f *Format) subInt(
	buf []byte, n int, s, r uint16, sb *sub, x int64, depth int,
) (int, bool) {
	rl := &rules[r]
	switch {
	case sb.flags&flagPred != 0:
		return f.ruleInt(buf, n, s, r-sb.ref, x%rl.divisor(), depth)
	case sb.flags&flagPattern == 0:
		return f.setInt(buf, n, target(s, sb), transformInt(sb, rl, x), depth)
	case x <= 1<<53-1:
		y := transformFloat(sb, rl, float64(x))
		return f.putPattern(buf, n, sb.ref, y, 0, false), true
	}
	return f.putPattern(buf, n, sb.ref, 0, transformInt(sb, rl, x), true), true
}

// subFloat writes x by sb of the rule r of the rule set s,
// as NFSubstitution.doSubstitution(double) and its overrides do.
func (f *Format) subFloat(
	buf []byte, n int, s, r uint16, sb *sub, x float64, depth int,
) (int, bool) {
	rl := &rules[r]
	switch {
	case sb.flags&flagPred != 0:
		return f.ruleFloat(buf, n, s, r-sb.ref, math.Mod(x, float64(rl.divisor())), depth)
	case sb.flags&flagDigits != 0:
		return f.putDigits(buf, n, target(s, sb), x, sb.flags&flagSpaces != 0, depth)
	}
	y := transformFloat(sb, rl, x)
	if sb.kind == subNumerator && sb.flags&(flagZeros|flagPattern) == flagZeros {
		// The leading zeros of the numerator, such as the 0 of 05/100.
		d := bases[rl.base]
		for k := javaLong(y); k > 0 && k*10 < d; k *= 10 {
			var ok bool
			if n, ok = f.setInt(buf, n, target(s, sb), 0, depth); !ok {
				return n, false
			}
			n = put(buf, n, " ")
		}
	}
	switch {
	case math.IsInf(y, 0):
		if sb.flags&flagPattern != 0 {
			return n, false
		}
		t := target(s, sb)
		ir, ok := f.findRule(t, math.Inf(1))
		if !ok {
			return n, false
		}
		return f.ruleFloat(buf, n, t, ir, y, depth)
	case sb.flags&flagPattern != 0:
		return f.putPattern(buf, n, sb.ref, y, 0, false), true
	case y == math.Floor(y):
		return f.setInt(buf, n, target(s, sb), javaLong(y), depth)
	}
	return f.setFloat(buf, n, target(s, sb), y, depth)
}

// transformInt returns what sb formats of x, as transformNumber(long) does.
func transformInt(sb *sub, r *rule, x int64) int64 {
	switch sb.kind {
	case subMultiplier:
		// Long division, which ICU then rounds through a double.
		q := x / r.divisor()
		if q > 1<<53 || q < -1<<53 {
			return javaLong(float64(q))
		}
		return q
	case subModulus:
		return x % r.divisor()
	case subFractional:
		return 0
	case subAbsolute:
		if x < 0 {
			return -x
		}
	case subNumerator:
		return javaRound(float64(x) * float64(bases[r.base]))
	}
	return x
}

// transformFloat returns what sb formats of x, as transformNumber(double) does.
func transformFloat(sb *sub, r *rule, x float64) float64 {
	switch sb.kind {
	case subMultiplier:
		y := x / float64(r.divisor())
		if sb.flags&flagPattern == 0 || hasModulus(r) {
			return math.Floor(y)
		}
		return y
	case subModulus:
		return math.Mod(x, float64(r.divisor()))
	case subIntegral:
		return math.Floor(x)
	case subFractional:
		return x - math.Floor(x)
	case subAbsolute:
		return math.Abs(x)
	case subNumerator:
		return float64(javaRound(x * float64(bases[r.base])))
	}
	return x
}

// putDigits writes the fraction digits of x by the rule set s,
// as FractionalPartSubstitution does by digits. They are the digits of Java's
// Double.toString: the shortest decimal of x, but two digits where that has one,
// such as 4.9e-324 for 5e-324.
func (f *Format) putDigits(
	buf []byte, n int, s uint16, x float64, spaces bool, depth int,
) (int, bool) {
	var b1, b2, b3 [32]byte
	x = math.Abs(x)
	b := strconv.AppendFloat(b1[:0], x, 'e', -1, 64)
	if b[1] == 'e' {
		c := strconv.AppendFloat(b2[:0], x, 'e', 1, 64)
		y, err := strconv.ParseFloat(unsafe.String(&c[0], len(c)), 64)
		if err == nil && y == x {
			b = c
		}
	}
	// b is like 4.9e-324.
	e := bytes.IndexByte(b, 'e')
	digits := append(b3[:0], b[0])
	if e > 1 {
		digits = append(digits, b[2:e]...)
	}
	for len(digits) > 1 && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
	}
	exp, _ := strconv.Atoi(unsafe.String(&b[e+1], len(b)-e-1))
	for mag := -1; mag >= exp-(len(digits)-1); mag-- {
		if mag < -1 && spaces {
			n = put(buf, n, " ")
		}
		d := 0
		if i := exp - mag; 0 <= i && i < len(digits) {
			d = int(digits[i] - '0')
		}
		var ok bool
		if n, ok = f.setInt(buf, n, s, int64(d), depth); !ok {
			return n, false
		}
	}
	return n, true
}

// putPattern writes x, or i if isInt, in the decimal format pattern p,
// as ICU's DecimalFormat does with the symbols of the locale.
func (f *Format) putPattern(
	buf []byte, n int, p uint16, x float64, i int64, isInt bool,
) int {
	pt := &patterns[p]
	nf := f.num.WithGrouping(int(pt.primary), int(pt.secondary), 1).
		WithFractionDigits(int(pt.minFrac), int(pt.maxFrac))
	start := n
	n, o := putNumber(buf, n, nf, x, i, isInt)
	if !pt.point && pt.minInt <= 1 {
		return n
	}
	var sym [32]byte
	zero, sep := f.symbols(&sym)
	if pt.point && o.V == 0 {
		n = put(buf, n, sep)
	}
	digits := 1
	for k := o.I; k >= 10; k /= 10 {
		digits++
	}
	pad := int(pt.minInt) - digits
	if pad <= 0 {
		return n
	}
	// The zeros go after the prefix of negative numbers, if any.
	at := start
	if isInt && i < 0 || !isInt && math.Signbit(x) {
		var neg [32]byte
		b, _ := f.num.AppendFloat(neg[:0], math.Copysign(0, -1))
		at += max(bytes.Index(b, zero), 0)
	}
	m := pad * len(zero)
	if n+m <= len(buf) {
		copy(buf[at+m:], buf[at:n])
		for k := range pad {
			copy(buf[at+k*len(zero):], zero)
		}
	}
	return n + m
}

// putNumber writes x, or i if isInt, in nf, and returns its operands.
func putNumber(
	buf []byte, n int, nf number.Format, x float64, i int64, isInt bool,
) (int, plural.Operands) {
	k := min(n, len(buf))
	var out []byte
	var o plural.Operands
	if isInt {
		out, o = nf.AppendInt(buf[k:k:len(buf)], i)
	} else {
		out, o = nf.AppendFloat(buf[k:k:len(buf)], x)
	}
	return put(buf, n, out), o
}

// javaRound rounds x half up, as Java's Math.round(double), whose code it ports.
func javaRound(x float64) int64 {
	bits := math.Float64bits(x)
	biasedExp := int64(bits>>52) & 0x7ff
	shift := 52 - 2 + 1023 - biasedExp + 1
	if shift&^63 == 0 {
		r := int64(bits&(1<<52-1) | 1<<52)
		if int64(bits) < 0 {
			r = -r
		}
		return (r>>shift + 1) >> 1
	}
	return javaLong(x)
}

// javaLong converts x as Java's (long) cast does, which saturates.
func javaLong(x float64) int64 {
	switch {
	case math.IsNaN(x):
		return 0
	case x >= math.MaxInt64:
		return math.MaxInt64
	case x <= math.MinInt64:
		return math.MinInt64
	}
	return int64(x)
}
