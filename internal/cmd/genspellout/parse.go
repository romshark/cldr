package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// This file ports the parsers of ICU4J's RuleBasedNumberFormat, NFRuleSet, NFRule
// and NFSubstitution. The order of parsing matters: a rule set becomes a fraction
// rule set when a later rule formats fractions with it, and rules parsed before
// that don't see it.

var errUnsupported = errors.New("unsupported")

// The base values of the special rules, as in ICU.
const (
	baseNegative = -1 // -x
	baseImproper = -2 // x.x
	baseProper   = -3 // 0.x
	baseDefault  = -4 // x.0
	baseInfinity = -5 // Inf
	baseNaN      = -6 // NaN
)

// specialIndex returns the index in ruleSet.special of the special rule of base.
func specialIndex(base int64) int { return int(-base - 1) }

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

var kindNames = [...]string{
	"", "subSame", "subMultiplier", "subModulus", "subIntegral", "subFractional",
	"subAbsolute", "subNumerator",
}

// formatter holds the rule sets of a description, as RuleBasedNumberFormat does.
type formatter struct {
	sets   []*ruleSet // In the order of the description.
	byName map[string]*ruleSet
	def    *ruleSet // The default rule set.
}

type ruleSet struct {
	name     string
	desc     string  // The rules, until parsed.
	rules    []*rule // The normal rules, by ascending base value.
	special  [6]*rule
	fraction bool    // Whether a substitution formats fractions with it.
	extra    []*rule // The fraction rules that special doesn't hold.
}

func (s *ruleSet) public() bool { return !strings.HasPrefix(s.name, "%%") }

type rule struct {
	base     int64
	radix    int64
	exponent int
	point    byte   // The decimal point of x.x, 0.x and x.0, such as ',' of x,x.
	text     string // Without its substitutions.
	subs     []*sub // At most 2, in the order of their positions.
	// The plural pattern $(...)$ at text[pluralStart:pluralEnd], if any.
	plural                 *plural
	pluralStart, pluralEnd int
}

func (r *rule) divisor() int64 { return power(r.radix, r.exponent) }

type sub struct {
	kind    int
	pos     int      // In the text of the rule.
	set     *ruleSet // The rule set that formats, if any.
	pattern string   // The decimal format pattern that formats, if set is nil.
	pred    *rule    // The rule that >>> formats with, which precedes its rule.
	// Fractional substitutions write digit by digit, separated by spaces if spaces.
	byDigits, spaces bool
	// Numerator substitutions with << write the leading zeros.
	zeros bool
}

// plural holds the texts of a plural pattern by category, as in [categories].
type plural struct {
	ordinal bool
	texts   [6]string
}

// categories holds the plural categories in the order of package spellout.
var categories = [...]string{"zero", "one", "two", "few", "many", "other"}

// parseFormatter parses a description, as RuleBasedNumberFormat.init does.
func parseFormatter(description string) (*formatter, error) {
	desc := stripWhitespace(description)
	if strings.Contains(desc, "%%lenient-parse:") ||
		strings.Contains(desc, "%%post-process:") {
		return nil, fmt.Errorf("%w: lenient-parse or post-process rules", errUnsupported)
	}
	f := &formatter{byName: make(map[string]*ruleSet)}
	for start := 0; start < len(desc); {
		p := strings.Index(desc[start:], ";%")
		end := len(desc)
		if p >= 0 {
			end = start + p + 1
		}
		s, err := newRuleSet(desc[start:end])
		if err != nil {
			return nil, err
		}
		if f.byName[s.name] != nil {
			return nil, fmt.Errorf("rule set %s twice", s.name)
		}
		f.sets = append(f.sets, s)
		f.byName[s.name] = s
		// The precedence of ICU, which makes the last %duration the default.
		if s.public() && (f.def == nil && s.name == "%spellout-numbering" ||
			s.name == "%digits-ordinal" || s.name == "%duration") {
			f.def = s
		}
		start = end
	}
	if len(f.sets) == 0 {
		return nil, errors.New("no rule sets")
	}
	if f.def == nil {
		for _, s := range slices.Backward(f.sets) {
			if s.public() {
				f.def = s
				break
			}
		}
	}
	if f.def == nil {
		return nil, errors.New("no public rule set")
	}
	for _, s := range f.sets {
		if err := f.parseRules(s); err != nil {
			return nil, fmt.Errorf("rule set %s: %w", s.name, err)
		}
	}
	return f, nil
}

