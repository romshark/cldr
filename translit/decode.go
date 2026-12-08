package translit

import (
	"errors"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/rbt"
)

var errBadProgram = errors.New("translit: bad program")

// decodeProgram returns the transform of the binary form of a program,
// which rbt.Encode writes, as ICU's TransliteratorRegistry::reget builds one
// for the registry, or else as Transliterator::createFromRules does. It
// resolves IDs with resolve.
func decodeProgram(
	data []byte, resolve func(id string) (*transform, error), inRegistry bool,
) (*transform, error) {
	d := &programReader{b: data, resolve: resolve}
	d.sets = make([]*uset, d.int())
	for i := range d.sets {
		r := d.ranges()
		strs := make([][]rune, d.int())
		for j := range strs {
			strs[j] = []rune(d.string())
		}
		d.sets[i] = newSet(r, strs)
	}
	kind := rbt.ProgramKind(d.byte())
	filter := d.set()
	steps := make(compound, d.int())
	// block holds the IDs of the last ID block, and ruleSets counts the
	// rule sets.
	var block compound
	ruleSets := 0
	for i := range steps {
		if d.err {
			break
		}
		switch d.byte() {
		case rbt.StepID:
			isCompound := d.byte() == 1
			global := d.set()
			block = make(compound, d.int())
			for j := range block {
				id := d.string()
				f := d.set()
				if d.err {
					break
				}
				tr, err := resolve(id)
				if err != nil {
					return nil, err
				}
				if f != nil {
					tr = tr.withFilter(f)
				}
				block[j] = tr
			}
			// As ICU's Transliterator::createInstance makes the block.
			switch {
			case len(block) == 0:
				steps[i] = &transform{h: null{}}
			case isCompound:
				steps[i] = &transform{filter: global, h: block}
			default:
				steps[i] = block[0]
			}
		case rbt.StepRules:
			rs, err := d.ruleSet()
			if err != nil {
				return nil, err
			}
			steps[i] = &transform{h: rs}
			ruleSets++
		default:
			d.err = true
		}
	}
	if d.err || len(d.b) != 0 {
		return nil, errBadProgram
	}
	switch kind {
	case rbt.KindNull:
		return &transform{h: null{}}, nil
	case rbt.KindRules:
		if len(steps) == 1 {
			return steps[0], nil // Without the compound filter.
		}
	case rbt.KindCompound:
		if len(steps) != 1 || ruleSets != 0 || filter == nil {
			break
		}
		// An ID block alone takes the compound filter in place of its own
		// in the registry. Transliterator::createFromRules puts the
		// compound filter in front of the block as a global filter.
		if inRegistry {
			return steps[0].withFilter(filter), nil
		}
		return &transform{filter: filter, h: block}, nil
	}
	return &transform{filter: filter, h: steps}, nil
}

type programReader struct {
	reader
	sets    []*uset
	resolve func(id string) (*transform, error)
	// setRanges caches the ranges of sets for the indexes of rules,
	// and buf holds those of single code points.
	setRanges map[int][]rune
	buf       []rune
}

// set reads 0 for none, or 1 and the index of a set.
func (d *programReader) set() *uset {
	i := d.int()
	if i == 0 {
		return nil
	}
	if i > len(d.sets) {
		d.err = true
		return nil
	}
	return d.sets[i-1]
}

func (d *programReader) ruleSet() (*ruleSet, error) {
	rs := new(ruleSet)
	n := d.int()
	items := make([]int, 0, n)
	var indexes [][]rune
	var maps [][]mapRun
	for range n {
		if d.err {
			break
		}
		switch d.byte() {
		case rbt.ItemMap:
			outs := make([]int, d.int())
			for i := range outs {
				outs[i] = len(rs.outs)
				rs.outs = append(rs.outs, []rune(d.string()))
			}
			runs := make([]mapRun, d.int())
			if len(runs) > len(d.b) {
				d.err = true
				break
			}
			for i := range runs {
				runs[i].lo = rune(d.int()) // The gap, for now.
			}
			prev := rune(-1)
			for i := range runs {
				runs[i].lo += prev + 1
				runs[i].hi = runs[i].lo + rune(d.int())
				prev = runs[i].hi
			}
			// The numbers of the outputs take one byte, or two in planes.
			hi := make([]byte, len(runs))
			if len(outs) > 256 {
				for i := range runs {
					hi[i] = d.byte()
				}
			}
			for i := range runs {
				o := int(hi[i])<<8 | int(d.byte())
				if o >= len(outs) {
					d.err = true
					break
				}
				runs[i].out = outs[o]
			}
			items = append(items, -1-len(maps))
			indexes = append(indexes, nil)
			maps = append(maps, runs)
		case rbt.ItemRule:
			r, err := d.rule()
			if err != nil {
				return nil, err
			}
			items = append(items, len(rs.rules))
			indexes = append(indexes, r.index)
			rs.rules = append(rs.rules, r.rule)
		default:
			d.err = true
		}
	}
	if d.err {
		return nil, errBadProgram
	}
	rs.buildIndex(items, indexes, maps)
	return rs, nil
}

