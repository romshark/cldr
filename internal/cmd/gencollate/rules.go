package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/collation"
)

// A ruleParser parses the rules of a tailoring for a tailor, as
// CollationRuleParser does. See
// https://www.unicode.org/reports/tr35/tr35-collation.html#Rules.
type ruleParser struct {
	t     *tailor
	rules []rune
	i     int
	// importRules returns the rules of a collation type of a locale.
	importRules func(locale, typ string) (string, error)
}

// Special reset positions are posLead followed by posBase + the position.
const (
	posLead = 0xfffe
	posBase = 0x2800
)

// The special reset positions, in the order of their names.
const (
	firstTertiaryIgnorable = iota
	lastTertiaryIgnorable
	firstSecondaryIgnorable
	lastSecondaryIgnorable
	firstPrimaryIgnorable
	lastPrimaryIgnorable
	firstVariable
	lastVariable
	firstRegular
	lastRegular
	firstImplicit
	lastImplicit
	firstTrailing
	lastTrailing
)

var positions = []string{
	"first tertiary ignorable",
	"last tertiary ignorable",
	"first secondary ignorable",
	"last secondary ignorable",
	"first primary ignorable",
	"last primary ignorable",
	"first variable",
	"last variable",
	"first regular",
	"last regular",
	"first implicit",
	"last implicit",
	"first trailing",
	"last trailing",
}

// The results of parseRelationOperator hold the strength, starredFlag and
// the length of the operator << offsetShift.
const (
	strengthMask = 0xf
	starredFlag  = 0x10
	offsetShift  = 8
)