// stripWhitespace removes the whitespace and empty rules after each semicolon
// and at the start, as RuleBasedNumberFormat.stripWhitespace does.
func stripWhitespace(s string) string {
	var b strings.Builder
	for s != "" {
		s = strings.TrimLeftFunc(s, func(r rune) bool { return isSpace(r) || r == ';' })
		p := strings.IndexByte(s, ';')
		if p < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:p+1])
		s = s[p+1:]
	}
	return b.String()
}

// isSpace reports whether r is in Pattern_White_Space, which ICU skips in rules.
func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0x200e, 0x200f, 0x2028, 0x2029:
		return true
	}
	return false
}

// trimSpace removes the leading Pattern_White_Space of s.
func trimSpace(s string) string { return strings.TrimLeftFunc(s, isSpace) }

// newRuleSet returns the rule set of desc, with its rules left to parse,
// as the constructor of NFRuleSet does.
func newRuleSet(desc string) (*ruleSet, error) {
	if !strings.HasPrefix(desc, "%") {
		return nil, fmt.Errorf("%w: rule set without a name: %q", errUnsupported, desc)
	}
	name, rest, ok := strings.Cut(desc, ":")
	if !ok || len(name) < 2 {
		return nil, fmt.Errorf("rule set name in %q", desc)
	}
	name = strings.TrimSuffix(name, "@noparse")
	rest = trimSpace(rest)
	if rest == "" {
		return nil, fmt.Errorf("rule set %s without rules", name)
	}
	return &ruleSet{name: name, desc: rest}, nil
}

// parseRules parses the rules of s, as NFRuleSet.parseRules does.
func (f *formatter) parseRules(s *ruleSet) error {
	var rules []*rule
	var pred *rule
	desc := s.desc
	for oldP := 0; oldP < len(desc); {
		p := strings.IndexByte(desc[oldP:], ';')
		end := len(desc)
		if p >= 0 {
			end = oldP + p
		}
		made, err := f.makeRules(desc[oldP:end], s, pred)
		if err != nil {
			return fmt.Errorf("rule %q: %w", desc[oldP:end], err)
		}
		for _, r := range made {
			if r.base >= 0 {
				rules = append(rules, r)
			} else if err := s.setSpecial(r); err != nil {
				return err
			}
		}
		if len(rules) > 0 {
			pred = rules[len(rules)-1]
		}
		oldP = end + 1
	}
	var defaultBase int64
	for _, r := range rules {
		if r.base == 0 {
			r.setBase(defaultBase)
		} else {
			if r.base < defaultBase {
				return fmt.Errorf("rules out of order, base %d < %d", r.base, defaultBase)
			}
			defaultBase = r.base
		}
		if !s.fraction {
			defaultBase++
		}
	}
	s.rules = rules
	if len(rules) == 0 && s.special[specialIndex(baseDefault)] == nil {
		return errors.New("no rules")
	}
	return nil
}

// setSpecial sets a special rule of s. Of several fraction rules of a kind,
// ICU takes the last whose decimal point is the decimal separator of the locale,
// else the first. Package spellout only tells a comma from other separators, so
// it takes a first rule with any decimal point, then at most one with a comma.
func (s *ruleSet) setSpecial(r *rule) error {
	i := specialIndex(r.base)
	// Of the other special rules, ICU keeps the last.
	if s.special[i] == nil || r.base == baseNegative || r.base == baseInfinity ||
		r.base == baseNaN {
		s.special[i] = r
		return nil
	}
	if r.point != ',' || s.special[i].point == ',' ||
		slices.ContainsFunc(s.extra, func(e *rule) bool { return e.base == r.base }) {
		return fmt.Errorf("%w: fraction rules %s", errUnsupported, describe(r))
	}
	s.extra = append(s.extra, r)
	return nil
}

// describe returns the descriptor of a special rule.
func describe(r *rule) string {
	switch r.base {
	case baseImproper:
		return "x" + string(r.point) + "x"
	case baseProper:
		return "0" + string(r.point) + "x"
	case baseDefault:
		return "x" + string(r.point) + "0"
	}
	return strconv.FormatInt(r.base, 10)
}

