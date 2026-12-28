package translit

import (
	"slices"
	"unicode/utf8"
)

// text is the text that transforms edit in place, as ICU's Replaceable:
// code points in a buffer with a gap at the last edit, so that edits that
// move forward through the text copy little.
type text struct {
	buf    []rune
	gs, ge int // The gap, buf[gs:ge].
	// repeats holds the last long run of each quantifier that had one.
	repeats []*repeats
}

// repeats holds the last long run of repetitions of the quantifier e, so
// that they aren't matched again from each code point of the run.
// It holds distances from the limit of the matches, which stay the same
// for the code points between an edit and the limit.
type repeats struct {
	e        *elem
	backward bool
	limit    int      // An index, from the end of the text if forward.
	starts   []uint64 // The set of the starts of the repetitions.
	last     int      // The last of starts.
}

// dist returns the distance of the index i from the limit.
func (r *repeats) dist(t *text, i int) int {
	if r.backward {
		return i - r.limit
	}
	return t.len() - r.limit - i
}

// index returns the index at the distance d from the limit.
func (r *repeats) index(t *text, d int) int {
	if r.backward {
		return r.limit + d
	}
	return t.len() - r.limit - d
}

func (r *repeats) has(d int) bool {
	return d>>6 < len(r.starts) && r.starts[d>>6]&(1<<(d&63)) != 0
}

func (r *repeats) add(d int) {
	if n := d>>6 + 1 - len(r.starts); n > 0 {
		r.starts = append(r.starts, make([]uint64, n)...)
	}
	r.starts[d>>6] |= 1 << (d & 63)
}

// cut removes the starts from the distance d.
func (r *repeats) cut(d int) {
	if d = max(d, 0); d>>6 < len(r.starts) {
		r.starts = r.starts[:d>>6+1]
		r.starts[d>>6] &= 1<<(d&63) - 1
	}
}

// repeatsOf returns the repeats of e in t.
func (t *text) repeatsOf(e *elem, limit int, backward bool) *repeats {
	if !backward {
		limit = t.len() - limit
	}
	i := slices.IndexFunc(t.repeats, func(r *repeats) bool { return r.e == e })
	if i < 0 {
		r := &repeats{e: e, backward: backward, limit: limit}
		t.repeats = append(t.repeats, r)
		return r
	}
	r := t.repeats[i]
	if r.limit != limit {
		r.limit = limit
		r.starts = r.starts[:0]
	}
	return r
}

// position is ICU's UTransPosition: transforms edit the code points from
// start to limit, and match those from contextStart to contextLimit.
type position struct {
	contextStart, contextLimit, start, limit int
}

// reset sets t to s.
func (t *text) reset(s string) {
	n := utf8.RuneCountInString(s)
	if cap(t.buf) < n+64 {
		t.buf = make([]rune, n+64+n/4)
	}
	t.buf = t.buf[:cap(t.buf)]
	i := 0
	for _, c := range s {
		t.buf[i] = c
		i++
	}
	t.gs, t.ge = n, len(t.buf)
	t.resetRepeats()
}

// resetRunes sets t to r.
func (t *text) resetRunes(r []rune) {
	n := len(r)
	if cap(t.buf) < n+16 {
		t.buf = make([]rune, n+16+n/4)
	}
	t.buf = t.buf[:cap(t.buf)]
	copy(t.buf, r)
	t.gs, t.ge = n, len(t.buf)
	t.resetRepeats()
}

func (t *text) resetRepeats() {
	clear(t.repeats)
	t.repeats = t.repeats[:0]
}

// len returns the number of code points of t.
func (t *text) len() int { return len(t.buf) - (t.ge - t.gs) }

// at returns the code point at i.
func (t *text) at(i int) rune {
	if i >= t.gs {
		i += t.ge - t.gs
	}
	return t.buf[i]
}

// moveGap moves the gap to i.
func (t *text) moveGap(i int) {
	if i < t.gs {
		n := t.gs - i
		copy(t.buf[t.ge-n:t.ge], t.buf[i:t.gs])
		t.gs, t.ge = i, t.ge-n
	} else if i > t.gs {
		n := i - t.gs
		copy(t.buf[t.gs:t.gs+n], t.buf[t.ge:t.ge+n])
		t.gs, t.ge = i, t.ge+n
	}
}

// open replaces the code points from start to limit with a gap of n code
// points, which it returns for the caller to fill.
func (t *text) open(start, limit, n int) []rune {
	for _, r := range t.repeats {
		if r.backward {
			r.cut(r.dist(t, start))
		} else {
			r.cut(r.dist(t, limit) + 1)
		}
	}
	t.moveGap(start)
	t.ge += limit - start
	if t.ge-t.gs < n {
		size := len(t.buf) + n + len(t.buf)/2
		buf := make([]rune, size)
		copy(buf, t.buf[:t.gs])
		tail := len(t.buf) - t.ge
		copy(buf[size-tail:], t.buf[t.ge:])
		t.buf, t.ge = buf, size-tail
	}
	s := t.buf[t.gs : t.gs+n]
	t.gs += n
	return s
}

// replace replaces the code points from start to limit with s.
func (t *text) replace(start, limit int, s []rune) {
	copy(t.open(start, limit, len(s)), s)
}

// appendTo appends the code points from start to limit to dst.
func (t *text) appendTo(dst []rune, start, limit int) []rune {
	if start < t.gs {
		dst = append(dst, t.buf[start:min(limit, t.gs)]...)
	}
	if limit > t.gs {
		g := t.ge - t.gs
		dst = append(dst, t.buf[max(start, t.gs)+g:limit+g]...)
	}
	return dst
}

// appendUTF8 appends t to dst in UTF-8.
func (t *text) appendUTF8(dst []byte) []byte {
	for _, c := range t.buf[:t.gs] {
		dst = utf8.AppendRune(dst, c)
	}
	for _, c := range t.buf[t.ge:] {
		dst = utf8.AppendRune(dst, c)
	}
	return dst
}

// utf16Len returns the length in UTF-16 of the code points from start to limit,
// which ICU counts.
func (t *text) utf16Len(start, limit int) int {
	n := limit - start
	for i := start; i < limit; i++ {
		if t.at(i) > 0xFFFF {
			n++
		}
	}
	return n
}
