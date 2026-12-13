package ldmlkeyboard

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The instructions of a compiled pattern, op | arg<<opBits,
// which match forward with backtracking.
const (
	opChar      = iota // Match the element arg.
	opClass            // Match an element in class arg.
	opAny              // Match a code point.
	opAnyMarker        // Match a marker.
	opStart            // Match the start of the context.
	opSplit            // Continue, or else at arg.
	opJmp              // Continue at arg.
	opSave             // Save the position in slot arg.
	opMatch
	opBits = 4
)

type nodeKind uint8

const (
	nodeLit nodeKind = iota
	nodeClass
	nodeAny
	nodeAnyMarker
	nodeStart
	nodeSeq
	nodeAlt
	nodeGroup
	nodeRepeat
)

// node is a node of the syntax tree of a pattern.
type node struct {
	kind     nodeKind
	elems    []rune  // nodeLit.
	class    int     // nodeClass.
	subs     []*node // nodeSeq and nodeAlt.
	group    int     // nodeGroup: the capture group, or 0 if it captures none.
	set      string  // nodeGroup: the set variable that it matches, if any.
	min, max int     // nodeRepeat of subs[0].
}

// class is a character class of a pattern, which matches elements in ranges,
// or code points outside them if negated.
type class struct {
	negate bool
	ranges ranges
}

// pattern is a compiled transform pattern.
type pattern struct {
	prog     []uint32
	min, max int // The number of elements that it matches.
	// groupSets holds the set of each capture group that holds just a set
	// variable.
	groupSets [10]string
	groups    int
}

// patternParser parses the from attribute of a transform, which has the
// [syntax] of transform-from-required.abnf.
//
// [syntax]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#regex-like-syntax
type patternParser struct {
	b       *builder
	s       string
	p       pattern
	capture bool // In a capture group.
}

func (b *builder) compilePattern(s string) (*pattern, error) {
	if strings.ContainsAny(s, "*+") && !escapedOnly(s, "*+") {
		return nil, fmt.Errorf("pattern %q has an unbounded quantifier", s)
	}
	p := &patternParser{b: b, s: s}
	n, err := p.alt()
	if err == nil && p.s != "" {
		err = fmt.Errorf("unexpected %q", p.s)
	}
	if err != nil {
		return nil, fmt.Errorf("pattern %q: %w", s, err)
	}
	p.p.min, p.p.max = n.lengths()
	if p.p.min == 0 {
		return nil, fmt.Errorf("pattern %q may match nothing", s)
	}
	p.p.prog = append(compile(nil, n), opMatch)
	return &p.p, nil
}

// escapedOnly reports whether each of chars in s follows a backslash.
func escapedOnly(s, chars string) bool {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			i++
		case strings.IndexByte(chars, s[i]) >= 0:
			return false
		}
	}
	return true
}

func (p *patternParser) alt() (*node, error) {
	var alts []*node
	for {
		n, err := p.seq()
		if err != nil {
			return nil, err
		}
		alts = append(alts, n)
		if !strings.HasPrefix(p.s, "|") {
			break
		}
		p.s = p.s[1:]
	}
	if len(alts) == 1 {
		return alts[0], nil
	}
	return &node{kind: nodeAlt, subs: alts}, nil
}

func (p *patternParser) seq() (*node, error) {
	seq := &node{kind: nodeSeq}
	for p.s != "" && p.s[0] != '|' && p.s[0] != ')' {
		n, err := p.atom()
		if err != nil {
			return nil, err
		}
		if n, err = p.quantifier(n); err != nil {
			return nil, err
		}
		// Join literals, so that they normalize together.
		if last := len(seq.subs) - 1; last >= 0 && n.kind == nodeLit &&
			seq.subs[last].kind == nodeLit {
			seq.subs[last].elems = append(seq.subs[last].elems, n.elems...)
			continue
		}
		seq.subs = append(seq.subs, n)
	}
	if len(seq.subs) == 0 {
		return nil, errors.New("empty alternative")
	}
	for _, n := range seq.subs {
		if n.kind == nodeLit {
			n.elems = p.b.nfd(n.elems)
		}
	}
	return seq, nil
}

