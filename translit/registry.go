package translit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/romshark/cldr/internal/rbt"
)

// entry is the index of an ID in registryIDs, as ICU's TransliteratorEntry.
type entry int

// The kinds of registryKinds.
const (
	entryRules   = 'r' // A program of programData.
	entryAlias   = 'a' // Another ID.
	entryBuiltin = 'b' // A transform of builtin.
	entryAny     = 'y' // An anyTransform.
)

type instance struct {
	tr  *transform
	err error
}

// instances holds the transform of each entry once made.
var instances [len(registryEnds)]atomic.Pointer[instance]

// id returns the ID of e.
func (e entry) id() string {
	start := uint16(0)
	if e > 0 {
		start = registryEnds[e-1]
	}
	return registryIDs[start:registryEnds[e]]
}

// lookup returns the entry of an ID, ignoring case, and reports whether
// there is one.
func lookup(id string) (entry, bool) {
	id = foldable(id)
	i := sort.Search(len(registryEnds), func(i int) bool {
		return compareFold(entry(i).id(), id) >= 0
	})
	if i < len(registryEnds) && compareFold(entry(i).id(), id) == 0 {
		return entry(i), true
	}
	return 0, false
}

// foldable returns s in lowercase if it isn't ASCII, so that compareFold
// matches it as [strings.ToLower] does.
func foldable(s string) string {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return strings.ToLower(s)
		}
	}
	return s
}

// compareFold compares a and b as their ASCII lowercase forms.
func compareFold(a, b string) int {
	for i := range min(len(a), len(b)) {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return int(x) - int(y)
		}
	}
	return len(a) - len(b)
}

// find returns the entry of the source, target and variant of an ID, as
// ICU's TransliteratorRegistry::find: an entry with the ID, or else with
// the canonical names of the source and target and the variant, or else
// with the fallbacks of the source and target, without the variant.
func find(source, target, variant string) (entry, bool) {
	if e, ok := lookup(rbt.JoinID(source, target, variant)); ok {
		return e, true
	}
	src, trg := newSpec(source), newSpec(target)
	if variant != "" {
		if e, ok := lookup(rbt.JoinID(src[0].name, trg[0].name, variant)); ok {
			return e, true
		}
	}
	for _, t := range trg {
		for _, s := range src {
			if e, ok := lookup(rbt.JoinID(s.name, t.name, "")); ok {
				return e, true
			}
			// ICU's locale el has rules to Latin, which alias those of
			// UNGEGN, and ICU looks them up for the target of a source that
			// isn't a locale.
			switch {
			case s.locale:
				if s.name == "el" && strings.EqualFold(t.name, "Latin") {
					return lookup("Greek-Latin/UNGEGN")
				}
			case t.locale:
				if t.name == "el" && strings.EqualFold(s.name, "Latin") {
					return lookup("Latin-Greek/UNGEGN")
				}
			}
		}
	}
	return 0, false
}

// specStep is a source or target of an ID that find tries, and whether it
// is a locale with the transform rules of ICU.
type specStep struct {
	name   string
	locale bool
}

// newSpec returns the steps that find tries for a source or target, as
// ICU's TransliteratorSpec: a locale for which ICU has transform data, as
// hasBundle reports, falls back to its parents by truncation and then to
// the name of its script; another name stands for the name of its script,
// if any.
func newSpec(name string) []specStep {
	script := ""
	if v, ok := scriptCode(name); ok {
		script = scriptName(v)
	}
	canon := localeName(name)
	if !hasBundle(canon) {
		if script != "" {
			name = script
		}
		return []specStep{{name, false}}
	}
	steps := []specStep{{canon, true}}
	for {
		i := strings.LastIndexByte(canon, '_')
		if i <= 0 {
			break
		}
		canon = canon[:i]
		steps = append(steps, specStep{canon, true})
	}
	if script != "" {
		steps = append(steps, specStep{script, false})
	}
	return steps
}

var (
	errUnknown     = errors.New("unknown ID")
	errUnsupported = errors.New("unsupported ID") // An ID of ICU that translit lacks.
	errSyntax      = errors.New("invalid ID")
)

// idError returns the error err of id.
func idError(err error, id string) error {
	return fmt.Errorf("translit: %w %q", err, id)
}

// basicTransform returns the transform of a basic ID, without filters or
// semicolons, as ICU's Transliterator::createBasicInstance.
func basicTransform(id string) (*transform, error) {
	source, target, variant, _ := rbt.SplitID(id)
	e, ok := find(source, target, variant)
	if !ok {
		return nil, idError(errUnknown, id)
	}
	return e.transform()
}

// transform returns the transform of e, which it makes once.
func (e entry) transform() (*transform, error) {
	p := &instances[e]
	if in := p.Load(); in != nil {
		return in.tr, in.err
	}
	// Concurrent calls may both make the transform, which is the same.
	in := new(instance)
	switch registryKinds[e] {
	case entryRules:
		in.tr, in.err = programTransform(int(registryArgs[e]))
	case entryAlias:
		in.tr, in.err = entry(registryArgs[e]).transform()
	case entryBuiltin:
		if in.tr = builtin(e.id()); in.tr == nil {
			in.err = idError(errUnsupported, e.id())
		}
	case entryAny:
		in.tr = newAny(e.id())
	}
	if !p.CompareAndSwap(nil, in) {
		in = p.Load()
	}
	return in.tr, in.err
}

// programTransform returns the transform of program n of programData.
// Each rules file has two numbers, for its forward and reverse programs.
func programTransform(n int) (*transform, error) {
	g, found := slices.BinarySearch(programFirst[:], uint16(min(n, 0xFFFF)))
	if !found {
		g--
	}
	if g < 0 || g+1 >= len(programStarts) {
		return nil, errBadProgram
	}
	data := inflate(programData[programStarts[g]:programStarts[g+1]])
	for range n - int(programFirst[g]) {
		size, k := binary.Uvarint(data)
		if k <= 0 || size > uint64(len(data)-k) {
			return nil, errBadProgram
		}
		data = data[k+int(size):]
	}
	size, k := binary.Uvarint(data)
	if k <= 0 || size > uint64(len(data)-k) {
		return nil, errBadProgram
	}
	return decodeProgram(data[k:k+int(size)], basicTransform, true)
}

// newTransform returns the transform of an ID, as ICU's
// Transliterator::createInstance.
func newTransform(id string) (*transform, error) {
	c, ok := rbt.ParseCompoundID(id, rbt.Forward, props{})
	if !ok {
		return nil, idError(errSyntax, id)
	}
	var list compound
	for _, single := range c.List {
		if single.Basic == "" {
			continue // Such as the forward transform of (Latin-Greek).
		}
		tr, err := basicTransform(single.Basic)
		if err != nil {
			return nil, err
		}
		if single.Filter != nil {
			tr = tr.withFilter(toSet(single.Filter))
		}
		list = append(list, tr)
	}
	if len(list) == 0 {
		list = append(list, &transform{h: null{}})
	}
	if !c.Compound {
		return list[0], nil
	}
	return &transform{filter: toSet(c.Filter), h: list}, nil
}
