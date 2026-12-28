package rbt

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// ParseError is an error in rules.
type ParseError struct {
	// Offset is the offset in code points of the rule with the error.
	Offset int
	// Rule is the start of the rule.
	Rule string
	Msg  string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s at offset %d in %q", e.Msg, e.Offset, e.Rule)
}

// The variables of the parser that stand-ins in patterns refer to,
// as ICU's UnicodeFunctor subclasses.
type (
	// matcherV is a StringMatcher: a segment if seg > 0.
	matcherV struct {
		pattern []rune
		seg     int
	}
	quantV struct {
		m        *matcherV
		min, max int
	}
	funcV struct {
		id     string
		filter *Set
		out    []rune
	}
)

// pRule is a rule as the parser builds it, with stand-ins.
type pRule struct {
	start       int // The offset of the rule.
	pattern     []rune
	ante, key   int
	anchorStart bool
	anchorEnd   bool
	output      []rune
	cursor      int
	segs        int
}

type parser struct {
	props Props
	dir   Direction
	rule  []rune

	vars                    []any
	varNames                map[string][]rune
	base, nextVar, varLimit rune
	dot                     rune

	segStandins  []rune
	segObjects   []*matcherV
	undefinedVar string
	depth        int // The nesting of parseSection.

	idBlocks [][]SingleID
	ruleSets [][]pRule
	cur      []pRule
	inData   bool
}

const (
	// The stand-ins for variables, as ICU's default variable range.
	varRangeStart = 0xF000
	varRangeEnd   = 0xF8FF

	// maxDepth limits the nesting of sets, segments, quantifiers and functions,
	// and maxPattern the elements of a pattern with its references written out.
	// ICU has no limits, but recurses endlessly on some references. The rules of
	// CLDR have at most 2 levels and 20 elements.
	maxDepth   = 100
	maxPattern = 1000
)

// Parse parses rules in the direction dir, as ICU's TransliteratorParser
// does, resolving property queries with props.
func Parse(rules string, dir Direction, props Props) (*Program, error) {
	p := &parser{
		props:    props,
		dir:      dir,
		rule:     []rune(strings.TrimPrefix(rules, string(rune(0xFEFF)))),
		varNames: make(map[string][]rune),
		dot:      -1,
	}
	return p.parse()
}

func (p *parser) errorf(start int, format string, args ...any) error {
	return &ParseError{
		Offset: start,
		Rule:   p.ruleAt(start),
		Msg:    fmt.Sprintf(format, args...),
	}
}

// ruleAt returns the start of the rule at offset start.
func (p *parser) ruleAt(start int) string {
	end := min(start+40, len(p.rule))
	if i := slices.Index(p.rule[start:end], ';'); i >= 0 {
		end = start + i + 1
	}
	return string(p.rule[start:end])
}

