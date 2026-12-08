package rbt

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf8"
)

// The binary form of a Program, which package translit decodes. Integers are
// unsigned varints, except as noted, and strings are a length and UTF-8.
//
//	program = nsets set* kind filter nsteps step*
//	set     = nranges (gap span)* nstrings string*
//	filter  = 0 | 1+set
//	step    = 0 compound filter nids (string filter)*  an ID block
//	        | 1 nitems item*         a rule set
//	item    = 0 nout string* nruns (gap span out)*  a map
//	        | 1 flags segs index elems elems elems parts cursor  a rule
//	index   = 0 | 1 | 2+set
//	elems   = n elem*                ante-context, key, post-context
//	elem    = 0 string | 1 set | 2 min max+1 elems | 3 seg elems
//	parts   = n part*
//	part    = 0 string | 1 seg | 2 string filter parts
//
// The kind of a program is that of [Program.Kind]. An ID block holds the
// basic IDs and filters of its IDs but those without a basic ID, which ICU
// skips. It is compound, 1, if it has two IDs or more, for which ICU makes a
// compound transform. Its filter is that of its first ID, which ICU's
// TransliteratorIDParser::parseCompoundID also takes as the global filter of
// the block. A set is an index of the sets of the program. The gap of a range
// is its distance from the end of the previous one, less one, and its span is
// its end less its start.
//
// The flags of a rule are 1 for AnchorStart and 2 for AnchorEnd. Its index
// holds the code points of [Rule.IndexSet]: 0 for all, 1 for the first code
// point of its key, or of its post-context if the key is empty, when that
// starts with a string, or else 2+set. The max+1 of an unbounded quantifier
// is 0. The cursor is a signed varint, less the length of the output: the code
// points of its strings and one for each other part.
//
// A map stands for a run of rules that replace a code point with a string
// wherever they apply, those that [mapped] accepts. It maps the code points at
// which ICU tries each rule, those of [Rule.IndexSet], to the output of the first,
// in runs of code points with the same output.

// The kinds of steps, items, elements and parts of the binary form.
const (
	StepID = iota
	StepRules
)

const (
	ItemMap = iota
	ItemRule
)

const (
	PartString = iota
	PartSegment
	PartFunc
)

// Encode returns the binary form of p.
func Encode(p *Program) []byte {
	e := &encoder{index: make(map[string]int)}
	body := []byte{byte(p.Kind())}
	body = e.filter(body, p.Filter)
	steps := p.Steps()
	body = binary.AppendUvarint(body, uint64(len(steps)))
	for _, s := range steps {
		if s.IDs != nil {
			body = append(body, StepID)
			compound := byte(0)
			if len(s.IDs) > 1 {
				compound = 1
			}
			body = append(body, compound)
			body = e.filter(body, s.IDs[0].Filter)
			n := 0
			for _, id := range s.IDs {
				if id.Basic != "" {
					n++
				}
			}
			body = binary.AppendUvarint(body, uint64(n))
			for _, id := range s.IDs {
				if id.Basic != "" {
					body = appendString(body, id.Basic)
					body = e.filter(body, id.Filter)
				}
			}
			continue
		}
		body = append(body, StepRules)
		body = e.rules(body, s.Rules)
	}
	out := binary.AppendUvarint(nil, uint64(len(e.sets)))
	for _, s := range e.sets {
		out = binary.AppendUvarint(out, uint64(len(s.Ranges)/2))
		prev := rune(-1)
		for i := 0; i < len(s.Ranges); i += 2 {
			out = binary.AppendUvarint(out, uint64(s.Ranges[i]-prev-1))
			out = binary.AppendUvarint(out, uint64(s.Ranges[i+1]-s.Ranges[i]))
			prev = s.Ranges[i+1]
		}
		out = binary.AppendUvarint(out, uint64(len(s.Strings)))
		for _, str := range s.Strings {
			out = appendString(out, str)
		}
	}
	return append(out, body...)
}

type encoder struct {
	sets  []*Set
	index map[string]int
}

