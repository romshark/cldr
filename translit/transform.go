package translit

// handler transforms text, as ICU's Transliterator::handleTransliterate in
// non-incremental mode: it transforms the text from pos.start to pos.limit,
// and sets pos.start to the end of what it transformed and pos.limit and
// pos.contextLimit to their new places.
type handler interface {
	handle(t *text, pos *position, st *state)
}

// transform is a transform with its filter, as an instance of ICU's
// Transliterator.
type transform struct {
	filter *uset // nil for none
	h      handler
}

// withFilter returns tr with the filter f, as ICU's adoptFilter.
func (tr *transform) withFilter(f *uset) *transform {
	return &transform{filter: f, h: tr.h}
}

// transliterate transforms the code points of t from start to limit,
// with the context of those alone, as ICU's Transliterator::transliterate.
func (tr *transform) transliterate(t *text, start, limit int, st *state) {
	// pos is in st, since handlers would make it escape to the heap.
	pos := &st.pos
	*pos = position{start, limit, start, limit}
	tr.run(t, pos, st)
}

// run transforms the runs of code points of the filter from pos.start to
// pos.limit, as ICU's Transliterator::filteredTransliterate.
func (tr *transform) run(t *text, pos *position, st *state) {
	if tr.filter == nil {
		tr.h.handle(t, pos, st)
		return
	}
	globalLimit := pos.limit
	for {
		for pos.start < globalLimit && !tr.filter.contains(t.at(pos.start)) {
			pos.start++
		}
		pos.limit = pos.start
		for pos.limit < globalLimit && tr.filter.contains(t.at(pos.limit)) {
			pos.limit++
		}
		if pos.start == pos.limit {
			break
		}
		limit := pos.limit
		tr.h.handle(t, pos, st)
		globalLimit += pos.limit - limit
		pos.start = pos.limit
	}
	pos.limit = globalLimit
}

// compound applies transforms in order, as ICU's CompoundTransliterator.
type compound []*transform

func (c compound) handle(t *text, pos *position, st *state) {
	start := pos.start
	for _, tr := range c {
		pos.start = start
		if pos.start == pos.limit {
			break
		}
		tr.run(t, pos, st)
	}
	pos.start = pos.limit
}