func (p *parser) parse() (*Program, error) {
	text := p.rule
	parsingIDs := true
	var idBlock []SingleID
	var filter *Set
	filterOffset, ruleCount := -1, 0
	for pos := 0; pos < len(text); {
		c := text[pos]
		pos++
		if IsPatternWhiteSpace(c) {
			continue
		}
		if c == '#' {
			i := slices.Index(text[pos:], '\n')
			if i < 0 {
				break
			}
			pos += i + 1
			continue
		}
		if c == ';' {
			continue
		}
		ruleCount++
		pos--
		if pos+3 <= len(text) && text[pos] == ':' && text[pos+1] == ':' {
			pos += 2
			for pos < len(text) && IsPatternWhiteSpace(text[pos]) {
				pos++
			}
			if !parsingIDs {
				p.endData()
				parsingIDs = true
			}
			q := pos
			if single, ok := parseSingleID(text, &q, p.dir, p.props); ok && q != pos &&
				parseChar(text, &q, ';') {
				if p.dir == Forward {
					idBlock = append(idBlock, single)
				} else {
					idBlock = append([]SingleID{single}, idBlock...)
				}
			} else {
				f, withParens := parseGlobalFilter(text, &q, -1, p.props)
				if f == nil {
					return nil, p.errorf(pos, "invalid ID")
				}
				if parseChar(text, &q, ';') && (p.dir == Forward) == (withParens == 0) {
					if filter != nil {
						return nil, p.errorf(pos, "multiple compound filters")
					}
					filter, filterOffset = f, ruleCount
				}
			}
			pos = q
			continue
		}
		if parsingIDs {
			p.addIDBlock(idBlock)
			idBlock = nil
			parsingIDs = false
			p.inData = true
			p.cur = nil
			p.base = varRangeStart
			if len(p.ruleSets) == 0 {
				p.nextVar, p.varLimit = varRangeStart, varRangeEnd+1
			}
		}
		var err error
		if end, ok := p.parsePragma(pos); ok {
			pos = end
		} else if pos, err = p.parseRule(pos); err != nil {
			return nil, err
		}
	}
	if parsingIDs && len(idBlock) > 0 {
		p.addIDBlock(idBlock)
	} else if !parsingIDs {
		p.endData()
	}
	if filter != nil && (p.dir == Forward && filterOffset != 1 ||
		p.dir == Reverse && filterOffset != ruleCount) {
		return nil, p.errorf(0, "misplaced compound filter")
	}
	prog := &Program{Filter: filter}
	if len(p.idBlocks) == 1 && len(p.idBlocks[0]) == 0 {
		p.idBlocks = nil
	}
	prog.IDBlocks = p.idBlocks
	for _, rules := range p.ruleSets {
		if err := p.checkMasks(rules); err != nil {
			return nil, err
		}
		set := make([]Rule, len(rules))
		for i := range rules {
			r, err := p.convert(&rules[i])
			if err != nil {
				return nil, err
			}
			set[i] = r
		}
		prog.RuleSets = append(prog.RuleSets, set)
	}
	return prog, nil
}

func (p *parser) addIDBlock(ids []SingleID) {
	if p.dir == Forward {
		p.idBlocks = append(p.idBlocks, ids)
	} else {
		p.idBlocks = append([][]SingleID{ids}, p.idBlocks...)
	}
}

func (p *parser) endData() {
	if !p.inData {
		return
	}
	if p.dir == Forward {
		p.ruleSets = append(p.ruleSets, p.cur)
	} else {
		p.ruleSets = append([][]pRule{p.cur}, p.ruleSets...)
	}
	p.cur, p.inData = nil, false
}

// parsePragma parses "use variable range 0xE000 0xEFFF;" and the pragmas
// that ICU accepts and ignores.
func (p *parser) parsePragma(pos int) (int, bool) {
	text := p.rule
	if pos+4 > len(text) || string(text[pos:pos+3]) != "use" ||
		!IsPatternWhiteSpace(text[pos+3]) {
		return pos, false
	}
	end := slices.Index(text[pos:], ';')
	if end < 0 {
		return pos, false
	}
	fields := strings.Fields(string(text[pos+3 : pos+end]))
	switch {
	case len(fields) == 4 && fields[0] == "variable" && fields[1] == "range":
		var lo, hi rune
		if _, err := fmt.Sscan(fields[2]+" "+fields[3], &lo, &hi); err != nil ||
			lo > hi || lo < 0 || hi > 0xFFFF {
			return pos, false
		}
		p.base = lo
		if len(p.ruleSets) == 0 {
			p.nextVar, p.varLimit = lo, hi+1
		}
	case len(fields) == 3 && fields[0] == "maximum" && fields[1] == "backup":
	case len(fields) == 2 && (fields[0] == "nfd" || fields[0] == "nfc") &&
		fields[1] == "rules":
	default:
		return pos, false
	}
	return pos + end + 1, true
}

func (p *parser) checkVariableRange(c rune) bool {
	return c < p.base || c >= p.varLimit
}

func (p *parser) standIn(v any) (rune, error) {
	if p.nextVar >= p.varLimit {
		return 0, errors.New("variable range exhausted")
	}
	p.vars = append(p.vars, v)
	p.nextVar++
	return p.nextVar - 1, nil
}

func (p *parser) lookupVar(c rune) (any, bool) {
	i := int(c - p.base)
	if i >= 0 && i < len(p.vars) {
		return p.vars[i], true
	}
	return nil, false
}

