package rbt

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Props resolves the property queries of sets, such as [:Greek:], [:^L:]
// and \p{ccc=230}, matching names loosely as ICU does.
type Props interface {
	// Property returns the code points whose property prop has the value
	// value, or those that have the binary property prop if value is "".
	Property(prop, value string) (*Set, bool)
}

// Symbols holds the variables of rules for the sets that use them.
type Symbols interface {
	// LookupSet returns the set that the variable name holds alone, if any.
	LookupSet(name string) *Set
	// Lookup returns the value of the variable name.
	Lookup(name string) ([]rune, bool)
}

// ErrSet is the error of malformed sets.
var ErrSet = errors.New("malformed set")

// ParseSet parses the set pattern at text[pos:], ignoring white space as
// rules do, and returns it with the position after it. props resolves
// property queries; symbols, if not nil, resolves variables.
func ParseSet(text []rune, pos int, props Props, symbols Symbols) (*Set, int, error) {
	lx := &lexer{text: text, pos: pos, props: props, symbols: symbols}
	s, err := lx.parseSet(0)
	if err != nil {
		return nil, pos, err
	}
	return s, lx.pos, nil
}

// ParseSetString parses a whole set pattern, such as [:Greek:].
func ParseSetString(pattern string, props Props) (*Set, error) {
	text := []rune(pattern)
	s, end, err := ParseSet(text, 0, props, nil)
	if err == nil && end != len(text) {
		err = fmt.Errorf("%w: %q", ErrSet, pattern)
	}
	return s, err
}

// ResemblesSet reports whether text[pos:] looks like the start of a set
// pattern, as ICU's UnicodeSet::resemblesPattern does.
func ResemblesSet(text []rune, pos int) bool {
	if pos+1 < len(text) && text[pos] == '[' {
		return true
	}
	if pos+5 > len(text) {
		return false
	}
	return text[pos] == '[' && text[pos+1] == ':' ||
		text[pos] == '\\' &&
			(text[pos+1] == 'p' || text[pos+1] == 'P' || text[pos+1] == 'N')
}

type tokenKind uint8

const (
	tokOp tokenKind = iota
	tokLiteral
	tokEscaped
	tokBracketed
	tokString
	tokSet
	tokEnd
)

type token struct {
	kind tokenKind
	op   rune   // tokOp
	c    rune   // tokLiteral, tokEscaped, tokBracketed
	str  string // tokString
	set  *Set   // tokSet
	end  int    // the position after the token
}

func (t *token) isOp(op rune) bool { return t.kind == tokOp && t.op == op }

func (t *token) codePoint() (rune, bool) {
	switch t.kind {
	case tokLiteral, tokEscaped, tokBracketed:
		return t.c, true
	}
	return 0, false
}

// lexer ports the Lexer of ICU's uniset_props.cpp.
type lexer struct {
	text    []rune
	pos     int
	props   Props
	symbols Symbols
	ahead   [2]*token
	depth   int
}

const maxSetDepth = 100

func (lx *lexer) lookahead() (*token, error) {
	if lx.ahead[0] == nil {
		t, err := lx.next(lx.pos)
		if err != nil {
			return nil, err
		}
		lx.ahead[0] = t
	}
	return lx.ahead[0], nil
}

func (lx *lexer) lookahead2() (*token, error) {
	t, err := lx.lookahead()
	if err != nil {
		return nil, err
	}
	if lx.ahead[1] == nil {
		t2, err := lx.next(t.end)
		if err != nil {
			return nil, err
		}
		lx.ahead[1] = t2
	}
	return lx.ahead[1], nil
}

func (lx *lexer) advance() {
	lx.pos = lx.ahead[0].end
	lx.ahead[0], lx.ahead[1] = lx.ahead[1], nil
}

func (lx *lexer) accept(op rune) (bool, error) {
	t, err := lx.lookahead()
	if err != nil {
		return false, err
	}
	if t.isOp(op) {
		lx.advance()
		return true, nil
	}
	return false, nil
}

func (lx *lexer) errorf(format string, args ...any) error {
	return fmt.Errorf("%w at %d: %s", ErrSet, lx.pos, fmt.Sprintf(format, args...))
}

