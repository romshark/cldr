package translit

import (
	"slices"
	"strconv"
	"strings"
)

// ruleSet is the rule set of a rule-based transform, as ICU's TransliterationRuleSet,
// with an index of the rules that may match at each code point.
type ruleSet struct {
	rules []rule
	// outs holds the outputs of the maps.
	outs [][]rune

	// The index maps code points to entries: ascii those below 0x80,
	// and entries those from each of starts, from 0x80. An entry is 0 if no rule
	// matches, mapEntry|i if the map output outs[i] replaces the code point,
	// or else 1+i for the list of candidates that starts at lists[i] with its length.
	ascii   [0x80]uint32
	starts  []rune
	entries []uint32
	// lists holds the candidates: a rule, i, or a map output, ^i,
	// which always matches and ends the list.
	lists []int32
}

const mapEntry = 1 << 31

// rule is a rule of a rule set, as ICU's TransliterationRule.
type rule struct {
	ante, key, post []elem
	anchorStart     bool
	anchorEnd       bool
	segs            int
	output          []part
	// lit holds the output if it is a string, and complex is set if not.
	lit     []rune
	complex bool
	// cursor is the position of the cursor in units of the output:
	// code points of strings and one per segment or function.
	// outLen is the length of the output in the same units.
	cursor, outLen int
}

type elemKind uint8

const (
	elemString elemKind = iota
	elemSet
	elemQuant
	elemSegment
)

// elem is an element of a pattern.
type elem struct {
	kind     elemKind
	str      []rune
	set      *uset
	min, max int // The bounds of elemQuant; max < 0 for none.
	sub      []elem
	seg      int // The number of an elemSegment, from 1.
}

type partKind uint8

const (
	partString partKind = iota
	partSegment
	partFunc
)

// part is a part of an output: a string, a copy of a segment or the output of a function.
type part struct {
	kind partKind
	str  []rune
	seg  int
	fn   *transform
	arg  []part
}

// segMatch is the text that a segment matched, from start to limit.
type segMatch struct{ start, limit int }

// state holds the scratch space of a run of a transform.
type state struct {
	segs  []segMatch
	out   []rune
	text  text
	pos   position // That of transliterate.
	child *state   // For functions and nested transforms.
}

func (st *state) nested() *state {
	if st.child == nil {
		st.child = new(state)
	}
	return st.child
}

// lookup returns the entry of c.
func (rs *ruleSet) lookup(c rune) uint32 {
	if c < 0x80 {
		return rs.ascii[c]
	}
	i, found := slices.BinarySearch(rs.starts, c)
	if !found {
		i--
	}
	if i < 0 {
		return 0
	}
	return rs.entries[i]
}

// handle implements handler, as ICU's RuleBasedTransliterator.
func (rs *ruleSet) handle(t *text, pos *position, st *state) {
	// ICU stops after 16 rounds per UTF-16 code unit, in case of rules
	// that loop, such as a>b|a.
	loopLimit := t.utf16Len(pos.start, pos.limit)
	if loopLimit >= 0x10000000 {
		loopLimit = 0xFFFFFFFF
	} else {
		loopLimit <<= 4
	}
	for loopCount := 0; pos.start < pos.limit && loopCount <= loopLimit; loopCount++ {
		e := rs.lookup(t.at(pos.start))
		switch {
		case e == 0:
			pos.start++
		case e&mapEntry != 0:
			rs.mapOne(t, pos, rs.outs[e&^mapEntry])
		default:
			rs.match(t, pos, st, e-1)
		}
	}
}

// mapOne replaces the code point at pos.start with out.
func (rs *ruleSet) mapOne(t *text, pos *position, out []rune) {
	t.replace(pos.start, pos.start+1, out)
	delta := len(out) - 1
	pos.limit += delta
	pos.contextLimit += delta
	pos.start += len(out)
}

// match tries the candidates of the list at i, as ICU's
// TransliterationRuleSet::transliterate.
func (rs *ruleSet) match(t *text, pos *position, st *state, i uint32) {
	n := rs.lists[i]
	for _, c := range rs.lists[i+1 : i+1+uint32(n)] {
		if c < 0 {
			rs.mapOne(t, pos, rs.outs[^c])
			return
		}
		if st.matchAndReplace(&rs.rules[c], t, pos) {
			return
		}
	}
	pos.start++
}

// matchAndReplace replaces the match of r at pos.start, as ICU's
// TransliterationRule::matchAndReplace.
func (st *state) matchAndReplace(r *rule, t *text, pos *position) bool {
	if r.segs > 0 {
		if cap(st.segs) < r.segs {
			st.segs = make([]segMatch, r.segs)
		}
		st.segs = st.segs[:r.segs]
		for i := range st.segs {
			st.segs[i] = segMatch{-1, -1}
		}
	}
	anteLimit := pos.contextStart - 1
	o := pos.start - 1
	if len(r.ante) > 0 && !st.matchBackward(t, r.ante, &o, anteLimit) {
		return false
	}
	minO := o + 1
	if r.anchorStart && o != anteLimit {
		return false
	}
	o = pos.start
	if len(r.key) > 0 && !st.matchForward(t, r.key, &o, pos.limit) {
		return false
	}
	keyLimit := o
	if len(r.post) > 0 && !st.matchForward(t, r.post, &o, pos.contextLimit) {
		return false
	}
	if r.anchorEnd && o != pos.contextLimit {
		return false
	}
	n, newStart := st.replace(r, t, pos.start, keyLimit)
	delta := n - (keyLimit - pos.start)
	o += delta
	pos.limit += delta
	pos.contextLimit += delta
	pos.start = max(minO, min(o, pos.limit, newStart))
	return true
}