func (p *ruleParser) parse(rules string) error {
	outer, outerIndex := p.rules, p.i
	defer func() { p.rules, p.i = outer, outerIndex }()
	p.rules = []rune(rules)
	p.i = 0
	for p.i < len(p.rules) {
		c := p.rules[p.i]
		if isPatternWhiteSpace(c) {
			p.i++
			continue
		}
		var err error
		switch c {
		case '&':
			err = p.parseRuleChain()
		case '[':
			err = p.parseSetting()
		case '#':
			p.i = p.skipComment(p.i + 1)
		case '@':
			p.t.settings.SetFlag(collation.BackwardSecondary, true)
			p.i++
		case '!':
			// Thai and Lao reversal, which is obsolete.
			p.i++
		default:
			err = p.error("expected a reset or setting or comment")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *ruleParser) error(reason string) error {
	start := max(p.i-20, 0)
	end := min(p.i+20, len(p.rules))
	return fmt.Errorf("%s at %q", reason, string(p.rules[start:end]))
}

func (p *ruleParser) parseRuleChain() error {
	resetStrength, err := p.parseResetAndPosition()
	if err != nil {
		return err
	}
	isFirstRelation := true
	for {
		result := p.parseRelationOperator()
		if result < 0 {
			if p.i < len(p.rules) && p.rules[p.i] == '#' {
				p.i = p.skipComment(p.i + 1)
				continue
			}
			if isFirstRelation {
				return p.error("reset not followed by a relation")
			}
			return nil
		}
		strength := result & strengthMask
		if resetStrength < collation.Identical {
			if isFirstRelation && strength != resetStrength {
				return p.error("reset-before strength differs from its first relation")
			}
			if !isFirstRelation && strength < resetStrength {
				return p.error("reset-before strength followed by a stronger relation")
			}
		}
		i := p.i + result>>offsetShift
		if result&starredFlag == 0 {
			err = p.parseRelationStrings(strength, i)
		} else {
			err = p.parseStarredCharacters(strength, i)
		}
		if err != nil {
			return err
		}
		isFirstRelation = false
	}
}

func (p *ruleParser) parseResetAndPosition() (int, error) {
	i := p.skipWhiteSpace(p.i + 1)
	resetStrength := collation.Identical
	if j := i + len("[before"); j < len(p.rules) &&
		string(p.rules[i:j]) == "[before" && isPatternWhiteSpace(p.rules[j]) {
		j = p.skipWhiteSpace(j + 1)
		if j+1 < len(p.rules) && '1' <= p.rules[j] && p.rules[j] <= '3' &&
			p.rules[j+1] == ']' {
			resetStrength = collation.Primary + int(p.rules[j]-'1')
			i = p.skipWhiteSpace(j + 2)
		}
	}
	if i >= len(p.rules) {
		return 0, p.error("reset without position")
	}
	var s string
	var err error
	if p.rules[i] == '[' {
		i, s, err = p.parseSpecialPosition(i)
	} else {
		i, s, err = p.parseTailoringString(i)
	}
	if err != nil {
		return 0, err
	}
	if err := p.t.addReset(resetStrength, s); err != nil {
		return 0, p.error(err.Error())
	}
	p.i = i
	return resetStrength, nil
}

// parseRelationOperator returns the operator at p.i, or -1.
func (p *ruleParser) parseRelationOperator() int {
	p.i = p.skipWhiteSpace(p.i)
	if p.i >= len(p.rules) {
		return -1
	}
	i := p.i
	c := p.rules[i]
	i++
	var strength int
	switch c {
	case '<':
		strength = collation.Primary
		for strength < collation.Quaternary && i < len(p.rules) && p.rules[i] == '<' {
			i++
			strength++
		}
		if i < len(p.rules) && p.rules[i] == '*' {
			i++
			strength |= starredFlag
		}
	case ';':
		strength = collation.Secondary
	case ',':
		strength = collation.Tertiary
	case '=':
		strength = collation.Identical
		if i < len(p.rules) && p.rules[i] == '*' {
			i++
			strength |= starredFlag
		}
	default:
		return -1
	}
	return (i-p.i)<<offsetShift | strength
}

func (p *ruleParser) parseRelationStrings(strength, i int) error {
	var prefix, s, extension string
	i, s, err := p.parseTailoringString(i)
	if err != nil {
		return err
	}
	if i < len(p.rules) && p.rules[i] == '|' {
		// The context prefix.
		prefix = s
		if i, s, err = p.parseTailoringString(i + 1); err != nil {
			return err
		}
	}
	if i < len(p.rules) && p.rules[i] == '/' {
		if i, extension, err = p.parseTailoringString(i + 1); err != nil {
			return err
		}
	}
	if err := p.t.addRelation(strength, prefix, s, extension); err != nil {
		return p.error(err.Error())
	}
	p.i = i
	return nil
}

func (p *ruleParser) parseStarredCharacters(strength, i int) error {
	i, raw, err := p.parseString(p.skipWhiteSpace(i))
	if err != nil {
		return err
	}
	if raw == "" {
		return p.error("missing starred-relation string")
	}
	prev := rune(-1)
	for {
		for _, c := range raw {
			if !p.t.norm.isInert(c) {
				return p.error("starred-relation string is not all NFD-inert")
			}
			if err := p.t.addRelation(strength, "", string(c), ""); err != nil {
				return p.error(err.Error())
			}
			prev = c
		}
		if i >= len(p.rules) || p.rules[i] != '-' {
			break
		}
		if prev < 0 {
			return p.error("range without start in starred-relation string")
		}
		if i, raw, err = p.parseString(i + 1); err != nil {
			return err
		}
		if raw == "" {
			return p.error("range without end in starred-relation string")
		}
		r := []rune(raw)
		if r[0] < prev {
			return p.error("range start greater than end in starred-relation string")
		}
		for prev++; prev <= r[0]; prev++ {
			if !p.t.norm.isInert(prev) || 0xd800 <= prev && prev < 0xe000 ||
				0xfffd <= prev && prev <= 0xffff {
				return p.error("invalid starred-relation string range")
			}
			if err := p.t.addRelation(strength, "", string(prev), ""); err != nil {
				return p.error(err.Error())
			}
		}
		prev = -1
		raw = string(r[1:])
	}
	p.i = p.skipWhiteSpace(i)
	return nil
}

func (p *ruleParser) parseTailoringString(i int) (int, string, error) {
	i, s, err := p.parseString(p.skipWhiteSpace(i))
	if err == nil && s == "" {
		err = p.error("missing relation string")
	}
	return p.skipWhiteSpace(i), s, err
}

// parseString parses a string with quotes and escapes, up to a syntax
// character or white space.
func (p *ruleParser) parseString(i int) (int, string, error) {
	var raw []rune
	for i < len(p.rules) {
		c := p.rules[i]
		i++
		switch {
		case c == '\'':
			if i < len(p.rules) && p.rules[i] == '\'' {
				raw = append(raw, '\'')
				i++
				continue
			}
			for {
				if i == len(p.rules) {
					return i, "", p.error(
						"quoted literal text missing terminating apostrophe")
				}
				c = p.rules[i]
				i++
				if c == '\'' {
					if i < len(p.rules) && p.rules[i] == '\'' {
						i++
					} else {
						break
					}
				}
				raw = append(raw, c)
			}
		case c == '\\':
			if i == len(p.rules) {
				return i, "", p.error("backslash escape at the end of the rule string")
			}
			raw = append(raw, p.rules[i])
			i++
		case isSyntaxChar(c), isPatternWhiteSpace(c):
			i--
			return i, string(raw), checkString(raw, p)
		default:
			raw = append(raw, c)
		}
	}
	return i, string(raw), checkString(raw, p)
}

func checkString(raw []rune, p *ruleParser) error {
	for _, c := range raw {
		if 0xd800 <= c && c < 0xe000 {
			return p.error("string contains an unpaired surrogate")
		}
		if 0xfffd <= c && c <= 0xffff {
			return p.error("string contains U+FFFD, U+FFFE or U+FFFF")
		}
	}
	return nil
}

func (p *ruleParser) parseSpecialPosition(i int) (int, string, error) {
	j, raw := p.readWords(i + 1)
	if j > i && p.rules[j] == ']' && raw != "" {
		j++
		pos := slices.Index(positions, raw)
		switch raw {
		case "top":
			pos = lastRegular
		case "variable top":
			pos = lastVariable
		}
		if pos >= 0 {
			return j, string([]rune{posLead, posBase + rune(pos)}), nil
		}
	}
	return i, "", p.error("not a valid special reset position")
}

func (p *ruleParser) parseSetting() error {
	i := p.i + 1
	j, raw := p.readWords(i)
	if j <= i || raw == "" {
		return p.error("expected a setting/option at '['")
	}
	s := &p.t.settings
	switch p.rules[j] {
	case ']':
		j++
		if raw == "reorder" || strings.HasPrefix(raw, "reorder ") {
			p.i = j
			return p.parseReordering(raw)
		}
		if raw == "backwards 2" {
			s.SetFlag(collation.BackwardSecondary, true)
			p.i = j
			return nil
		}
		name, v, _ := strings.CutLast(raw, " ")
		onOff := map[string]bool{"on": true, "off": false}
		ok := false
		switch name {
		case "strength":
			if len(v) == 1 && '1' <= v[0] && v[0] <= '4' {
				s.SetStrength(collation.Primary + int(v[0]-'1'))
				ok = true
			} else if v == "I" {
				s.SetStrength(collation.Identical)
				ok = true
			}
		case "alternate":
			if v == "non-ignorable" || v == "shifted" {
				s.SetFlag(collation.Shifted, v == "shifted")
				ok = true
			}
		case "maxVariable":
			if g := specialGroupOf(v); g >= 0 && g <= collation.GroupCurrency {
				s.SetMaxVariable(p.t.base.Root, g)
				ok = true
			}
		case "caseFirst":
			switch v {
			case "off":
				s.SetCaseFirst(0)
				ok = true
			case "lower":
				s.SetCaseFirst(collation.CaseFirst)
				ok = true
			case "upper":
				s.SetCaseFirst(collation.CaseFirstAndUpper)
				ok = true
			}
		case "caseLevel", "normalization", "numericOrdering":
			on, isOnOff := onOff[v]
			if isOnOff {
				bit := map[string]uint32{
					"caseLevel":       collation.CaseLevel,
					"normalization":   collation.CheckFCD,
					"numericOrdering": collation.Numeric,
				}[name]
				s.SetFlag(bit, on)
				ok = true
			}
		case "hiraganaQ":
			if on, isOnOff := onOff[v]; isOnOff {
				if on {
					return p.error("[hiraganaQ on] is not supported")
				}
				ok = true
			}
		case "import":
			if p.importRules == nil {
				return p.error("[import langTag] is not supported")
			}
			locale, typ := importLocale(v)
			rules, err := p.importRules(locale, typ)
			if err != nil {
				return p.error(err.Error())
			}
			if err := p.parse(rules); err != nil {
				return fmt.Errorf("importing %s: %w", v, err)
			}
			p.i = j
			return nil
		}
		if ok {
			p.i = j
			return nil
		}
	case '[':
		j, set, err := p.parseUnicodeSet(j)
		if err != nil {
			return err
		}
		switch raw {
		case "optimize":
			p.t.optimize(set)
			p.i = j
			return nil
		case "suppressContractions":
			p.t.b.suppressContractions(set)
			p.i = j
			return nil
		}
	}
	return p.error("not a valid setting/option")
}

// importLocale returns the locale and collation type of the language tag of
// [import tag].
func importLocale(tag string) (locale, typ string) {
	tag, typ, _ = strings.Cut(tag, "-u-co-")
	switch typ {
	case "":
		typ = "standard"
	case "dict":
		typ = "dictionary"
	case "gb2312":
		typ = "gb2312han"
	case "phonebk":
		typ = "phonebook"
	case "trad":
		typ = "traditional"
	}
	locale = strings.ReplaceAll(tag, "-", "_")
	if locale == "und" {
		locale = "root"
	}
	return locale, typ
}

func (p *ruleParser) parseReordering(raw string) error {
	words := strings.Fields(raw)[1:]
	codes := make([]string, 0, len(words))
	for _, w := range words {
		switch {
		case specialGroupOf(w) >= 0:
			w = strings.ToLower(w)
		case strings.EqualFold(w, "others"), strings.EqualFold(w, "Zzzz"):
			w = "others"
		default:
			if p.t.base.ScriptIndex(w) == 0 && !isScriptCode(w) {
				return p.error("unknown script or reorder code")
			}
		}
		codes = append(codes, w)
	}
	p.t.reorderCodes = codes
	if err := p.t.settings.SetReordering(p.t.base.Root, codes); err != nil {
		return p.error(err.Error())
	}
	return nil
}

func specialGroupOf(w string) int {
	for g, name := range []string{"space", "punct", "symbol", "currency", "digit"} {
		if strings.EqualFold(w, name) {
			return g
		}
	}
	return -1
}

// isScriptCode reports whether w looks like a script code without
// characters in the root collation.
func isScriptCode(w string) bool {
	if len(w) != 4 || w[0] < 'A' || w[0] > 'Z' {
		return false
	}
	for i := 1; i < 4; i++ {
		if w[i] < 'a' || w[i] > 'z' {
			return false
		}
	}
	return true
}

// parseUnicodeSet parses the set at i, followed by ']'. It supports only
// code points, ranges and escapes.
func (p *ruleParser) parseUnicodeSet(i int) (int, []rune, error) {
	j := i + 1
	var set []rune
	prev := rune(-1)
	inRange := false
	for {
		if j == len(p.rules) {
			return j, nil, p.error("unbalanced UnicodeSet pattern brackets")
		}
		c := p.rules[j]
		j++
		switch {
		case c == ']':
			if inRange {
				return j, nil, p.error("not a valid UnicodeSet pattern")
			}
			j = p.skipWhiteSpace(j)
			if j == len(p.rules) || p.rules[j] != ']' {
				return j, nil, p.error(
					"missing option-terminating ']' after UnicodeSet pattern")
			}
			slices.Sort(set)
			return j + 1, slices.Compact(set), nil
		case isPatternWhiteSpace(c):
			continue
		case c == '[' || c == '{' || c == '$' || c == '&' || c == '^':
			return j, nil, p.error("unsupported UnicodeSet pattern")
		case c == '-' && prev >= 0 && !inRange:
			inRange = true
			continue
		case c == '\\':
			var err error
			if c, j, err = p.unescape(j); err != nil {
				return j, nil, err
			}
		}
		if inRange {
			if c < prev {
				return j, nil, p.error("not a valid UnicodeSet pattern")
			}
			for d := prev + 1; d <= c; d++ {
				set = append(set, d)
			}
			inRange = false
			prev = -1
			continue
		}
		set = append(set, c)
		prev = c
	}
}

// unescape returns the code point of the escape after the backslash at j-1.
func (p *ruleParser) unescape(j int) (rune, int, error) {
	if j == len(p.rules) {
		return 0, j, p.error("backslash escape at the end of the rule string")
	}
	n := 0
	switch p.rules[j] {
	case 'u':
		n = 4
	case 'U':
		n = 8
	case 'x':
		n = 2
	default:
		return p.rules[j], j + 1, nil
	}
	j++
	if j+n > len(p.rules) {
		return 0, j, p.error("invalid escape")
	}
	v, err := strconv.ParseUint(string(p.rules[j:j+n]), 16, 32)
	if err != nil {
		return 0, j, p.error("invalid escape")
	}
	return rune(v), j + n, nil
}

// readWords returns the words from i up to a syntax character other than
// '-' and '_', separated by single spaces.
func (p *ruleParser) readWords(i int) (int, string) {
	var raw []rune
	i = p.skipWhiteSpace(i)
	for {
		if i >= len(p.rules) {
			return 0, ""
		}
		c := p.rules[i]
		if isSyntaxChar(c) && c != '-' && c != '_' {
			if len(raw) > 0 && raw[len(raw)-1] == ' ' {
				raw = raw[:len(raw)-1]
			}
			return i, string(raw)
		}
		if isPatternWhiteSpace(c) {
			raw = append(raw, ' ')
			i = p.skipWhiteSpace(i + 1)
		} else {
			raw = append(raw, c)
			i++
		}
	}
}

func (p *ruleParser) skipComment(i int) int {
	for i < len(p.rules) {
		c := p.rules[i]
		i++
		switch c {
		case '\n', '\f', '\r', 0x85, 0x2028, 0x2029:
			return i
		}
	}
	return i
}

func (p *ruleParser) skipWhiteSpace(i int) int {
	for i < len(p.rules) && isPatternWhiteSpace(p.rules[i]) {
		i++
	}
	return i
}

// isSyntaxChar reports whether c is ASCII punctuation or a symbol.
func isSyntaxChar(c rune) bool {
	return 0x21 <= c && c <= 0x7e &&
		(c <= 0x2f || 0x3a <= c && c <= 0x40 || 0x5b <= c && c <= 0x60 || 0x7b <= c)
}

func isPatternWhiteSpace(c rune) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0x200e, 0x200f, 0x2028, 0x2029:
		return true
	}
	return false
}