// makeRules returns the rule of a description, or two if it holds brackets,
// as NFRule.makeRules does.
func (f *formatter) makeRules(desc string, s *ruleSet, pred *rule) ([]*rule, error) {
	r1 := &rule{radix: 10}
	text, err := r1.parseDescriptor(desc)
	if err != nil {
		return nil, err
	}
	brack1 := strings.IndexByte(text, '[')
	brack2 := -1
	if brack1 >= 0 {
		brack2 = strings.IndexByte(text, ']')
	}
	if brack2 < 0 || brack1 > brack2 || r1.base == baseProper ||
		r1.base == baseNegative || r1.base == baseInfinity || r1.base == baseNaN {
		if err := f.extract(r1, s, text, pred); err != nil {
			return nil, err
		}
		return []*rule{r1}, nil
	}
	var r2 *rule
	orElse := strings.IndexByte(text, '|')
	if orElse >= 0 && (orElse < brack1 || orElse > brack2) {
		return nil, fmt.Errorf("%w: | outside brackets", errUnsupported)
	}
	mod := power(r1.radix, r1.exponent)
	if r1.base > 0 && mod == 0 {
		return nil, errors.New("value out of range")
	}
	if r1.base > 0 && r1.base%mod == 0 ||
		r1.base == baseImproper || r1.base == baseDefault {
		r2 = &rule{radix: r1.radix, exponent: r1.exponent}
		switch {
		case r1.base >= 0:
			r2.base = r1.base
			if !s.fraction {
				r1.base++
			}
		case r1.base == baseImproper:
			r2.base = baseProper
		default:
			r2.base = r1.base
			r1.base = baseImproper
		}
		t2 := text[:brack1]
		if orElse >= 0 {
			t2 += text[orElse+1 : brack2]
		}
		t2 += text[brack2+1:]
		if err := f.extract(r2, s, t2, pred); err != nil {
			return nil, err
		}
	}
	t1 := text[:brack1]
	if orElse >= 0 {
		t1 += text[brack1+1 : orElse]
	} else {
		t1 += text[brack1+1 : brack2]
	}
	t1 += text[brack2+1:]
	if err := f.extract(r1, s, t1, pred); err != nil {
		return nil, err
	}
	if r2 != nil {
		return []*rule{r2, r1}, nil
	}
	return []*rule{r1}, nil
}

// parseNumber returns the number at p in desc, and the position of the byte of
// stops that ends it, or the end of desc. It skips spaces, commas and points.
func parseNumber(desc string, p int, stops string) (int64, int, error) {
	var val int64
	for ; p < len(desc); p++ {
		switch c := desc[p]; {
		case '0' <= c && c <= '9':
			val = val*10 + int64(c-'0')
		case strings.IndexByte(stops, c) >= 0:
			return val, p, nil
		case !isSpace(rune(c)) && c != ',' && c != '.':
			return 0, p, fmt.Errorf("character %q in descriptor", c)
		}
	}
	return val, p, nil
}

// parseDescriptor sets the base value, radix and exponent of r by the descriptor
// of desc, and returns the rest of desc, as NFRule.parseRuleDescriptor does.
func (r *rule) parseDescriptor(desc string) (string, error) {
	descriptor, text, ok := strings.Cut(desc, ":")
	if !ok {
		return strings.TrimPrefix(desc, "'"), nil
	}
	text = strings.TrimPrefix(trimSpace(text), "'")
	if descriptor == "" {
		return "", errors.New("empty descriptor")
	}
	first, last := descriptor[0], descriptor[len(descriptor)-1]
	switch {
	case '0' <= first && first <= '9' && last != 'x':
		val, p, err := parseNumber(descriptor, 0, "/>")
		if err != nil {
			return "", err
		}
		r.setBase(val)
		if p < len(descriptor) && descriptor[p] == '/' {
			if val, p, err = parseNumber(descriptor, p+1, ">"); err != nil {
				return "", err
			}
			if val == 0 {
				return "", errors.New("radix 0")
			}
			r.radix = val
			r.exponent = expectedExponent(r.base, r.radix)
		}
		for ; p < len(descriptor); p++ {
			if descriptor[p] != '>' || r.exponent == 0 {
				return "", errors.New("character in descriptor")
			}
			r.exponent--
		}
	case descriptor == "-x":
		r.setBase(baseNegative)
	case len(descriptor) == 3 && first == '0' && last == 'x':
		r.setBase(baseProper)
		r.point = descriptor[1]
	case len(descriptor) == 3 && first == 'x' && last == 'x':
		r.setBase(baseImproper)
		r.point = descriptor[1]
	case len(descriptor) == 3 && first == 'x' && last == '0':
		r.setBase(baseDefault)
		r.point = descriptor[1]
	case descriptor == "NaN":
		r.setBase(baseNaN)
	case descriptor == "Inf":
		r.setBase(baseInfinity)
	default:
		return "", fmt.Errorf("%w: descriptor %q", errUnsupported, descriptor)
	}
	return text, nil
}