func (p *parser) segmentStandIn(seg int) (rune, error) {
	empty := p.base - 1
	for len(p.segStandins) < seg {
		p.segStandins = append(p.segStandins, empty)
	}
	c := p.segStandins[seg-1]
	if c == empty {
		var err error
		if c, err = p.standIn(nil); err != nil {
			return 0, err
		}
		p.segStandins[seg-1] = c
	}
	return c, nil
}

func (p *parser) setSegment(seg int, m *matcherV) error {
	for len(p.segObjects) < seg {
		p.segObjects = append(p.segObjects, nil)
	}
	c, err := p.segmentStandIn(seg)
	if err != nil {
		return err
	}
	i := int(c - p.base)
	if p.segObjects[seg-1] != nil || p.vars[i] != nil {
		return errors.New("internal error")
	}
	p.segObjects[seg-1] = m
	p.vars[i] = m
	return nil
}

func (p *parser) dotStandIn() (rune, error) {
	if p.dot < 0 {
		s, err := ParseSetString(`[^[:Zp:][:Zl:]\r\n$]`, p.props)
		if err != nil {
			return 0, err
		}
		if p.dot, err = p.standIn(s); err != nil {
			return 0, err
		}
	}
	return p.dot, nil
}

// LookupSet implements Symbols.
func (p *parser) LookupSet(name string) *Set {
	value, ok := p.varNames[name]
	if !ok || len(value) != 1 {
		return nil
	}
	v, _ := p.lookupVar(value[0])
	s, _ := v.(*Set)
	return s
}

// Lookup implements Symbols.
func (p *parser) Lookup(name string) ([]rune, bool) {
	value, ok := p.varNames[name]
	return value, ok
}

// half is a side of a rule, as ICU's RuleHalf.
type half struct {
	text                   []rune
	cursor                 int
	ante, post             int
	cursorOffset           int
	cursorOffsetPos        int
	anchorStart, anchorEnd bool
	nextSegment            int
}

func newHalf() *half {
	return &half{cursor: -1, ante: -1, post: -1, nextSegment: 1}
}

const (
	halfEnders   = "=><←→↔;"
	illegalTop   = ")"
	illegalSeg   = "{}|@"
	illegalFunc  = "^(.*+?{}|@"
	operators    = "=><←→↔"
	opForward    = '>'
	opReverse    = '<'
	opBoth       = '~' // stands for <> and ↔
	opDefinition = '='
)

func (p *parser) parseHalf(h *half, pos int) (int, error) {
	start := pos
	pos, err := p.parseSection(h, pos, &h.text, illegalTop, false)
	if err != nil {
		return pos, err
	}
	if h.cursorOffset > 0 && h.cursor != h.cursorOffsetPos {
		return pos, p.errorf(start, "misplaced cursor offset")
	}
	return pos, nil
}

