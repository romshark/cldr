package keyboard

import "slices"

// Elements are code points and markers, and above them,
// references in replacements and classes in reorders.
const (
	maxRune    = 0x10ffff
	markerBase = 0x110000
	toGroup    = 0x200000 // Plus a capture group, 0 to 9.
	toMap      = 0x200010 // Plus the index of a mapped set.
	classBase  = 0x200000 // Plus the index of a class.
)

// The instructions of a pattern, op | arg<<opBits, which match forward with backtracking.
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

// class matches the elements in ranges, sorted pairs of first and last,
// or the code points outside them if negated.
type class struct {
	negate bool
	ranges []rune
}

func (c *class) contains(e rune) bool {
	i, found := slices.BinarySearch(c.ranges, e)
	in := found || i&1 == 1
	if c.negate {
		return !in && e <= maxRune
	}
	return in
}

// transformGroup holds the transforms of a transformGroup.
// Most transforms match literals, which it finds in a hash table.
type transformGroup struct {
	rules []rule
	// literals is an open-addressing hash table of the first rule of each literal,
	// plus 1 so that 0 is empty, with 1<<(32-shift) slots.
	// literalLens holds the lengths of literals, ascending.
	literals    []int32
	shift       uint8
	literalLens []int
	patterns    []int32 // The other rules.
}

// rule holds a transform. Its from holds the elements of a literal or,
// if max isn't 0, a pattern that matches min to max elements.
type rule struct {
	from, to span
	min, max uint16
}

// slot hashes the literal e with FNV-1a and maps the hash to a slot of
// transformGroup.literals by Fibonacci hashing.
func (g *transformGroup) slot(e []rune) int {
	h := uint32(2166136261)
	for _, c := range e {
		h = (h ^ uint32(c)) * 16777619
	}
	return int(h * 0x9e3779b9 >> g.shift)
}

// literal returns the first rule whose literal is e.
func (g *transformGroup) literal(kb *Keyboard, e []rune) (int, bool) {
	for j := g.slot(e); g.literals[j] != 0; j = (j + 1) & (len(g.literals) - 1) {
		i := int(g.literals[j] - 1)
		if slices.Equal(kb.elements(g.rules[i].from), e) {
			return i, true
		}
	}
	return 0, false
}

// match is a match of a rule at the end of a context.
type match struct {
	rule  int
	start int
	caps  [20]int // The start and end of each capture group, or -1.
}

// find returns the first rule of g that matches the end of b.
func (g *transformGroup) find(kb *Keyboard, b []rune) (match, bool) {
	m := match{rule: len(g.rules)}
	for _, n := range g.literalLens {
		if n > len(b) {
			break
		}
		if i, ok := g.literal(kb, b[len(b)-n:]); ok && i < m.rule {
			m.rule, m.start = i, len(b)-n
		}
	}
	for _, i := range g.patterns {
		if int(i) > m.rule {
			break
		}
		r := &g.rules[i]
		prog := kb.insts[r.from.start:r.from.end]
		// Of the matches that end at the end of b, take the one that starts first,
		// as a regular expression search for the pattern plus $ does.
		for start := max(0, len(b)-int(r.max)); start <= len(b)-int(r.min); start++ {
			for k := range m.caps {
				m.caps[k] = -1
			}
			v := matcher{kb: kb, prog: prog, b: b, caps: &m.caps}
			if v.run(0, start) {
				m.rule, m.start = int(i), start
				return m, true
			}
		}
	}
	return m, m.rule < len(g.rules)
}

// matcher runs a pattern on b.
type matcher struct {
	kb   *Keyboard
	prog []uint32
	b    []rune
	caps *[20]int
}

// run reports whether the program from pc matches b from i to its end.
func (m *matcher) run(pc, i int) bool {
	for {
		inst := m.prog[pc]
		arg := int(inst >> opBits)
		switch inst & (1<<opBits - 1) {
		case opChar:
			if i == len(m.b) || m.b[i] != rune(arg) {
				return false
			}
			i++
		case opClass:
			if i == len(m.b) || !m.kb.classes[arg].contains(m.b[i]) {
				return false
			}
			i++
		case opAny:
			if i == len(m.b) || m.b[i] > maxRune {
				return false
			}
			i++
		case opAnyMarker:
			if i == len(m.b) || m.b[i] <= maxRune {
				return false
			}
			i++
		case opStart:
			if i != 0 {
				return false
			}
		case opSplit:
			if m.run(pc+1, i) {
				return true
			}
			pc = arg
			continue
		case opJmp:
			pc = arg
			continue
		case opSave:
			old := m.caps[arg]
			m.caps[arg] = i
			if m.run(pc+1, i) {
				return true
			}
			m.caps[arg] = old
			return false
		default: // opMatch
			return i == len(m.b)
		}
		pc++
	}
}

// replace appends the replacement of rule r for match m of b to dst.
func (kb *Keyboard) replace(dst []rune, r *rule, m *match, b []rune) []rune {
	group := func(g int) []rune {
		if g == 0 {
			return b[m.start:]
		}
		start, end := m.caps[2*g], m.caps[2*g+1]
		if start < 0 || end < 0 {
			return nil
		}
		return b[start:end]
	}
	for _, c := range kb.elements(r.to) {
		switch {
		case c < toGroup:
			dst = append(dst, c)
		case c < toMap:
			dst = append(dst, group(int(c-toGroup))...)
		default:
			mp := kb.maps[c-toMap]
			s := group(mp.group)
			for i, item := range kb.sets[mp.from] {
				if slices.Equal(kb.elements(item), s) {
					dst = append(dst, kb.elements(kb.sets[mp.to][i])...)
					break
				}
			}
		}
	}
	return dst
}