// setBase sets the base value of r, its radix to 10, and its exponent,
// as NFRule.setBaseValue does.
func (r *rule) setBase(base int64) {
	r.base, r.radix = base, 10
	r.exponent = expectedExponent(base, 10)
}

// expectedExponent returns the greatest exponent of radix that gives at most base.
func expectedExponent(base, radix int64) int {
	if radix == 0 || base < 1 {
		return 0
	}
	e := 0
	for p := radix; p <= base && p > 0; p *= radix {
		e++
		if p > math.MaxInt64/radix {
			break
		}
	}
	return e
}

// power returns base to the power exponent, wrapping around as Java's long does.
func power(base int64, exponent int) int64 {
	result := int64(1)
	for range exponent {
		result *= base
	}
	return result
}

// rulePrefixes are the starts of substitutions, as in NFRule.
var rulePrefixes = [...]string{
	"<<", "<%", "<#", "<0", ">>", ">%", ">#", ">0", "=%", "=#", "=0",
}

// extract sets the text of r to text without its substitutions, its substitutions,
// and its plural pattern, as NFRule.extractSubstitutions does.
func (f *formatter) extract(r *rule, s *ruleSet, text string, pred *rule) error {
	r.text = text
	for range 2 {
		sub, err := f.extractSub(r, s, pred)
		if err != nil {
			return err
		}
		if sub == nil {
			break
		}
		r.subs = append(r.subs, sub)
	}
	if len(r.subs) == 2 && r.subs[1].pos < r.subs[0].pos {
		return fmt.Errorf("%w: substitutions out of order", errUnsupported)
	}
	start := strings.Index(r.text, "$(")
	if start < 0 {
		return nil
	}
	end := strings.Index(r.text[start:], ")$")
	if end < 0 {
		return nil
	}
	end += start
	p, err := parsePlural(r.text[start+2 : end])
	if err != nil {
		return err
	}
	r.plural, r.pluralStart, r.pluralEnd = p, start, end+2
	for _, sub := range r.subs {
		if sub.pos > start && sub.pos < end+2 {
			return fmt.Errorf("%w: substitution in a plural pattern", errUnsupported)
		}
	}
	if strings.Contains(r.text[end+2:], "$(") {
		return fmt.Errorf("%w: two plural patterns", errUnsupported)
	}
	return nil
}

// extractSub removes the first substitution from the text of r and returns it,
// or nil if there is none, as NFRule.extractSubstitution does.
func (f *formatter) extractSub(r *rule, s *ruleSet, pred *rule) (*sub, error) {
	start := -1
	for _, p := range rulePrefixes {
		if i := strings.Index(r.text, p); i >= 0 && (start < 0 || i < start) {
			start = i
		}
	}
	if start < 0 {
		return nil, nil
	}
	var end int
	if strings.HasPrefix(r.text[start:], ">>>") {
		end = start + 2
	} else {
		c := r.text[start]
		end = strings.IndexByte(r.text[start+1:], c)
		if end >= 0 {
			end += start + 1
			// ICU's special case for <%name<< and <#,##0<<.
			if c == '<' && end < len(r.text)-1 && r.text[end+1] == c {
				end++
			}
		}
	}
	if end < 0 {
		return nil, nil
	}
	desc := r.text[start : end+1]
	sub, err := f.makeSub(start, r, s, pred, desc)
	if err != nil {
		return nil, fmt.Errorf("substitution %s: %w", desc, err)
	}
	r.text = r.text[:start] + r.text[end+1:]
	return sub, nil
}