// parseSection ports ICU's RuleHalf::parseSection.
func (p *parser) parseSection(
	h *half, pos int, buf *[]rune, illegal string, isSegment bool,
) (int, error) {
	text := p.rule
	start := pos
	if p.depth > maxDepth {
		return pos, p.errorf(start, "nested too deeply")
	}
	p.depth++
	defer func() { p.depth-- }()
	quoteStart, quoteLimit := -1, -1
	varStart, varLimit := -1, -1
	bufStart := len(*buf)
	for pos < len(text) {
		c := text[pos]
		pos++
		if IsPatternWhiteSpace(c) {
			continue
		}
		if strings.ContainsRune(halfEnders, c) {
			if isSegment {
				return pos, p.errorf(start, "unclosed segment")
			}
			break
		}
		if h.anchorEnd {
			return pos, p.errorf(start, "malformed variable reference")
		}
		if ResemblesSet(text, pos-1) {
			s, end, err := ParseSet(text, pos-1, p.props, p)
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			c, err := p.standIn(s)
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = append(*buf, c)
			pos = end
			continue
		}
		if c == '\\' {
			if pos == len(text) {
				return pos, p.errorf(start, "trailing backslash")
			}
			e, end := Unescape(text, pos)
			if e < 0 {
				return pos, p.errorf(start, "malformed escape")
			}
			pos = end
			if !p.checkVariableRange(e) {
				return pos, p.errorf(start, "variable range overlap")
			}
			*buf = append(*buf, e)
			continue
		}
		if c == '\'' {
			iq := slices.Index(text[pos:], '\'')
			if iq == 0 {
				*buf = append(*buf, c)
				pos++
				continue
			}
			quoteStart = len(*buf)
			for {
				if iq < 0 {
					return pos, p.errorf(start, "unterminated quote")
				}
				*buf = append(*buf, text[pos:pos+iq]...)
				pos += iq + 1
				if pos < len(text) && text[pos] == '\'' {
					iq = slices.Index(text[pos+1:], '\'')
					if iq >= 0 {
						iq++
					}
				} else {
					break
				}
			}
			quoteLimit = len(*buf)
			for _, q := range (*buf)[quoteStart:quoteLimit] {
				if !p.checkVariableRange(q) {
					return pos, p.errorf(start, "variable range overlap")
				}
			}
			continue
		}
		if !p.checkVariableRange(c) {
			return pos, p.errorf(start, "variable range overlap")
		}
		if strings.ContainsRune(illegal, c) {
			return pos, p.errorf(start, "illegal character %q", c)
		}
		switch c {
		case '^':
			if len(*buf) != 0 || h.anchorStart {
				return pos, p.errorf(start, "misplaced anchor start")
			}
			h.anchorStart = true
		case '(':
			segStart := len(*buf)
			seg := h.nextSegment
			h.nextSegment++
			var err error
			if pos, err = p.parseSection(h, pos, buf, illegalSeg, true); err != nil {
				return pos, err
			}
			m := &matcherV{pattern: slices.Clone((*buf)[segStart:]), seg: seg}
			if err := p.setSegment(seg, m); err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = (*buf)[:segStart]
			c, err := p.segmentStandIn(seg)
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = append(*buf, c)
		case '&', '∆':
			q := pos
			sp := parseFilterID(text, &q, true, p.props)
			if sp == nil || !parseChar(text, &q, '(') {
				return pos, p.errorf(start, "invalid function")
			}
			single := specsToID(sp, Forward)
			segStart := len(*buf)
			var err error
			if pos, err = p.parseSection(h, q, buf, illegalFunc, true); err != nil {
				return pos, err
			}
			f := &funcV{
				id:     single.Basic,
				filter: sp.filterSet,
				out:    slices.Clone((*buf)[segStart:]),
			}
			*buf = (*buf)[:segStart]
			c, err := p.standIn(f)
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = append(*buf, c)
		case '$':
			if pos == len(text) {
				h.anchorEnd = true
				break
			}
			if d := text[pos]; '1' <= d && d <= '9' {
				n := 0
				for pos < len(text) && '0' <= text[pos] && text[pos] <= '9' {
					n = n*10 + int(text[pos]-'0')
					pos++
					if n > 1<<20 {
						return pos, p.errorf(start, "undefined segment reference")
					}
				}
				c, err := p.segmentStandIn(n)
				if err != nil {
					return pos, p.errorf(start, "%v", err)
				}
				*buf = append(*buf, c)
				break
			}
			name, end := parseReference(text, pos)
			if name == "" {
				h.anchorEnd = true
				break
			}
			pos = end
			varStart = len(*buf)
			if value, ok := p.varNames[name]; ok {
				*buf = append(*buf, value...)
				if len(*buf) > maxPattern {
					return pos, p.errorf(start, "pattern too long")
				}
			} else {
				if p.undefinedVar != "" || p.nextVar >= p.varLimit {
					return pos, p.errorf(start, "undefined variable $%s", name)
				}
				p.undefinedVar = name
				p.varLimit--
				*buf = append(*buf, p.varLimit)
			}
			varLimit = len(*buf)
		case '.':
			d, err := p.dotStandIn()
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = append(*buf, d)
		case '*', '+', '?':
			if isSegment && len(*buf) == bufStart {
				return pos, p.errorf(start, "misplaced quantifier")
			}
			var qstart, qlimit int
			switch len(*buf) {
			case quoteLimit:
				qstart, qlimit = quoteStart, quoteLimit
			case varLimit:
				qstart, qlimit = varStart, varLimit
			default:
				qstart, qlimit = len(*buf)-1, len(*buf)
			}
			if qstart < 0 {
				return pos, p.errorf(start, "misplaced quantifier")
			}
			m := &matcherV{pattern: slices.Clone((*buf)[qstart:qlimit])}
			q := &quantV{m: m, min: 0, max: -1}
			switch c {
			case '+':
				q.min = 1
			case '?':
				q.max = 1
			}
			*buf = (*buf)[:qstart]
			s, err := p.standIn(q)
			if err != nil {
				return pos, p.errorf(start, "%v", err)
			}
			*buf = append(*buf, s)
		case ')':
			return pos, nil
		case '{':
			if h.ante >= 0 {
				return pos, p.errorf(start, "multiple ante contexts")
			}
			h.ante = len(*buf)
		case '}':
			if h.post >= 0 {
				return pos, p.errorf(start, "multiple post contexts")
			}
			h.post = len(*buf)
		case '|':
			if h.cursor >= 0 {
				return pos, p.errorf(start, "multiple cursors")
			}
			h.cursor = len(*buf)
		case '@':
			switch {
			case h.cursorOffset < 0:
				if len(*buf) > 0 {
					return pos, p.errorf(start, "misplaced cursor offset")
				}
				h.cursorOffset--
			case h.cursorOffset > 0:
				if len(*buf) != h.cursorOffsetPos || h.cursor >= 0 {
					return pos, p.errorf(start, "misplaced cursor offset")
				}
				h.cursorOffset++
			case h.cursor == 0 && len(*buf) == 0:
				h.cursorOffset = -1
			case h.cursor < 0:
				h.cursorOffsetPos = len(*buf)
				h.cursorOffset = 1
			default:
				return pos, p.errorf(start, "misplaced cursor offset")
			}
		default:
			if 0x21 <= c && c <= 0x7E && !isAlnum(c) {
				return pos, p.errorf(start, "unquoted special %q", c)
			}
			*buf = append(*buf, c)
		}
	}
	return pos, nil
}

