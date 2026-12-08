package translit

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/romshark/cldr/internal/rbt"
)

// entry is an ID of the registry, as ICU's TransliteratorEntry, with its
// transform once made.
type entry struct {
	kind byte   // A kind of registryData, in lowercase.
	id   string // The ID.
	arg  string // The number of the program or the ID of the alias.

	instance atomic.Pointer[instance]
}

type instance struct {
	tr  *transform
	err error
}

// The kinds of the entries of registryData.
const (
	entryRules   = 'r' // A program of programData.
	entryAlias   = 'a' // Another ID.
	entryBuiltin = 'b' // A transform of builtin.
	entryAny     = 'y' // An anyTransform.
)

// registryTables holds the IDs of registryData: a line per ID of a kind,
// an ID and an argument, separated by spaces. The kind is uppercase if the
// ID is hidden.
type registryTables struct {
	entries    map[string]*entry // By the ID in lowercase.
	ids        []string          // The IDs that aren't hidden.
	anyTargets map[string]bool   // The targets of entryAny in lowercase.
}

var registry = sync.OnceValue(func() *registryTables {
	r := &registryTables{
		entries:    make(map[string]*entry),
		anyTargets: make(map[string]bool),
	}
	for line := range strings.Lines(string(inflate(registryData))) {
		f := strings.Fields(line)
		e := &entry{kind: f[0][0] | 0x20, id: f[1]}
		if len(f) > 2 {
			e.arg = f[2]
		}
		if f[0][0] == e.kind {
			r.ids = append(r.ids, e.id)
		}
		if e.kind == entryAny {
			_, target, _, _ := rbt.SplitID(e.id)
			r.anyTargets[strings.ToLower(target)] = true
		}
		r.entries[strings.ToLower(e.id)] = e
	}
	slices.Sort(r.ids)
	return r
})

// The entries that ICU makes of the transform rules of its locale el,
// for the IDs from el to Latin and back.
var (
	elToLatin   = &entry{kind: entryAlias, id: "el-Latin", arg: "Greek-Latin/UNGEGN"}
	elFromLatin = &entry{kind: entryAlias, id: "Latin-el", arg: "Latin-Greek/UNGEGN"}
)

// lookup returns the entry of an ID, ignoring case, or nil.
func lookup(id string) *entry {
	return registry().entries[strings.ToLower(id)]
}

// find returns the entry of the source, target and variant of an ID, as
// ICU's TransliteratorRegistry::find: an entry with the ID, or else with
// the canonical names of the source and target and the variant, or else
// with the fallbacks of the source and target, without the variant.
func find(source, target, variant string) *entry {
	if e := lookup(rbt.JoinID(source, target, variant)); e != nil {
		return e
	}
	src, trg := newSpec(source), newSpec(target)
	if variant != "" {
		if e := lookup(rbt.JoinID(src[0].name, trg[0].name, variant)); e != nil {
			return e
		}
	}
	for _, t := range trg {
		for _, s := range src {
			if e := lookup(rbt.JoinID(s.name, t.name, "")); e != nil {
				return e
			}
			// ICU's locale el has rules to Latin, and ICU looks them up
			// for the target of a source that isn't a locale.
			switch {
			case s.locale:
				if s.name == "el" && strings.EqualFold(t.name, "Latin") {
					return elToLatin
				}
			case t.locale:
				if t.name == "el" && strings.EqualFold(s.name, "Latin") {
					return elFromLatin
				}
			}
		}
	}
	return nil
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
	e := find(source, target, variant)
	if e == nil {
		return nil, idError(errUnknown, id)
	}
	return e.transform()
}

// transform returns the transform of e, which it makes once.
func (e *entry) transform() (*transform, error) {
	if in := e.instance.Load(); in != nil {
		return in.tr, in.err
	}
	// Concurrent calls may both make the transform, which is the same.
	in := new(instance)
	switch e.kind {
	case entryRules:
		in.tr, in.err = programTransform(e.arg)
	case entryAlias:
		in.tr, in.err = newTransform(e.arg)
	case entryBuiltin:
		if in.tr = builtin(e.id); in.tr == nil {
			in.err = idError(errUnsupported, e.id)
		}
	case entryAny:
		in.tr = newAny(e.id)
	}
	if !e.instance.CompareAndSwap(nil, in) {
		in = e.instance.Load()
	}
	return in.tr, in.err
}

// programTransform returns the transform of the program number arg of
// programData. Each rules file has two numbers, for its forward and reverse
// programs.
func programTransform(arg string) (*transform, error) {
	n, err := strconv.Atoi(arg)
	if err != nil || n < 0 {
		return nil, errBadProgram
	}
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