// next scans the token at text[pos:].
func (lx *lexer) next(pos int) (*token, error) {
	text := lx.text
	for pos < len(text) && IsPatternWhiteSpace(text[pos]) {
		pos++
	}
	if pos >= len(text) {
		return &token{kind: tokEnd, end: pos}, nil
	}
	first := text[pos]
	if pos+1 < len(text) {
		second := text[pos+1]
		if first == '[' && second == ':' ||
			first == '\\' && (second == 'p' || second == 'P') {
			s, end, err := lx.propertyQuery(pos)
			if err != nil {
				return nil, err
			}
			return &token{kind: tokSet, set: s, end: end}, nil
		}
		if first == '\\' && second == 'N' {
			return nil, lx.errorf("character names are not supported")
		}
	}
	if first == '$' && lx.symbols != nil {
		if name, end := parseReference(text, pos+1); name != "" {
			if s := lx.symbols.LookupSet(name); s != nil {
				return &token{kind: tokSet, set: s, end: end}, nil
			}
			value, ok := lx.symbols.Lookup(name)
			if !ok {
				return nil, lx.errorf("undefined variable $%s", name)
			}
			t, err := lx.evaluateVariable(value)
			if err != nil {
				return nil, err
			}
			t.end = end
			return t, nil
		}
	}
	switch first {
	case '[', '&', '-', ']', '^', '$':
		return &token{kind: tokOp, op: first, end: pos + 1}, nil
	case '\\':
		c, end := Unescape(text, pos+1)
		if c < 0 {
			return nil, lx.errorf("malformed escape")
		}
		return &token{kind: tokEscaped, c: c, end: end}, nil
	case '{':
		var b strings.Builder
		n := 0
		for i := pos + 1; i < len(text); {
			c := text[i]
			i++
			escaped := false
			if c == '\\' {
				if i < len(text) && (text[i] == 'N' || text[i] == 'p' || text[i] == 'P') {
					return nil, lx.errorf("malformed string")
				}
				var end int
				c, end = Unescape(text, i)
				if c < 0 {
					return nil, lx.errorf("malformed escape")
				}
				i = end
				escaped = true
			} else if IsPatternWhiteSpace(c) {
				return nil, lx.errorf("white space in string")
			}
			if !escaped && c == '}' {
				if n == 1 {
					r, _ := utf8.DecodeRuneInString(b.String())
					return &token{kind: tokBracketed, c: r, end: i}, nil
				}
				return &token{kind: tokString, str: b.String(), end: i}, nil
			}
			b.WriteRune(c)
			n++
		}
		return nil, lx.errorf("unterminated string")
	}
	return &token{kind: tokLiteral, c: first, end: pos + 1}, nil
}

// evaluateVariable returns the token of the value of a variable, which must
// be a set or a single element.
func (lx *lexer) evaluateVariable(value []rune) (*token, error) {
	sub := &lexer{text: value, props: lx.props, depth: lx.depth}
	t, err := sub.lookahead()
	if err != nil {
		return nil, err
	}
	if t.isOp('[') {
		s, err := sub.parseSet(0)
		if err != nil {
			return nil, err
		}
		if t, err := sub.lookahead(); err != nil || t.kind != tokEnd {
			return nil, lx.errorf("malformed variable definition")
		}
		return &token{kind: tokSet, set: s}, nil
	}
	sub.advance()
	if t2, err := sub.lookahead(); err != nil || t2.kind != tokEnd {
		return nil, lx.errorf("malformed variable definition")
	}
	switch t.kind {
	case tokLiteral, tokEscaped, tokBracketed, tokString, tokSet:
		return t, nil
	}
	return nil, lx.errorf("malformed variable definition")
}

// propertyQuery scans [:prop=value:], [:^prop:], \p{prop} or \P{prop}.
func (lx *lexer) propertyQuery(pos int) (*Set, int, error) {
	text := lx.text
	first := text[pos]
	negated := false
	i := pos + 2
	if first == '\\' {
		if i >= len(text) || text[i] != '{' {
			return nil, 0, lx.errorf("malformed property")
		}
		negated = text[pos+1] == 'P'
		i++
	} else if i < len(text) && text[i] == '^' {
		negated = true
		i++
	}
	start := i
	op := -1
	interior := false
	for ; i < len(text); i++ {
		c := text[i]
		if c == '\\' {
			i++
			continue
		}
		if op < 0 && (c == '=' || c == '≠') {
			if c == '≠' {
				if negated {
					return nil, 0, lx.errorf("malformed property")
				}
				interior = true
			}
			op = i
			continue
		}
		var limit int
		switch {
		case first == '[' && c == ':' && i+1 < len(text) && text[i+1] == ']':
			limit = i
			i += 2
		case first == '\\' && c == '}':
			limit = i
			i++
		default:
			continue
		}
		name, value := string(text[start:limit]), ""
		if op >= 0 {
			name, value = string(text[start:op]), string(text[op+1:limit])
			if value == "" {
				return nil, 0, lx.errorf("malformed property")
			}
		}
		s, err := applyProperty(lx.props, name, value)
		if err != nil {
			return nil, 0, lx.errorf("%v", err)
		}
		if negated != interior {
			s.Complement()
		}
		return s, i, nil
	}
	return nil, 0, lx.errorf("unterminated property")
}

