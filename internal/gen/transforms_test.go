package gen

import (
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// titlecase is the transform that capitalizes.
const titlecase = "titlecase-firstword"

// TestTransformsInherit ensures that [ModelTransforms.Inherit] merges
// the transforms of each usage, keeps those of the child, and changes neither.
func TestTransformsInherit(t *testing.T) {
	parent := ModelTransforms{
		"languages": {"uiListOrMenu": titlecase, "stand-alone": titlecase},
		"script":    {"stand-alone": titlecase},
	}
	child := ModelTransforms{
		"languages": {"uiListOrMenu": "no-change"},
		"territory": {"stand-alone": ""},
	}
	test.RequireDeepEqual(t, ModelTransforms{
		"languages": {"uiListOrMenu": "no-change", "stand-alone": titlecase},
		"script":    {"stand-alone": titlecase},
		"territory": {"stand-alone": ""},
	}, child.Inherit(parent))
	test.RequireEqual(t, titlecase, parent["languages"]["uiListOrMenu"])
	test.RequireEqual(t, 1, len(child["languages"]))
	test.RequireDeepEqual(t, ModelTransforms{}, ModelTransforms(nil).Inherit(nil))
}

// TestTransformsBits ensures that [ModelTransforms.Bits] sets two bits per usage,
// for menus and on their own, only where the first word is titlecased.
func TestTransformsBits(t *testing.T) {
	f := func(t *testing.T, tr ModelTransforms, expect int, usages ...string) {
		t.Helper()
		bits, err := tr.Bits(usages...)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, expect, bits)
	}

	tr := ModelTransforms{
		"languages": {"uiListOrMenu": titlecase, "stand-alone": "no-change"},
		"script":    {"uiListOrMenu": titlecase, "stand-alone": titlecase},
		"territory": {"stand-alone": ""},
		"relative":  {"stand-alone": titlecase},
	}
	f(t, tr, 0b1101, "languages", "script", "territory")
	f(t, tr, 0b011100, "territory", "script", "languages")
	f(t, tr, 0, "variant")
	f(t, nil, 0, "languages")
}

// TestTransformsBitsErr ensures that [ModelTransforms.Bits] fails on unknown
// contexts and transforms of the usages.
func TestTransformsBitsErr(t *testing.T) {
	f := func(t *testing.T, tr ModelTransforms, expect string) {
		t.Helper()
		_, err := tr.Bits("languages")
		test.RequireErrContains(t, err, expect)
	}

	f(t, ModelTransforms{"languages": {"menu": "titlecase-firstword"}},
		`languages: unknown context "menu"`)
	f(t, ModelTransforms{"languages": {"stand-alone": "titlecase-words"}},
		`languages: unknown transform "titlecase-words"`)
}
