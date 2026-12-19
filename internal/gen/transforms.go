package gen

import (
	"fmt"
	"maps"
)

// ModelTransforms holds the [context transforms] of a locale by usage, such as
// languages, and context, uiListOrMenu or stand-alone: titlecase-firstword
// or no-change. An empty transform, null in a diff, is none.
//
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
type ModelTransforms map[string]map[string]string

// Inherit returns a new ModelTransforms with those of t and those of parent
// that t lacks.
func (t ModelTransforms) Inherit(parent ModelTransforms) ModelTransforms {
	merged := make(ModelTransforms, len(parent)+len(t))
	for usage, contexts := range parent {
		merged[usage] = maps.Clone(contexts)
	}
	for usage, contexts := range t {
		if merged[usage] == nil {
			merged[usage] = make(map[string]string, len(contexts))
		}
		maps.Copy(merged[usage], contexts)
	}
	return merged
}

// Contexts of context transforms, by their bits in [ModelTransforms.Bits].
var transformContexts = [...]string{"uiListOrMenu", "stand-alone"}

// Bits returns two bits for each usage, from bit 0: whether t titlecases its first
// word in a menu, and on its own. It fails on unknown contexts and transforms.
func (t ModelTransforms) Bits(usages ...string) (int, error) {
	bits := 0
	for i, usage := range usages {
		for context, transform := range t[usage] {
			bit := -1
			for j, c := range transformContexts {
				if c == context {
					bit = 2*i + j
				}
			}
			switch {
			case bit < 0:
				return 0, fmt.Errorf("%s: unknown context %q", usage, context)
			case transform == "titlecase-firstword":
				bits |= 1 << bit
			case transform != "no-change" && transform != "":
				return 0, fmt.Errorf("%s: unknown transform %q", usage, transform)
			}
		}
	}
	return bits, nil
}