// parseRule ports ICU's TransliteratorParser::parseRule.
func (p *parser) parseRule(pos int) (int, error) {
	text := p.rule
	start := pos
	p.segStandins = p.segStandins[:0]
	p.segObjects = p.segObjects[:0]
	left, right := newHalf(), newHalf()
	p.undefinedVar = ""
	pos, err := p.parseHalf(left, pos)
	if err != nil {
		return pos, err
	}
	if pos == len(text) || !strings.ContainsRune(operators, text[pos-1]) {
		return pos, p.errorf(start, "missing operator")
	}
	op := text[pos-1]
	if op == opReverse && pos < len(text) && text[pos] == opForward {
		pos++
		op = opBoth
	}
	switch op {
	case '→':
		op = opForward
	case '←':
		op = opReverse
	case '↔':
		op = opBoth
	}
	if pos, err = p.parseHalf(right, pos); err != nil {
		return pos, err
	}
	if pos < len(text) && text[pos-1] != ';' {
		return pos, p.errorf(start, "unquoted special")
	}
	if op == opDefinition {
		if p.undefinedVar == "" {
			return pos, p.errorf(start, "bad variable definition")
		}
		if len(left.text) != 1 || left.text[0] != p.varLimit ||
			left.anchorStart || left.anchorEnd || right.anchorStart || right.anchorEnd {
			return pos, p.errorf(start, "malformed variable definition")
		}
		p.varNames[p.undefinedVar] = slices.Clone(right.text)
		p.varLimit++
		return pos, nil
	}
	if p.undefinedVar != "" {
		return pos, p.errorf(start, "undefined variable $%s", p.undefinedVar)
	}
	if len(p.segStandins) > len(p.segObjects) {
		return pos, p.errorf(start, "undefined segment reference")
	}
	if op != opBoth && (p.dir == Forward) != (op == opForward) {
		return pos, nil
	}
	if p.dir == Reverse {
		left, right = right, left
	}
	if op == opBoth {
		if right.post >= 0 {
			right.text = right.text[:right.post]
		}
		if right.ante >= 0 {
			// The contexts may be in the wrong order, as in a <> } b {.
			right.text = right.text[min(right.ante, len(right.text)):]
		}
		right.ante, right.post = -1, -1
		right.anchorStart, right.anchorEnd = false, false
		left.cursor, left.cursorOffset = -1, 0
	}
	if left.ante < 0 {
		left.ante = 0
	}
	if left.post < 0 {
		left.post = len(left.text)
	}
	if right.ante >= 0 || right.post >= 0 || left.cursor >= 0 ||
		right.cursorOffset != 0 && right.cursor < 0 ||
		right.anchorStart || right.anchorEnd || !p.isValid(left.text, true) ||
		!p.isValid(right.text, false) || left.ante > left.post {
		return pos, p.errorf(start, "malformed rule")
	}
	size := 0
	if err := p.checkPattern(left.text, 0, &size); err != nil {
		return pos, p.errorf(start, "%v", err)
	}
	cursor := right.cursor
	if cursor < 0 {
		cursor = len(right.text)
	}
	p.cur = append(p.cur, pRule{
		start:       start,
		pattern:     slices.Clone(left.text),
		ante:        left.ante,
		key:         left.post - left.ante,
		anchorStart: left.anchorStart,
		anchorEnd:   left.anchorEnd,
		output:      slices.Clone(right.text),
		cursor:      cursor + right.cursorOffset,
		segs:        len(p.segObjects),
	})
	return pos, nil
}