// matchForward matches elems at *off in t before limit, as ICU's StringMatcher::matches.
func (st *state) matchForward(t *text, elems []elem, off *int, limit int) bool {
	cur := *off
	for i := range elems {
		e := &elems[i]
		switch e.kind {
		case elemString:
			for _, c := range e.str {
				if cur >= limit || t.at(cur) != c {
					return false
				}
				cur++
			}
		case elemSet:
			if !e.set.matchForward(t, &cur, limit) {
				return false
			}
		case elemQuant:
			if !st.matchQuant(t, e, &cur, limit, false) {
				return false
			}
		case elemSegment:
			start := cur
			if !st.matchForward(t, e.sub, &cur, limit) {
				return false
			}
			st.segs[e.seg-1] = segMatch{start, cur}
		}
	}
	*off = cur
	return true
}

// matchBackward matches elems backward from the code point at *off in t
// after limit, as ICU's StringMatcher::matches in reverse.
func (st *state) matchBackward(t *text, elems []elem, off *int, limit int) bool {
	cur := *off
	for i := len(elems) - 1; i >= 0; i-- {
		e := &elems[i]
		switch e.kind {
		case elemString:
			for _, c := range slices.Backward(e.str) {
				if cur <= limit || t.at(cur) != c {
					return false
				}
				cur--
			}
		case elemSet:
			if !e.set.matchBackward(t, &cur, limit) {
				return false
			}
		case elemQuant:
			if !st.matchQuant(t, e, &cur, limit, true) {
				return false
			}
		case elemSegment:
			start := cur
			if !st.matchBackward(t, e.sub, &cur, limit) {
				return false
			}
			// A segment keeps its rightmost match.
			if s := &st.segs[e.seg-1]; s.start < 0 {
				*s = segMatch{cur + 1, start + 1}
			}
		}
	}
	*off = cur
	return true
}

// matchQuant matches the quantifier e greedily, as ICU's Quantifier::matches.
func (st *state) matchQuant(t *text, e *elem, off *int, limit int, backward bool) bool {
	start := *off
	count := 0
	for e.max < 0 || count < e.max {
		if count == longRun && e.max < 0 && fixedSegments(e.sub, false) {
			*off = st.lastRepeat(t, e, *off, limit, backward)
		}
		prev := *off
		if !st.matchElems(t, e.sub, off, limit, backward) {
			break
		}
		count++
		if *off == prev {
			break // A match of no code points.
		}
	}
	if count >= e.min {
		return true
	}
	*off = start
	return false
}

func (st *state) matchElems(
	t *text, elems []elem, off *int, limit int, backward bool,
) bool {
	if backward {
		return st.matchBackward(t, elems, off, limit)
	}
	return st.matchForward(t, elems, off, limit)
}

// longRun is the number of repetitions after which matchQuant goes on from the last.
const longRun = 16

// fixedSegments reports whether each match of elems sets the same segments,
// so that the last repetition of elems sets those of all.
// optional is whether elems may match nothing.
func fixedSegments(elems []elem, optional bool) bool {
	for i := range elems {
		e := &elems[i]
		if e.kind == elemSegment && optional ||
			!fixedSegments(e.sub, optional || e.kind == elemQuant && e.min == 0) {
			return false
		}
	}
	return true
}

// lastRepeat returns the start of the last repetition of e from i, or i if there is none.
func (st *state) lastRepeat(t *text, e *elem, i, limit int, backward bool) int {
	r := t.repeatsOf(e, limit, backward)
	last := i
	for j := i; !r.has(r.dist(t, j)); {
		next := j
		st.matchElems(t, e.sub, &next, limit, backward)
		if next == j {
			if j == i {
				return i
			}
			// Another run than that of r.
			r.starts = r.starts[:min(len(r.starts), r.last>>6)]
			r.last = r.dist(t, last)
			break
		}
		last, j = j, next
	}
	for j := i; ; st.matchElems(t, e.sub, &j, limit, backward) {
		r.add(r.dist(t, j))
		if j == last {
			break
		}
	}
	return r.index(t, r.last)
}