func (p *patternParser) quantifier(n *node) (*node, error) {
	lo, hi := 0, 0
	switch {
	case strings.HasPrefix(p.s, "?"):
		lo, hi = 0, 1
		p.s = p.s[1:]
	case strings.HasPrefix(p.s, "{"):
		q := p.s
		if len(q) < 5 || !isDigit(q[1]) || q[2] != ',' || !isDigit(q[3]) || q[4] != '}' {
			return nil, fmt.Errorf("bad quantifier at %q", q)
		}
		lo, hi = int(q[1]-'0'), int(q[3]-'0')
		if hi < lo || hi < 1 {
			return nil, fmt.Errorf("bad quantifier %s", q[:5])
		}
		p.s = q[5:]
	default:
		return n, nil
	}
	if n.kind == nodeStart {
		return nil, errors.New("quantified ^")
	}
	return &node{kind: nodeRepeat, subs: []*node{n}, min: lo, max: hi}, nil
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func (p *patternParser) atom() (*node, error) {
	s := p.s
	switch s[0] {
	case '^':
		p.s = s[1:]
		return &node{kind: nodeStart}, nil
	case '.':
		p.s = s[1:]
		return &node{kind: nodeAny}, nil
	case '(':
		return p.group()
	case '[':
		r, rest, err := p.classSet(s[1:])
		if err != nil {
			return nil, err
		}
		p.s = rest
		return &node{kind: nodeClass, class: p.b.class(r)}, nil
	case '?', '{', '}', ']', '*', '+':
		return nil, fmt.Errorf("unexpected %q", s)
	case '$':
		return p.variable()
	case '\\':
		return p.escape()
	}
	c, size := utf8.DecodeRuneInString(s)
	if c == utf8.RuneError && size == 1 {
		return nil, errors.New("invalid UTF-8")
	}
	p.s = s[size:]
	return &node{kind: nodeLit, elems: []rune{c}}, nil
}

func (p *patternParser) group() (*node, error) {
	g := &node{kind: nodeGroup}
	if rest, ok := strings.CutPrefix(p.s, "(?:"); ok {
		p.s = rest
	} else {
		if p.capture {
			return nil, errors.New("nested capture groups")
		}
		if p.p.groups == 9 {
			return nil, errors.New("more than 9 capture groups")
		}
		p.p.groups++
		g.group = p.p.groups
		p.s = p.s[1:]
		p.capture = true
		defer func() { p.capture = false }()
	}
	body, err := p.alt()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(p.s, ")") {
		return nil, errors.New("missing )")
	}
	p.s = p.s[1:]
	// A capture group that holds just $[set] may map to another set.
	if g.group != 0 && body.kind == nodeSeq && len(body.subs) == 1 &&
		body.subs[0].set != "" {
		p.p.groupSets[g.group] = body.subs[0].set
	}
	g.subs = []*node{body}
	return g, nil
}

func (p *patternParser) variable() (*node, error) {
	if body, rest, ok := cutBraced(p.s, "${"); ok {
		str, ok := p.b.vars.strings[body]
		if !ok {
			return nil, fmt.Errorf("unknown string ${%s}", body)
		}
		p.s = rest
		return &node{kind: nodeLit, elems: slices.Clone(str)}, nil
	}
	if body, rest, ok := cutBracketed(p.s, "$["); ok {
		p.s = rest
		if r, ok := p.b.vars.usets[body]; ok {
			return &node{kind: nodeClass, class: p.b.class(class{ranges: r})}, nil
		}
		set, ok := p.b.vars.sets[body]
		if !ok {
			return nil, fmt.Errorf("unknown set $[%s]", body)
		}
		alt := &node{kind: nodeAlt}
		for _, item := range set {
			alt.subs = append(alt.subs, &node{kind: nodeLit, elems: p.b.nfd(item)})
		}
		return &node{kind: nodeGroup, set: body, subs: []*node{alt}}, nil
	}
	return nil, fmt.Errorf("bad variable at %q", p.s)
}

// fixedClasses holds the fixed character classes, with negated ones in
// uppercase.
var fixedClasses = map[byte]ranges{
	's': {
		'\t', '\r', ' ', ' ', 0xa0, 0xa0, 0x1680, 0x1680, 0x2000, 0x200a,
		0x2028, 0x2029, 0x202f, 0x202f, 0x205f, 0x205f, 0x3000, 0x3000, 0xfeff, 0xfeff,
	},
	'd': {'0', '9'},
	'w': {'0', '9', 'A', 'Z', '_', '_', 'a', 'z'},
}

// escapes holds the characters of the escapes \t, \r, \n, \f and \v.
var escapes = map[byte]rune{'t': '\t', 'r': '\r', 'n': '\n', 'f': '\f', 'v': '\v'}

func (p *patternParser) escape() (*node, error) {
	if body, rest, ok := cutBraced(p.s, `\u{`); ok {
		cps, err := parseHex(body)
		if err != nil || len(cps) == 0 {
			return nil, fmt.Errorf("bad escape \\u{%s}", body)
		}
		p.s = rest
		return &node{kind: nodeLit, elems: cps}, nil
	}
	if body, rest, ok := cutBraced(p.s, `\m{`); ok {
		p.s = rest
		if body == "." {
			return &node{kind: nodeAnyMarker}, nil
		}
		m, err := p.b.vars.marker(body)
		if err != nil {
			return nil, err
		}
		return &node{kind: nodeLit, elems: []rune{m}}, nil
	}
	if len(p.s) < 2 {
		return nil, errors.New("trailing backslash")
	}
	c := p.s[1]
	p.s = p.s[2:]
	if r, ok := fixedClasses[c]; ok {
		return &node{kind: nodeClass, class: p.b.class(class{ranges: r})}, nil
	}
	if r, ok := fixedClasses[c+'a'-'A']; ok && 'A' <= c && c <= 'Z' {
		c := class{negate: true, ranges: r}
		return &node{kind: nodeClass, class: p.b.class(c)}, nil
	}
	if r, ok := escapes[c]; ok {
		return &node{kind: nodeLit, elems: []rune{r}}, nil
	}
	if strings.IndexByte(`.()?[\]{}*/^+|$`, c) >= 0 {
		return &node{kind: nodeLit, elems: []rune{rune(c)}}, nil
	}
	return nil, fmt.Errorf("bad escape \\%c", c)
}

// classSet parses a character class after its [.
func (p *patternParser) classSet(s string) (class, string, error) {
	var c class
	if rest, ok := strings.CutPrefix(s, "^"); ok {
		c.negate, s = true, rest
	}
	for {
		if s == "" {
			return c, s, errors.New("missing ]")
		}
		if s[0] == ']' {
			if len(c.ranges) == 0 {
				return c, s, errors.New("empty class")
			}
			c.ranges = c.ranges.normalize()
			return c, s[1:], nil
		}
		if body, rest, ok := cutBraced(s, `\m{`); ok {
			if body == "." {
				c.ranges = append(c.ranges, markerBase, toGroup-1)
			} else {
				m, err := p.b.vars.marker(body)
				if err != nil {
					return c, s, err
				}
				c.ranges = append(c.ranges, m, m)
			}
			s = rest
			continue
		}
		lo, rest, err := classChar(s)
		if err != nil {
			return c, s, err
		}
		hi := lo
		if strings.HasPrefix(rest, "-") && !strings.HasPrefix(rest, "-]") {
			if hi, rest, err = classChar(rest[1:]); err != nil {
				return c, s, err
			}
			if hi < lo {
				return c, s, fmt.Errorf("reverse range at %q", s)
			}
		}
		c.ranges = append(c.ranges, lo, hi)
		s = rest
	}
}

// classChar returns the code point at the start of s in a character class.
func classChar(s string) (rune, string, error) {
	if body, rest, ok := cutBraced(s, `\u{`); ok {
		cps, err := parseHex(body)
		if err != nil || len(cps) != 1 {
			return 0, s, fmt.Errorf("bad escape \\u{%s}", body)
		}
		return cps[0], rest, nil
	}
	if s[0] == '\\' {
		if len(s) < 2 {
			return 0, s, errors.New("trailing backslash")
		}
		if r, ok := escapes[s[1]]; ok {
			return r, s[2:], nil
		}
		if strings.IndexByte(`.()?[\]{}*/^+|$-`, s[1]) < 0 {
			return 0, s, fmt.Errorf("bad escape \\%c in a class", s[1])
		}
		return rune(s[1]), s[2:], nil
	}
	c, size := utf8.DecodeRuneInString(s)
	if c == utf8.RuneError && size == 1 {
		return 0, s, errors.New("invalid UTF-8")
	}
	return c, s[size:], nil
}

// lengths returns the least and greatest number of elements that n matches.
func (n *node) lengths() (lo, hi int) {
	switch n.kind {
	case nodeLit:
		return len(n.elems), len(n.elems)
	case nodeClass, nodeAny, nodeAnyMarker:
		return 1, 1
	case nodeStart:
		return 0, 0
	case nodeSeq:
		for _, s := range n.subs {
			l, h := s.lengths()
			lo, hi = lo+l, hi+h
		}
		return lo, hi
	case nodeAlt:
		lo = -1
		for _, s := range n.subs {
			l, h := s.lengths()
			if lo < 0 || l < lo {
				lo = l
			}
			hi = max(hi, h)
		}
		return lo, hi
	case nodeGroup:
		return n.subs[0].lengths()
	default: // nodeRepeat
		l, h := n.subs[0].lengths()
		return l * n.min, h * n.max
	}
}

// compile appends the instructions of n to prog.
func compile(prog []uint32, n *node) []uint32 {
	inst := func(op, arg int) uint32 { return uint32(op | arg<<opBits) }
	switch n.kind {
	case nodeLit:
		for _, c := range n.elems {
			prog = append(prog, inst(opChar, int(c)))
		}
	case nodeClass:
		prog = append(prog, inst(opClass, n.class))
	case nodeAny:
		prog = append(prog, inst(opAny, 0))
	case nodeAnyMarker:
		prog = append(prog, inst(opAnyMarker, 0))
	case nodeStart:
		prog = append(prog, inst(opStart, 0))
	case nodeSeq:
		for _, s := range n.subs {
			prog = compile(prog, s)
		}
	case nodeAlt:
		var jumps []int
		for i, s := range n.subs {
			if i == len(n.subs)-1 {
				prog = compile(prog, s)
				break
			}
			split := len(prog)
			prog = compile(append(prog, 0), s)
			jumps = append(jumps, len(prog))
			prog = append(prog, 0)
			prog[split] = inst(opSplit, len(prog))
		}
		for _, j := range jumps {
			prog[j] = inst(opJmp, len(prog))
		}
	case nodeGroup:
		if n.group > 0 {
			prog = append(prog, inst(opSave, 2*n.group))
		}
		prog = compile(prog, n.subs[0])
		if n.group > 0 {
			prog = append(prog, inst(opSave, 2*n.group+1))
		}
	case nodeRepeat:
		for range n.min {
			prog = compile(prog, n.subs[0])
		}
		var splits []int
		for range n.max - n.min {
			splits = append(splits, len(prog))
			prog = compile(append(prog, 0), n.subs[0])
		}
		for _, s := range splits {
			prog[s] = inst(opSplit, len(prog))
		}
	}
	return prog
}

// compileReplacement returns the elements of the to attribute s of
// a transform, which has the [syntax] of transform-to-required.abnf,
// with references to capture groups and mapped sets above [toGroup].
//
// [syntax]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#replacement-syntax
func (b *builder) compileReplacement(s string, p *pattern) ([]rune, error) {
	var r []rune
	for s != "" {
		switch {
		case strings.HasPrefix(s, "$$"), strings.HasPrefix(s, `\$`):
			r, s = append(r, '$'), s[2:]
		case strings.HasPrefix(s, `\\`):
			r, s = append(r, '\\'), s[2:]
		case len(s) >= 2 && s[0] == '$' && isDigit(s[1]):
			g := int(s[1] - '0')
			if g > p.groups {
				return nil, fmt.Errorf("replacement %q: no group $%d", s, g)
			}
			r, s = append(r, toGroup+rune(g)), s[2:]
		case strings.HasPrefix(s, "$["):
			body, rest, ok := cutBracketed(s, "$[")
			if !ok || len(body) < 3 || !isDigit(body[0]) || body[1] != ':' {
				return nil, fmt.Errorf("bad mapped set at %q", s)
			}
			i, err := b.mapping(int(body[0]-'0'), body[2:], p)
			if err != nil {
				return nil, err
			}
			r, s = append(r, toMap+rune(i)), rest
		case s[0] == '$' && !strings.HasPrefix(s, "${"):
			return nil, fmt.Errorf("bad $ at %q", s)
		default:
			item, rest, err := b.vars.textItem(s)
			if err != nil {
				return nil, err
			}
			r, s = append(r, item...), rest
		}
	}
	return r, nil
}

// mapping returns the index of the mapping of the set in group g of p to the set to.
func (b *builder) mapping(g int, to string, p *pattern) (int, error) {
	from := p.groupSets[g]
	if from == "" {
		return 0, fmt.Errorf("group %d holds no set to map to %s", g, to)
	}
	if _, ok := b.vars.sets[to]; !ok {
		return 0, fmt.Errorf("unknown set $[%s]", to)
	}
	if len(b.vars.sets[from]) != len(b.vars.sets[to]) {
		return 0, fmt.Errorf("sets %s and %s differ in length", from, to)
	}
	m := mapping{g, b.set(from), b.set(to)}
	i, ok := b.mapIndex[m]
	if !ok {
		i = len(b.kb.maps)
		b.mapIndex[m] = i
		b.kb.maps = append(b.kb.maps, m)
	}
	return i, nil
}
