package keyboard

import (
	"cmp"
	"slices"
)

// reorderGroup holds the reorders of a transformGroup by priority,
// the longest from first, then the longest before.
type reorderGroup []reorder

// reorder holds the values of a reorder for each element of from.
// Its elements are code points, or classBase plus a class.
type reorder struct {
	from, before span
	order        []int8 // nil if missing, as for the others.
	tertiary     []int8
	tertiaryBase []bool
	preBase      []bool
}

// weights holds the values that reorders give a code point.
type weights struct {
	order, tertiary       int8
	tertiaryBase, preBase bool
}

// sortKey is the sort key of a code point in a run.
type sortKey struct {
	primary       int8
	secondary     int32
	tertiary      int8
	quaternary    int32
	base, preBase bool
}

// matches reports whether the elements at s match the code points of b at i.
func (kb *Keyboard) matches(s span, b []rune, i int) bool {
	e := kb.elements(s)
	if i < 0 || i+len(e) > len(b) {
		return false
	}
	for k, c := range e {
		if c >= classBase {
			if !kb.classes[c-classBase].contains(b[i+k]) {
				return false
			}
		} else if c != b[i+k] {
			return false
		}
	}
	return true
}

// reorderer applies reorder groups.
type reorderer struct {
	text  []rune  // The code points of the context.
	glue  []int32 // The index in text that each marker precedes.
	marks []rune
	w     []weights
	keys  []sortKey
	perm  []int32
}

// apply returns b with the code points of each run sorted,
// as the [reorder] element does, and whether that changed b.
// Markers move with the code point after them.
//
// [reorder]: https://www.unicode.org/reports/tr35/tr35-keyboards.html#element-reorder
func (r *reorderer) apply(kb *Keyboard, g reorderGroup, b []rune) ([]rune, bool) {
	text, glue, marks := r.text[:0], r.glue[:0], r.marks[:0]
	for _, c := range b {
		if c > maxRune {
			marks = append(marks, c)
			glue = append(glue, int32(len(text)))
		} else {
			text = append(text, c)
		}
	}
	r.text, r.glue, r.marks = text, glue, marks
	w := slices.Grow(r.w[:0], len(text))[:len(text)]
	clear(w)
	for i := 0; i < len(text); {
		n := kb.weigh(g, text, i, w)
		i += max(n, 1)
	}
	r.w = w

	// Give each code point its sort key. Runs are preBase* base nonBase*,
	// where a base has order and tertiary 0.
	keys := slices.Grow(r.keys[:0], len(text))[:len(text)]
	last := -1 // The code point that tertiary ones sort after.
	for i, v := range w {
		k := sortKey{
			primary:    v.order,
			secondary:  int32(i),
			quaternary: int32(i),
			base:       v.order == 0 && v.tertiary == 0,
			preBase:    v.preBase,
		}
		if v.tertiary != 0 {
			k.tertiary = v.tertiary
			if last >= 0 {
				k.primary, k.secondary = keys[last].primary, keys[last].secondary
			}
		} else if v.tertiaryBase || v.order == 0 {
			last = i
		}
		keys[i] = k
	}
	r.keys = keys

	perm := slices.Grow(r.perm[:0], len(text))[:len(text)]
	for i := range perm {
		perm[i] = int32(i)
	}
	r.perm = perm
	changed := false
	start := 0
	for i := 1; i <= len(text); i++ {
		if i < len(text) && (!keys[i].base && !keys[i].preBase || keys[i-1].preBase) {
			continue
		}
		if run := perm[start:i]; !slices.IsSortedFunc(run, r.compare) {
			slices.SortStableFunc(run, r.compare)
			changed = true
		}
		start = i
	}
	if !changed {
		return b, false
	}
	return r.rebuild(b[:0], perm), true
}

func (r *reorderer) compare(a, b int32) int {
	ka, kb := &r.keys[a], &r.keys[b]
	if c := cmp.Compare(ka.primary, kb.primary); c != 0 {
		return c
	}
	if c := cmp.Compare(ka.secondary, kb.secondary); c != 0 {
		return c
	}
	if c := cmp.Compare(ka.tertiary, kb.tertiary); c != 0 {
		return c
	}
	return cmp.Compare(ka.quaternary, kb.quaternary)
}

// rebuild appends the code points of r.text in the order of perm to b,
// each after the markers before it.
func (r *reorderer) rebuild(b []rune, perm []int32) []rune {
	for _, i := range perm {
		k, _ := slices.BinarySearch(r.glue, i)
		for ; k < len(r.glue) && r.glue[k] == i; k++ {
			b = append(b, r.marks[k])
		}
		b = append(b, r.text[i])
	}
	k, _ := slices.BinarySearch(r.glue, int32(len(r.text)))
	return append(b, r.marks[k:]...)
}

// weigh sets the weights in w of the code points of text that the reorders
// of g match at i, and returns how many they are, or 0 if none match.
// Among the matching reorders of the highest priority, later values override
// earlier ones, as when a keyboard overrides imported reorders.
func (kb *Keyboard) weigh(g reorderGroup, text []rune, i int, w []weights) int {
	for k := 0; k < len(g); k++ {
		r := &g[k]
		if !kb.matches(r.from, text, i) || !kb.matches(r.before, text, i-r.before.len()) {
			continue
		}
		n, before := r.from.len(), r.before.len()
		for ; k < len(g) && g[k].from.len() == n && g[k].before.len() == before; k++ {
			r := &g[k]
			if !kb.matches(r.from, text, i) || !kb.matches(r.before, text, i-before) {
				continue
			}
			for j := range n {
				v := &w[i+j]
				if r.order != nil {
					v.order = r.order[j]
				}
				if r.tertiary != nil {
					v.tertiary = r.tertiary[j]
				}
				if r.tertiaryBase != nil {
					v.tertiaryBase = r.tertiaryBase[j]
				}
				if r.preBase != nil {
					v.preBase = r.preBase[j]
				}
			}
		}
		return n
	}
	return 0
}