// makeSub returns the substitution desc at pos in the text of r,
// as NFSubstitution.makeSubstitution and the constructors do.
func (f *formatter) makeSub(
	pos int, r *rule, s *ruleSet, pred *rule, desc string,
) (*sub, error) {
	sb := &sub{pos: pos}
	fractionRule := r.base == baseImproper || r.base == baseProper ||
		r.base == baseDefault
	switch desc[0] {
	case '<':
		switch {
		case r.base == baseNegative:
			return nil, errors.New("<< in a negative rule")
		case fractionRule:
			sb.kind = subIntegral
		case s.fraction:
			sb.kind = subNumerator
			sb.zeros = strings.HasSuffix(desc, "<<")
			if sb.zeros {
				desc = desc[:len(desc)-1]
			}
		default:
			sb.kind = subMultiplier
		}
	case '>':
		switch {
		case r.base == baseNegative:
			sb.kind = subAbsolute
		case fractionRule:
			sb.kind = subFractional
		case s.fraction:
			return nil, errors.New(">> in a fraction rule set")
		default:
			sb.kind = subModulus
			if desc == ">>>" {
				if pred == nil {
					return nil, errors.New(">>> without a preceding rule")
				}
				sb.pred = pred
			}
		}
	case '=':
		sb.kind = subSame
	}
	// The constructor of NFSubstitution.
	if len(desc) < 2 || desc[0] != desc[len(desc)-1] {
		return nil, errors.New("syntax")
	}
	inner := desc[1 : len(desc)-1]
	switch {
	case inner == "" && sb.kind == subNumerator:
		// ICU passes the default rule set, not that of the rule.
		sb.set = f.def
	case inner == "":
		sb.set = s
	case inner[0] == '%':
		sb.set = f.byName[inner]
		if sb.set == nil {
			return nil, fmt.Errorf("no rule set %s", inner)
		}
	case inner[0] == '#' || inner[0] == '0':
		if _, err := parsePattern(inner); err != nil {
			return nil, err
		}
		sb.pattern = inner
	case inner[0] == '>':
		sb.set = s
	default:
		return nil, errors.New("syntax")
	}
	if sb.kind == subFractional {
		if desc == ">>" || desc == ">>>" || sb.set == s {
			sb.byDigits, sb.spaces = true, desc != ">>>"
		} else {
			if sb.set == nil {
				return nil, errors.New("fractions without a rule set")
			}
			sb.set.fraction = true
		}
	}
	if sb.byDigits && sb.set == nil {
		return nil, errors.New("digits without a rule set")
	}
	return sb, nil
}

// pattern is a decimal format pattern of a substitution, such as #,##0.#.
type pattern struct {
	minInt, minFrac, maxFrac int
	primary, secondary       int  // The sizes of groups, 0 for none.
	point                    bool // Whether the decimal separator always shows.
}

// parsePattern parses the decimal format patterns that package spellout supports,
// with the digits # and 0, groups and a decimal point.
func parsePattern(s string) (pattern, error) {
	var p pattern
	intPart, frac, hasPoint := strings.Cut(s, ".")
	if strings.Trim(intPart, "#,0") != "" || strings.Trim(frac, "#0") != "" ||
		strings.Contains(frac, "#0") || intPart == "" ||
		strings.HasSuffix(intPart, ",") || strings.Contains(intPart, ",,") {
		return p, fmt.Errorf("%w: pattern %q", errUnsupported, s)
	}
	if i := strings.Index(intPart, "0"); i >= 0 && strings.Contains(intPart[i:], "#") {
		return p, fmt.Errorf("%w: pattern %q", errUnsupported, s)
	}
	p.minInt = strings.Count(intPart, "0")
	if p.minInt == 0 {
		return p, fmt.Errorf("%w: pattern %q without integer digits", errUnsupported, s)
	}
	p.minFrac = strings.Count(frac, "0")
	p.maxFrac = len(frac)
	p.point = hasPoint && frac == ""
	if groups := strings.Split(intPart, ","); len(groups) > 1 {
		p.primary = len(groups[len(groups)-1])
		p.secondary = p.primary
		if len(groups) > 2 {
			p.secondary = len(groups[len(groups)-2])
		}
	}
	return p, nil
}

// parsePlural parses the plural pattern of a rule without $( and )$,
// such as ordinal,one{st}two{nd}few{rd}other{th}. Categories without a text
// take that of other, as in ICU's PluralFormat.
func parsePlural(s string) (*plural, error) {
	typ, rest, ok := strings.Cut(s, ",")
	p := new(plural)
	switch typ {
	case "cardinal":
	case "ordinal":
		p.ordinal = true
	default:
		return nil, fmt.Errorf("%w: plural type %q", errUnsupported, typ)
	}
	var seen [6]bool
	for ok && rest != "" {
		var k, text string
		k, rest, ok = strings.Cut(rest, "{")
		i := slices.Index(categories[:], k)
		if ok {
			text, rest, ok = strings.Cut(rest, "}")
		}
		if !ok || i < 0 || seen[i] || strings.ContainsAny(text, "{'#") {
			ok = false
			break
		}
		p.texts[i], seen[i] = text, true
	}
	if !ok || !seen[len(seen)-1] {
		return nil, fmt.Errorf("%w: plural %q", errUnsupported, s)
	}
	for i := range p.texts {
		if !seen[i] {
			p.texts[i] = p.texts[len(p.texts)-1]
		}
	}
	return p, nil
}