// decodedRule is a rule with the ranges of the code points at which ICU
// tries it, or nil for all.
type decodedRule struct {
	rule  rule
	index []rune
}

func (d *programReader) rule() (decodedRule, error) {
	var r rule
	flags := d.byte()
	r.anchorStart = flags&1 != 0
	r.anchorEnd = flags&2 != 0
	r.segs = d.int()
	indexKind := d.int()
	r.ante = d.elems(r.segs, 0)
	r.key = d.elems(r.segs, 0)
	r.post = d.elems(r.segs, 0)
	output, err := d.parts(r.segs, 0)
	if err != nil {
		return decodedRule{}, err
	}
	r.output = output
	r.cursor = d.sint()
	var index []rune
	switch indexKind {
	case 0:
	case 1:
		first := r.key
		if len(first) == 0 {
			first = r.post
		}
		if len(first) == 0 || first[0].kind != elemString || len(first[0].str) == 0 {
			return decodedRule{}, errBadProgram
		}
		c := first[0].str[0]
		d.buf = append(d.buf, c, c)
		index = d.buf[len(d.buf)-2 : len(d.buf) : len(d.buf)]
	default:
		i := indexKind - 2
		if i >= len(d.sets) {
			return decodedRule{}, errBadProgram
		}
		var ok bool
		if index, ok = d.setRanges[i]; !ok {
			if d.setRanges == nil {
				d.setRanges = make(map[int][]rune)
			}
			index = d.sets[i].toRanges()
			if index == nil {
				index = []rune{} // No code points, rather than all.
			}
			d.setRanges[i] = index
		}
	}
	for _, p := range r.output {
		if p.kind == partString {
			r.outLen += len(p.str)
			r.lit = append(r.lit, p.str...)
		} else {
			r.outLen++
			r.complex = true
		}
	}
	if r.complex {
		r.lit = nil
	}
	r.cursor += r.outLen
	return decodedRule{r, index}, nil
}

// maxDepth bounds the nesting of the elements and parts of programs.
const maxDepth = 100

func (d *programReader) elems(segs, depth int) []elem {
	n := d.int()
	if n > len(d.b) || depth > maxDepth {
		d.err = true
		return nil
	}
	elems := make([]elem, n)
	for i := range elems {
		e := &elems[i]
		e.kind = elemKind(d.byte())
		switch e.kind {
		case elemString:
			e.str = []rune(d.string())
		case elemSet:
			i := d.int()
			if i >= len(d.sets) {
				d.err = true
				break
			}
			e.set = d.sets[i]
		case elemQuant:
			e.min = d.int()
			e.max = d.int() - 1
			e.sub = d.elems(segs, depth+1)
		case elemSegment:
			e.seg = d.int()
			if e.seg < 1 || e.seg > segs {
				d.err = true
			}
			e.sub = d.elems(segs, depth+1)
		default:
			d.err = true
		}
	}
	return elems
}

func (d *programReader) parts(segs, depth int) ([]part, error) {
	n := d.int()
	if n > len(d.b) || depth > maxDepth {
		d.err = true
		return nil, nil
	}
	parts := make([]part, n)
	for i := range parts {
		p := &parts[i]
		switch d.byte() {
		case rbt.PartString:
			s := d.string()
			p.kind = partString
			p.str = make([]rune, 0, utf8.RuneCountInString(s))
			for _, c := range s {
				p.str = append(p.str, c)
			}
		case rbt.PartSegment:
			p.kind = partSegment
			p.seg = d.int()
			if p.seg < 1 || p.seg > segs {
				d.err = true
			}
		case rbt.PartFunc:
			p.kind = partFunc
			id := d.string()
			f := d.set()
			arg, err := d.parts(segs, depth+1)
			if err != nil {
				return nil, err
			}
			p.arg = arg
			tr, err := d.resolve(id)
			if err != nil {
				return nil, err
			}
			if f != nil {
				tr = tr.withFilter(f)
			}
			p.fn = tr
		default:
			d.err = true
		}
	}
	return parts, nil
}