func appendString(b []byte, s string) []byte {
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

// set returns the index of s, adding it if new.
func (e *encoder) set(s *Set) int {
	key := s.Key()
	i, ok := e.index[key]
	if !ok {
		i = len(e.sets)
		e.sets = append(e.sets, s)
		e.index[key] = i
	}
	return i
}

func (e *encoder) filter(b []byte, s *Set) []byte {
	if s == nil {
		return append(b, 0)
	}
	return binary.AppendUvarint(b, uint64(e.set(s)+1))
}

// mapped returns the output of r if it replaces a code point with a string
// at the code points of its index set.
func mapped(r *Rule) (string, bool) {
	if len(r.Ante) != 0 || len(r.Post) != 0 || len(r.Key) != 1 ||
		r.AnchorStart || r.AnchorEnd || r.Segments != 0 {
		return "", false
	}
	switch k := &r.Key[0]; k.Kind {
	case ElemString:
		if utf8.RuneCountInString(k.Str) != 1 {
			return "", false
		}
	case ElemSet:
		// A set matches its strings first and Ether at the end of the text.
		if len(k.Set.Strings) != 0 || k.Set.Contains(Ether) {
			return "", false
		}
	default:
		return "", false
	}
	var out strings.Builder
	for _, p := range r.Output {
		if p.Func != nil || p.Seg != 0 {
			return "", false
		}
		out.WriteString(p.Str)
	}
	if r.Cursor != utf8.RuneCountInString(out.String()) {
		return "", false
	}
	return out.String(), true
}

func (e *encoder) rules(b []byte, rules []Rule) []byte {
	type item struct {
		rule *Rule
		m    []mapRun
		seen *Set
	}
	var items []item
	for i := range rules {
		r := &rules[i]
		out, ok := mapped(r)
		if !ok {
			items = append(items, item{rule: r})
			continue
		}
		if len(items) == 0 || items[len(items)-1].rule != nil {
			items = append(items, item{seen: new(Set)})
		}
		it := &items[len(items)-1]
		s := r.IndexSet().Clone()
		s.RemoveAll(it.seen)
		it.seen.AddAll(s)
		for j := 0; j < len(s.Ranges); j += 2 {
			it.m = append(it.m, mapRun{s.Ranges[j], s.Ranges[j+1], out})
		}
	}
	b = binary.AppendUvarint(b, uint64(len(items)))
	for _, it := range items {
		if it.rule != nil {
			b = append(b, ItemRule)
			b = e.rule(b, it.rule)
			continue
		}
		b = append(b, ItemMap)
		b = appendMap(b, it.m)
	}
	return b
}

// mapRun maps the code points from lo to hi to out.
type mapRun struct {
	lo, hi rune
	out    string
}

// appendMap appends the binary form of the map of runs, which don't overlap.
func appendMap(b []byte, runs []mapRun) []byte {
	slices.SortFunc(runs, func(x, y mapRun) int { return int(x.lo - y.lo) })
	// Merge adjacent runs with the same output.
	merged := runs[:0]
	for _, r := range runs {
		if n := len(merged); n > 0 &&
			merged[n-1].hi+1 == r.lo && merged[n-1].out == r.out {
			merged[n-1].hi = r.hi
			continue
		}
		merged = append(merged, r)
	}
	// Outputs are numbered from the most frequent, so that the numbers compress well.
	count := make(map[string]int)
	var outs []string
	for _, r := range merged {
		if count[r.out] == 0 {
			outs = append(outs, r.out)
		}
		count[r.out]++
	}
	slices.SortFunc(outs, func(x, y string) int {
		if c := count[y] - count[x]; c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	index := make(map[string]int, len(outs))
	b = binary.AppendUvarint(b, uint64(len(outs)))
	for i, out := range outs {
		index[out] = i
		b = appendString(b, out)
	}
	b = binary.AppendUvarint(b, uint64(len(merged)))
	prev := rune(-1)
	for _, r := range merged {
		b = binary.AppendUvarint(b, uint64(r.lo-prev-1))
		prev = r.hi
	}
	for _, r := range merged {
		b = binary.AppendUvarint(b, uint64(r.hi-r.lo))
	}
	// The numbers of the outputs take one byte each, or two in two planes:
	// the high bytes and then the low ones.
	if len(outs) > 256 {
		for _, r := range merged {
			b = append(b, byte(index[r.out]>>8))
		}
	}
	for _, r := range merged {
		b = append(b, byte(index[r.out]))
	}
	return b
}

func (e *encoder) rule(b []byte, r *Rule) []byte {
	flags := byte(0)
	if r.AnchorStart {
		flags |= 1
	}
	if r.AnchorEnd {
		flags |= 2
	}
	b = append(b, flags)
	b = binary.AppendUvarint(b, uint64(r.Segments))
	first := r.Key
	if len(first) == 0 {
		first = r.Post
	}
	switch index := r.IndexSet(); {
	case index == nil:
		b = append(b, 0)
	case len(first) > 0 && first[0].Kind == ElemString && first[0].Str != "":
		b = append(b, 1)
	default:
		b = binary.AppendUvarint(b, uint64(e.set(index)+2))
	}
	b = e.elems(b, r.Ante)
	b = e.elems(b, r.Key)
	b = e.elems(b, r.Post)
	b = e.parts(b, r.Output)
	n := 0
	for _, p := range r.Output {
		if p.Func == nil && p.Seg == 0 {
			n += utf8.RuneCountInString(p.Str)
		} else {
			n++
		}
	}
	return binary.AppendVarint(b, int64(r.Cursor-n))
}

func (e *encoder) elems(b []byte, elems []Elem) []byte {
	b = binary.AppendUvarint(b, uint64(len(elems)))
	for i := range elems {
		el := &elems[i]
		b = append(b, byte(el.Kind))
		switch el.Kind {
		case ElemString:
			b = appendString(b, el.Str)
		case ElemSet:
			b = binary.AppendUvarint(b, uint64(e.set(el.Set)))
		case ElemQuant:
			b = binary.AppendUvarint(b, uint64(el.Min))
			b = binary.AppendUvarint(b, uint64(el.Max+1))
			b = e.elems(b, el.Sub)
		case ElemSegment:
			b = binary.AppendUvarint(b, uint64(el.Seg))
			b = e.elems(b, el.Sub)
		}
	}
	return b
}

func (e *encoder) parts(b []byte, parts []Part) []byte {
	b = binary.AppendUvarint(b, uint64(len(parts)))
	for _, p := range parts {
		switch {
		case p.Func != nil:
			b = append(b, PartFunc)
			b = appendString(b, p.Func.ID)
			b = e.filter(b, p.Func.Filter)
			b = e.parts(b, p.Func.Arg)
		case p.Seg != 0:
			b = append(b, PartSegment)
			b = binary.AppendUvarint(b, uint64(p.Seg))
		default:
			b = append(b, PartString)
			b = appendString(b, p.Str)
		}
	}
	return b
}
