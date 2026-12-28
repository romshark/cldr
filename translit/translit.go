package translit

import (
	"fmt"
	"sync"

	"github.com/romshark/cldr/internal/rbt"
)

//go:generate go run ../internal/cmd/gentranslit

// Transform transforms text. The zero Transform leaves text alone.
// A Transform is safe for concurrent use.
type Transform struct {
	tr *transform
}

// New returns the transform of an ID, as ICU's
// Transliterator::createInstance: IDs separated by semicolons, each with an
// optional filter, such as [:Greek:] Greek-Latin. A source or target may
// be a script, such as Grek, or a locale, such as el or ru, which stands
// for its script.
func New(id string) (Transform, error) {
	tr, err := newTransform(id)
	if err != nil {
		return Transform{}, err
	}
	return Transform{tr}, nil
}

// Compile returns the transform of rules in the [syntax] of ICU, as ICU's
// Transliterator::createFromRules. Sets may use the general category, the
// script, the canonical combining class and the binary properties of
// Unicode. Unlike ICU, Compile fails on segments that refer to themselves,
// as in (a $1) > b, and on patterns of more than 1000 elements or 100 levels.
//
// [syntax]: https://www.unicode.org/reports/tr35/tr35-general.html#Transform_Rules_Syntax
func Compile(rules string) (Transform, error) {
	p, err := rbt.Parse(rules, rbt.Forward, props{})
	if err != nil {
		return Transform{}, fmt.Errorf("translit: %w", err)
	}
	tr, err := decodeProgram(rbt.Encode(p), basicTransform, false)
	if err != nil {
		return Transform{}, err
	}
	return Transform{tr}, nil
}

// IDs returns the IDs that [New] takes, as ICU's
// Transliterator::getAvailableIDs, sorted. New also takes others that stand
// for these, such as Latn-Grek for Latin-Greek.
func IDs() []string {
	ids := make([]string, len(listedIDs))
	for i, e := range listedIDs {
		ids[i] = entry(e).id()
	}
	return ids
}

// session holds the text and scratch space of a call of Apply or Append.
type session struct {
	text  text
	state state
	out   []byte // The output of Apply.
}

var sessions = sync.Pool{New: func() any { return new(session) }}

// run returns a session with s transformed, which the caller releases.
func (t Transform) run(s string) *session {
	ss := sessions.Get().(*session)
	ss.text.reset(s)
	t.tr.transliterate(&ss.text, 0, ss.text.len(), &ss.state)
	return ss
}

// release returns ss to the pool, unless it holds the buffers of a long text.
func (ss *session) release() {
	if len(ss.text.buf) <= 1<<16 && cap(ss.out) <= 1<<16 {
		sessions.Put(ss)
	}
}

// Apply returns s transformed. It reads each byte of ill-formed UTF-8
// as U+FFFD.
func (t Transform) Apply(s string) string {
	if t.tr == nil {
		return s
	}
	ss := t.run(s)
	ss.out = ss.text.appendUTF8(ss.out[:0])
	out := s
	if string(ss.out) != s {
		out = string(ss.out)
	}
	ss.release()
	return out
}

// Append appends s transformed to dst and returns the result. It reads
// each byte of ill-formed UTF-8 as U+FFFD.
func (t Transform) Append(dst []byte, s string) []byte {
	if t.tr == nil {
		return append(dst, s...)
	}
	ss := t.run(s)
	dst = ss.text.appendUTF8(dst)
	ss.release()
	return dst
}
