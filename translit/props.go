package translit

import (
	"slices"
	"strconv"

	"github.com/romshark/cldr/internal/rbt"
)

// props resolves the property queries of sets, such as [:Greek:], with the
// general category, the script, the canonical combining class and the
// binary properties.
type props struct{}

// Property implements [rbt.Props].
func (props) Property(prop, value string) (*rbt.Set, bool) {
	value = rbt.LooseName(value)
	switch prop = rbt.LooseName(prop); prop {
	case "gc", "generalcategory":
		v, ok := findName(&gcNames, gcNamesValues[:], value)
		if !ok {
			return nil, false
		}
		group := gcCodes[v]
		in := func(x uint8) bool { return inCategory(gcCodes[x], group) }
		return runSet(&gcRuns, in), true
	case "sc", "script":
		v, ok := scriptValue(value)
		if !ok {
			return nil, false
		}
		return runSet(&scriptRuns, func(x uint8) bool { return x == v }), true
	case "ccc", "canonicalcombiningclass":
		v, ok := findName(&cccNames, cccNamesValues[:], value)
		if !ok {
			// ICU takes any class by number.
			n, err := strconv.ParseUint(value, 10, 8)
			if err != nil {
				return nil, false
			}
			v = uint8(n)
		}
		return runSet(&cccRuns, func(x uint8) bool { return x == v }), true
	}
	i, ok := findName(&binaryNames, binaryNamesValues[:], prop)
	if !ok {
		return nil, false
	}
	s := &rbt.Set{Ranges: binaryRanges[i]}
	switch value {
	case "", "y", "yes", "t", "true":
		return s.Clone(), true
	case "n", "no", "f", "false":
		s = s.Clone()
		s.Complement()
		return s, true
	}
	return nil, false
}

// IsAnyTarget implements [rbt.AnyTargets].
func (props) IsAnyTarget(target string) bool {
	_, ok := slices.BinarySearchFunc(anyTargets[:], foldable(target), compareFold)
	return ok
}

// inCategory reports whether the general category gc is group, or in it
// if group has one letter or is LC.
func inCategory(gc, group string) bool {
	switch {
	case group == "LC":
		return gc == "Lu" || gc == "Ll" || gc == "Lt"
	case len(group) == 1:
		return gc[0] == group[0]
	}
	return gc == group
}

// runSet returns the set of the code points of the runs of r whose value
// matches.
func runSet(r *runs, match func(uint8) bool) *rbt.Set {
	s := new(rbt.Set)
	for i, v := range r.values {
		if !match(v) {
			continue
		}
		lo, hi := r.starts[i], rune(maxRune)
		if i+1 < len(r.starts) {
			hi = r.starts[i+1] - 1
		}
		if n := len(s.Ranges); n > 0 && s.Ranges[n-1] == lo-1 {
			s.Ranges[n-1] = hi
		} else {
			s.Ranges = append(s.Ranges, lo, hi)
		}
	}
	return s
}

// toSet returns the set of the code points of s, nil for none.
func toSet(s *rbt.Set) *uset {
	if s == nil {
		return nil
	}
	return newSet(s.Ranges, nil)
}