// applyProperty ports ICU's UnicodeSet::applyPropertyAlias.
func applyProperty(props Props, name, value string) (*Set, error) {
	if props == nil {
		return nil, fmt.Errorf("unknown property %q", name)
	}
	if value != "" {
		if s, ok := props.Property(name, value); ok {
			return s.Clone(), nil
		}
		return nil, fmt.Errorf("unknown property %s=%s", name, value)
	}
	for _, p := range [...]string{"gc", "sc"} {
		if s, ok := props.Property(p, name); ok {
			return s.Clone(), nil
		}
	}
	if s, ok := props.Property(name, ""); ok {
		return s.Clone(), nil
	}
	switch LooseName(name) {
	case "any":
		return NewSet(0, MaxRune), nil
	case "ascii":
		return NewSet(0, 0x7F), nil
	case "assigned":
		if s, ok := props.Property("gc", "Cn"); ok {
			s = s.Clone()
			s.Complement()
			return s, nil
		}
	}
	return nil, fmt.Errorf("unknown property %q", name)
}

// LooseName returns name in lowercase without spaces, hyphens and
// underscores, as ICU compares property names.
func LooseName(name string) string {
	return string(AppendLooseName(nil, name))
}

// AppendLooseName appends the [LooseName] of name to b.
func AppendLooseName(b []byte, name string) []byte {
	for _, c := range name {
		switch c {
		case ' ', '-', '_', '\t', '\n', '\v', '\f', '\r':
			continue
		}
		b = utf8.AppendRune(b, unicode.ToLower(c))
	}
	return b
}

func (lx *lexer) parseSet(depth int) (*Set, error) {
	if depth > maxSetDepth {
		return nil, lx.errorf("sets nested too deeply")
	}
	t, err := lx.lookahead()
	if err != nil {
		return nil, err
	}
	if t.kind == tokSet {
		lx.advance()
		return t.set.Clone(), nil
	}
	if ok, err := lx.accept('['); err != nil {
		return nil, err
	} else if !ok {
		return nil, lx.errorf("expected [")
	}
	complement, err := lx.accept('^')
	if err != nil {
		return nil, err
	}
	s, err := lx.parseContent(depth)
	if err != nil {
		return nil, err
	}
	if ok, err := lx.accept(']'); err != nil {
		return nil, err
	} else if !ok {
		return nil, lx.errorf("expected ]")
	}
	if complement {
		s.Complement()
	}
	return s, nil
}

func (lx *lexer) parseContent(depth int) (*Set, error) {
	s := new(Set)
	if ok, err := lx.accept('-'); err != nil {
		return nil, err
	} else if ok {
		s.Add('-')
	}
	for {
		t, err := lx.lookahead()
		if err != nil {
			return nil, err
		}
		switch {
		case t.kind == tokEnd:
			return s, nil
		case t.isOp('-'):
			lx.advance()
			s.Add('-')
			return s, nil
		case t.isOp('$'):
			t2, err := lx.lookahead2()
			if err != nil {
				return nil, err
			}
			if t2.isOp(']') {
				lx.advance()
				s.Add(Ether)
				return s, nil
			}
		case t.isOp(']'):
			return s, nil
		}
		if t.isOp('[') || t.kind == tokSet {
			if err := lx.parseOperations(s, depth); err != nil {
				return nil, err
			}
			continue
		}
		if err := lx.parseElements(s); err != nil {
			return nil, err
		}
	}
}

func (lx *lexer) parseOperations(s *Set, depth int) error {
	lhs, err := lx.parseSet(depth + 1)
	if err != nil {
		return err
	}
	s.AddAll(lhs)
	for {
		t, err := lx.lookahead()
		if err != nil {
			return err
		}
		switch {
		case t.isOp('&'):
			lx.advance()
			rhs, err := lx.parseSet(depth + 1)
			if err != nil {
				return err
			}
			s.RetainAll(rhs)
		case t.isOp('-'):
			t2, err := lx.lookahead2()
			if err != nil {
				return err
			}
			if t2.isOp(']') {
				return nil
			}
			lx.advance()
			rhs, err := lx.parseSet(depth + 1)
			if err != nil {
				return err
			}
			s.RemoveAll(rhs)
		default:
			return nil
		}
	}
}

