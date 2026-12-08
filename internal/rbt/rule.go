package rbt

import "unicode/utf8"

// Program is the result of parsing rules: steps that apply in order.
type Program struct {
	// Filter is the compound filter, ::[filter]; nil if none.
	Filter *Set
	// IDBlocks and RuleSets alternate as ICU combines them: IDBlocks[0],
	// RuleSets[0], IDBlocks[1], RuleSets[1], ...
	IDBlocks [][]SingleID
	RuleSets [][]Rule
}

// ProgramKind is the kind of transform that ICU builds from a Program, in
// TransliteratorRegistry::reget and Transliterator::createFromRules.
type ProgramKind uint8

const (
	// KindNull is a program without IDs or rules.
	KindNull ProgramKind = iota
	// KindRules is a program of one rule set without IDs, which ICU builds
	// without the compound filter.
	KindRules
	// KindCompound is any other program, which ICU builds as a compound
	// transform of its steps with the compound filter.
	KindCompound
)

// Kind returns the kind of p.
func (p *Program) Kind() ProgramKind {
	switch {
	case len(p.IDBlocks) == 0 && len(p.RuleSets) == 0:
		return KindNull
	case len(p.IDBlocks) == 0 && len(p.RuleSets) == 1:
		return KindRules
	}
	return KindCompound
}

// Step is an ID block or a rule set of a Program.
type Step struct {
	IDs   []SingleID
	Rules []Rule
}

// Steps returns the steps of p in the order they apply, as ICU's
// TransliteratorRegistry::reget combines the blocks of the parser, without
// the empty ID blocks, which ICU skips.
func (p *Program) Steps() []Step {
	var steps []Step
	n := max(len(p.IDBlocks), len(p.RuleSets))
	for i := range n {
		if i < len(p.IDBlocks) && len(p.IDBlocks[i]) > 0 {
			steps = append(steps, Step{IDs: p.IDBlocks[i]})
		}
		if i < len(p.RuleSets) {
			steps = append(steps, Step{Rules: p.RuleSets[i]})
		}
	}
	return steps
}

// Rule is a conversion rule: ^ante { key } post $ → output.
type Rule struct {
	Ante, Key, Post []Elem
	AnchorStart     bool
	AnchorEnd       bool
	Output          []Part
	// Cursor is where matching resumes, in units of the output: code points
	// of strings and one per reference. Below 0 or past the output, it
	// counts code points of the text before or after the output.
	Cursor int
	// Segments is the number of segments, (...), of the rule.
	Segments int
}

// ElemKind is the kind of an element of a pattern.
type ElemKind uint8

const (
	ElemString ElemKind = iota
	ElemSet
	ElemQuant
	ElemSegment
)

// Elem is an element of a pattern: a string, a set, a quantified pattern or
// a segment.
type Elem struct {
	Kind ElemKind
	Str  string
	Set  *Set
	// Min and Max bound the repetitions of ElemQuant; Max < 0 for none.
	Min, Max int
	Sub      []Elem
	// Seg is the number of an ElemSegment, from 1.
	Seg int
}

// Part is a part of an output: a string, a copy of a segment or a call of a
// transform.
type Part struct {
	Str  string
	Seg  int
	Func *Func
}

// Func is a call of a transform on its output, such as &Any-Lower($1).
type Func struct {
	ID     string
	Filter *Set
	Arg    []Part
}

// IndexSet returns the code points at which ICU tries r: those that can
// start a match of its key, or of its post-context if the key is empty, that
// ICU's index of the low bytes of code points keeps. It returns nil if r
// may match at any code point.
func (r *Rule) IndexSet() *Set {
	elems := r.Key
	if len(elems) == 0 {
		elems = r.Post
	}
	s, all := firstSet(elems)
	if all {
		return nil
	}
	return s
}

// firstSet returns the code points that can start a match of elems, limited
// to the low bytes that ICU's matchesIndexValue accepts, or all if any can.
func firstSet(elems []Elem) (*Set, bool) {
	if len(elems) == 0 {
		return nil, true
	}
	e := &elems[0]
	switch e.Kind {
	case ElemString:
		c, _ := utf8.DecodeRuneInString(e.Str)
		return NewSet(c, c), false
	case ElemSet:
		// The low bytes that ICU accepts, as matchesIndexValue: a range
		// that ends in the same block accepts those of its code points,
		// and another those from lo&0xFF to 0xFF and from 0 to hi&0xFF,
		// which misses the others in the blocks between.
		var accept [256]bool
		r := e.Set.Ranges
		for i := 0; i < len(r); i += 2 {
			lo, hi := r[i]&0xFF, r[i+1]&0xFF
			if r[i]>>8 != r[i+1]>>8 {
				for v := lo; v <= 0xFF; v++ {
					accept[v] = true
				}
				lo = 0
			}
			for v := lo; v <= hi; v++ {
				accept[v] = true
			}
		}
		var first []rune
		for _, str := range e.Set.Strings {
			if str != "" {
				c, _ := utf8.DecodeRuneInString(str)
				first = append(first, c)
				accept[c&0xFF] = true
			}
		}
		// The runs of accepted low bytes.
		var runs [][2]rune
		for v := range rune(256) {
			if !accept[v] {
				continue
			}
			if n := len(runs); n > 0 && runs[n-1][1] == v-1 {
				runs[n-1][1] = v
			} else {
				runs = append(runs, [2]rune{v, v})
			}
		}
		s := new(Set)
		for i := 0; i < len(r); i += 2 {
			lo, hi := r[i], r[i+1]
			if len(runs) == 1 && runs[0] == [2]rune{0, 0xFF} {
				s.Ranges = append(s.Ranges, lo, hi)
				continue
			}
			for b := lo &^ 0xFF; b <= hi; b += 0x100 {
				for _, run := range runs {
					if x, y := max(lo, b|run[0]), min(hi, b|run[1]); x <= y {
						s.Ranges = append(s.Ranges, x, y)
					}
				}
			}
		}
		// The ranges are sorted and apart, and the strings add theirs.
		s.Ranges = union(s.Ranges, nil)
		for _, c := range first {
			s.Add(c)
		}
		return s, false
	case ElemQuant:
		if e.Min == 0 {
			return nil, true
		}
		return firstSet(e.Sub)
	case ElemSegment:
		return firstSet(e.Sub)
	}
	return nil, true
}