// replace replaces the code points from start to limit with the output of r,
// as ICU's StringReplacer::replace, and returns the length of the
// output and the new cursor.
func (st *state) replace(r *rule, t *text, start, limit int) (n, cursor int) {
	if !r.complex {
		t.replace(start, limit, r.lit)
		n, cursor = len(r.lit), r.cursor
	} else {
		out := st.out[:0]
		unit := 0
		for i := range r.output {
			p := &r.output[i]
			if p.kind == partString {
				if r.cursor >= unit && r.cursor < unit+len(p.str) {
					cursor = len(out) + r.cursor - unit
				}
				out = append(out, p.str...)
				unit += len(p.str)
				continue
			}
			if unit == r.cursor {
				cursor = len(out)
			}
			out = st.appendPart(out, t, p)
			unit++
		}
		if unit == r.cursor {
			cursor = len(out)
		}
		t.replace(start, limit, out)
		st.out = out
		n = len(out)
	}
	// Outside the output, the cursor counts code points of the text.
	switch {
	case r.cursor < 0:
		cursor = start
		k := r.cursor
		for k < 0 && cursor > 0 {
			cursor--
			k++
		}
		cursor += k
	case r.cursor > r.outLen:
		cursor = start + n
		k := r.cursor - r.outLen
		for k > 0 && cursor < t.len() {
			cursor++
			k--
		}
		cursor += k
	default:
		cursor += start
	}
	return n, cursor
}

// appendPart appends the output of p, other than a string, to out.
func (st *state) appendPart(out []rune, t *text, p *part) []rune {
	switch p.kind {
	case partSegment:
		if s := st.segs[p.seg-1]; s.start >= 0 && s.start < s.limit {
			out = t.appendTo(out, s.start, s.limit)
		}
	case partFunc:
		argStart := len(out)
		for i := range p.arg {
			a := &p.arg[i]
			if a.kind == partString {
				out = append(out, a.str...)
			} else {
				out = st.appendPart(out, t, a)
			}
		}
		// The function transforms its argument alone.
		c := st.nested()
		c.text.resetRunes(out[argStart:])
		n := c.text.len()
		p.fn.transliterate(&c.text, 0, n, c)
		out = c.text.appendTo(out[:argStart], 0, c.text.len())
	}
	return out
}

// buildIndex builds the index of rs from its items: the rules of rs, which
// ICU tries at the code points of the inclusive ranges of indexes, or all if
// nil, and the maps, which run from lo to hi with the outputs of outs.
// A map is the item -1-i of maps[i].
func (rs *ruleSet) buildIndex(items []int, indexes [][]rune, maps [][]mapRun) {
	// The bounds of the intervals in which the candidates don't change.
	bounds := []rune{0, 0x80}
	for i, item := range items {
		if item >= 0 {
			r := indexes[i]
			for j := 0; j < len(r); j += 2 {
				bounds = append(bounds, r[j], r[j+1]+1)
			}
			continue
		}
		for _, m := range maps[-1-item] {
			bounds = append(bounds, m.lo, m.hi+1)
		}
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	if bounds[len(bounds)-1] > maxRune {
		bounds = bounds[:len(bounds)-1]
	}
	// lists[j] holds the candidates of interval j,
	// and done[j] is set once a map ends it.
	lists := make([][]int32, len(bounds))
	done := make([]bool, len(bounds))
	interval := func(c rune) int {
		j, found := slices.BinarySearch(bounds, c)
		if !found {
			j--
		}
		return j
	}
	addRange := func(lo, hi rune, c int32) {
		for j := interval(lo); j < len(bounds) && bounds[j] <= hi; j++ {
			if !done[j] {
				lists[j] = append(lists[j], c)
				done[j] = c < 0
			}
		}
	}
	for i, item := range items {
		if item >= 0 {
			r := indexes[i]
			if r == nil {
				addRange(0, maxRune, int32(item))
				continue
			}
			for j := 0; j < len(r); j += 2 {
				addRange(r[j], r[j+1], int32(item))
			}
			continue
		}
		for _, m := range maps[-1-item] {
			addRange(m.lo, m.hi, ^int32(m.out))
		}
	}
	// Intern the lists and merge the intervals with the same entries.
	index := make(map[string]uint32)
	var key strings.Builder
	entry := func(list []int32) uint32 {
		switch {
		case len(list) == 0:
			return 0
		case len(list) == 1 && list[0] < 0:
			return mapEntry | uint32(^list[0])
		}
		key.Reset()
		for _, c := range list {
			key.WriteString(strconv.Itoa(int(c)))
			key.WriteByte(',')
		}
		e, ok := index[key.String()]
		if !ok {
			e = uint32(len(rs.lists)) + 1
			index[key.String()] = e
			rs.lists = append(rs.lists, int32(len(list)))
			rs.lists = append(rs.lists, list...)
		}
		return e
	}
	for j, b := range bounds {
		e := entry(lists[j])
		if b < 0x80 {
			end := rune(0x80)
			if j+1 < len(bounds) {
				end = bounds[j+1]
			}
			for c := b; c < end; c++ {
				rs.ascii[c] = e
			}
			continue
		}
		if n := len(rs.entries); n > 0 && rs.entries[n-1] == e {
			continue
		}
		rs.starts = append(rs.starts, b)
		rs.entries = append(rs.entries, e)
	}
	rs.starts = slices.Clip(rs.starts)
	rs.entries = slices.Clip(rs.entries)
	rs.lists = slices.Clip(rs.lists)
}

// mapRun maps the code points from lo to hi to the output out.
type mapRun struct {
	lo, hi rune
	out    int
}

const maxRune = 0x10FFFF