func (lx *lexer) parseElements(s *Set) error {
	t, err := lx.lookahead()
	if err != nil {
		return err
	}
	if t.kind == tokString {
		lx.advance()
		s.AddString(t.str)
		return nil
	}
	first, ok := t.codePoint()
	if t.isOp('$') {
		first, ok = '$', true
	}
	if !ok {
		return lx.errorf("expected an element")
	}
	lx.advance()
	t, err = lx.lookahead()
	if err != nil {
		return err
	}
	if !t.isOp('-') {
		s.Add(first)
		return nil
	}
	t2, err := lx.lookahead2()
	if err != nil {
		return err
	}
	if t2.isOp(']') {
		s.Add(first)
		return nil
	}
	lx.advance()
	t, err = lx.lookahead()
	if err != nil {
		return err
	}
	last, ok := t.codePoint()
	if t.isOp('$') {
		last, ok = '$', true
		t2, err := lx.lookahead2()
		if err != nil {
			return err
		}
		if t2.isOp(']') {
			return lx.errorf("range ending in $")
		}
	}
	if !ok {
		return lx.errorf("expected the end of a range")
	}
	if last <= first {
		return lx.errorf("range %U-%U", first, last)
	}
	lx.advance()
	s.AddRange(first, last)
	return nil
}

// IsPatternWhiteSpace reports whether c has the property Pattern_White_Space.
func IsPatternWhiteSpace(c rune) bool {
	switch c {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0x200E, 0x200F, 0x2028, 0x2029:
		return true
	}
	return false
}

// parseReference returns the identifier at text[pos:] and the position after
// it, as ICU's ParseData::parseReference does.
func parseReference(text []rune, pos int) (string, int) {
	i := pos
	for i < len(text) &&
		(i == pos && isIDStart(text[i]) || i > pos && isIDPart(text[i])) {
		i++
	}
	return string(text[pos:i]), i
}

// isIDStart reports whether c starts identifiers, as ICU's u_isIDStart does.
func isIDStart(c rune) bool {
	return unicode.IsLetter(c) || unicode.Is(unicode.Nl, c)
}

// isIDPart reports whether c continues identifiers, as ICU's u_isIDPart does.
func isIDPart(c rune) bool {
	return isIDStart(c) ||
		unicode.In(c, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc) ||
		isIDIgnorable(c)
}

func isIDIgnorable(c rune) bool {
	if c <= 0x9F {
		return c <= 8 || 0xE <= c && c <= 0x1B || 0x7F <= c
	}
	return unicode.Is(unicode.Cf, c)
}

// Unescape returns the code point of the escape sequence at text[pos:],
// after a backslash, and the position after it, or -1, as ICU's
// u_unescapeAt does.
func Unescape(text []rune, pos int) (rune, int) {
	if pos >= len(text) {
		return -1, pos
	}
	c := text[pos]
	pos++
	minDig, maxDig, n, base := 0, 0, 0, rune(16)
	var result rune
	braces := false
	switch c {
	case 'u':
		minDig, maxDig = 4, 4
	case 'U':
		minDig, maxDig = 8, 8
	case 'x':
		minDig, maxDig = 1, 2
		if pos < len(text) && text[pos] == '{' {
			pos++
			braces = true
			maxDig = 8
		}
	default:
		if d := digit(c, 8); d >= 0 {
			minDig, maxDig, n, base, result = 1, 3, 1, 8, d
		}
	}
	if minDig != 0 {
		for n < maxDig && pos < len(text) {
			d := digit(text[pos], base)
			if d < 0 {
				break
			}
			result = result*base + d
			n++
			pos++
		}
		if n < minDig {
			return -1, pos
		}
		if braces {
			if pos >= len(text) || text[pos] != '}' {
				return -1, pos
			}
			pos++
		}
		if result < 0 || result > MaxRune {
			return -1, pos
		}
		// Combine an escaped surrogate pair.
		if 0xD800 <= result && result <= 0xDBFF &&
			pos+1 < len(text) && text[pos] == '\\' &&
			text[pos+1] == 'u' {
			if trail, end := Unescape(text, pos+1); 0xDC00 <= trail && trail <= 0xDFFF {
				return 0x10000 + (result-0xD800)<<10 + (trail - 0xDC00), end
			}
		}
		return result, pos
	}
	switch c {
	case 'a':
		return 7, pos
	case 'b':
		return 8, pos
	case 'e':
		return 0x1B, pos
	case 'f':
		return 0xC, pos
	case 'n':
		return 0xA, pos
	case 'r':
		return 0xD, pos
	case 't':
		return 9, pos
	case 'v':
		return 0xB, pos
	case 'c':
		if pos < len(text) {
			return text[pos] & 0x1F, pos + 1
		}
	}
	return c, pos
}

func digit(c, base rune) rune {
	d := rune(-1)
	switch {
	case '0' <= c && c <= '9':
		d = c - '0'
	case 'a' <= c && c <= 'f':
		d = c - 'a' + 10
	case 'A' <= c && c <= 'F':
		d = c - 'A' + 10
	}
	if d >= base {
		return -1
	}
	return d
}