// checkPattern fails if text exceeds maxDepth, as segments that refer to
// themselves do, such as (a $1), or adds more than maxPattern elements to size.
func (p *parser) checkPattern(text []rune, depth int, size *int) error {
	if depth > maxDepth {
		return errors.New("circular or too deeply nested segments")
	}
	if *size += len(text); *size > maxPattern {
		return errors.New("pattern too long")
	}
	for _, c := range text {
		v, _ := p.lookupVar(c)
		var m *matcherV
		switch v := v.(type) {
		case *matcherV:
			m = v
		case *quantV:
			m = v.m
		default:
			continue
		}
		if err := p.checkPattern(m.pattern, depth+1, size); err != nil {
			return err
		}
	}
	return nil
}

// isValid reports whether the stand-ins of text match, for input, or
// replace, for output.
func (p *parser) isValid(text []rune, input bool) bool {
	for _, c := range text {
		v, ok := p.lookupVar(c)
		if !ok {
			continue
		}
		switch v.(type) {
		case *Set, *quantV:
			if !input {
				return false
			}
		case *matcherV:
		case *funcV:
			if input {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (p *parser) convert(r *pRule) (Rule, error) {
	var err error
	out := Rule{
		AnchorStart: r.anchorStart, AnchorEnd: r.anchorEnd,
		Cursor: r.cursor, Segments: r.segs,
	}
	if out.Ante, err = p.pattern(r.pattern[:r.ante]); err != nil {
		return out, err
	}
	if out.Key, err = p.pattern(r.pattern[r.ante : r.ante+r.key]); err != nil {
		return out, err
	}
	if out.Post, err = p.pattern(r.pattern[r.ante+r.key:]); err != nil {
		return out, err
	}
	out.Output, err = p.output(r.output)
	return out, err
}

func (p *parser) pattern(text []rune) ([]Elem, error) {
	var elems []Elem
	var lit []rune
	flush := func() {
		if len(lit) > 0 {
			elems = append(elems, Elem{Kind: ElemString, Str: string(lit)})
			lit = lit[:0]
		}
	}
	for _, c := range text {
		v, ok := p.lookupVar(c)
		if !ok {
			lit = append(lit, c)
			continue
		}
		flush()
		switch v := v.(type) {
		case *Set:
			elems = append(elems, Elem{Kind: ElemSet, Set: v})
		case *matcherV:
			sub, err := p.pattern(v.pattern)
			if err != nil {
				return nil, err
			}
			elems = append(elems, Elem{Kind: ElemSegment, Seg: v.seg, Sub: sub})
		case *quantV:
			sub, err := p.pattern(v.m.pattern)
			if err != nil {
				return nil, err
			}
			elems = append(elems, Elem{Kind: ElemQuant, Min: v.min, Max: v.max, Sub: sub})
		default:
			return nil, fmt.Errorf("rbt: bad stand-in %U", c)
		}
	}
	flush()
	return elems, nil
}

func (p *parser) output(text []rune) ([]Part, error) {
	var parts []Part
	var lit []rune
	flush := func() {
		if len(lit) > 0 {
			parts = append(parts, Part{Str: string(lit)})
			lit = lit[:0]
		}
	}
	for _, c := range text {
		v, ok := p.lookupVar(c)
		if !ok {
			lit = append(lit, c)
			continue
		}
		flush()
		switch v := v.(type) {
		case *matcherV:
			parts = append(parts, Part{Seg: v.seg})
		case *funcV:
			arg, err := p.output(v.out)
			if err != nil {
				return nil, err
			}
			parts = append(parts, Part{Func: &Func{ID: v.id, Filter: v.filter, Arg: arg}})
		default:
			return nil, fmt.Errorf("rbt: bad stand-in %U", c)
		}
	}
	flush()
	return parts, nil
}

// checkMasks reports rules that earlier rules mask, as ICU's
// TransliterationRuleSet::freeze does for the rules in each bucket of its
// index.
func (p *parser) checkMasks(rules []pRule) error {
	var bucket []int
	for v := range 256 {
		bucket = bucket[:0]
		for i := range rules {
			if p.matchesIndex(&rules[i], v) {
				bucket = append(bucket, i)
			}
		}
		for j := 0; j < len(bucket); j++ {
			for k := j + 1; k < len(bucket); k++ {
				r1, r2 := &rules[bucket[j]], &rules[bucket[k]]
				if masks(r1, r2) {
					return p.errorf(r2.start, "masked by %q", p.ruleAt(r1.start))
				}
			}
		}
	}
	return nil
}

// matchesIndex reports whether ICU puts r in the bucket v of its index.
func (p *parser) matchesIndex(r *pRule, v int) bool {
	if r.ante == len(r.pattern) {
		return true
	}
	return p.matcherIndex(r.pattern[r.ante:], v)
}

func (p *parser) matcherIndex(pattern []rune, v int) bool {
	if len(pattern) == 0 {
		return true
	}
	c := pattern[0]
	f, ok := p.lookupVar(c)
	if !ok {
		return int(c&0xFF) == v
	}
	switch f := f.(type) {
	case *Set:
		return setMatchesIndex(f, v)
	case *matcherV:
		return p.matcherIndex(f.pattern, v)
	case *quantV:
		return f.min == 0 || p.matcherIndex(f.m.pattern, v)
	}
	return true
}

// setMatchesIndex ports ICU's UnicodeSet::matchesIndexValue.
func setMatchesIndex(s *Set, v int) bool {
	vr := rune(v)
	for i := 0; i < len(s.Ranges); i += 2 {
		lo, hi := s.Ranges[i], s.Ranges[i+1]
		if lo&^0xFF == hi&^0xFF {
			if lo&0xFF <= vr && vr <= hi&0xFF {
				return true
			}
		} else if lo&0xFF <= vr || vr <= hi&0xFF {
			return true
		}
	}
	for _, str := range s.Strings {
		c, n := utf8.DecodeRuneInString(str)
		if n > 0 && c&0xFF == vr {
			return true
		}
	}
	return false
}

// masks ports ICU's TransliterationRule::masks.
func masks(r1, r2 *pRule) bool {
	n := len(r1.pattern)
	left, left2 := r1.ante, r2.ante
	right, right2 := n-left, len(r2.pattern)-left2
	if left == left2 && right == right2 && r1.key <= r2.key &&
		regionMatches(r2.pattern, 0, r1.pattern) {
		return r1.anchorStart == r2.anchorStart && r1.anchorEnd == r2.anchorEnd ||
			!r1.anchorStart && !r1.anchorEnd || r2.anchorStart && r2.anchorEnd
	}
	return left <= left2 && (right < right2 || right == right2 && r1.key <= r2.key) &&
		regionMatches(r2.pattern, left2-left, r1.pattern)
}

func regionMatches(s []rune, offset int, prefix []rune) bool {
	return offset >= 0 && offset+len(prefix) <= len(s) &&
		slices.Equal(s[offset:offset+len(prefix)], prefix)
}

// isAlnum reports whether c is an ASCII letter or digit.
func isAlnum(c rune) bool {
	return '0' <= c && c <= '9' || 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z'
}
