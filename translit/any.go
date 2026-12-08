package translit

import (
	"sync/atomic"

	"github.com/romshark/cldr/internal/rbt"
)

// anyTransform transforms the runs of each script with the transform from
// that script to a target, as ICU's AnyTransliterator.
type anyTransform struct {
	target       string // The target and variant, such as Latin/BGN.
	targetScript int    // The script of the target, or -1.

	// transforms holds the transform of each script once made, or none
	// if there is none.
	transforms [256]atomic.Pointer[transform]
}

// none stands for the lack of a transform in anyTransform.transforms.
var none = new(transform)

// newAny returns the transform of an ID Any-Target/Variant.
func newAny(id string) *transform {
	_, target, variant, _ := rbt.SplitID(id)
	a := &anyTransform{target: target, targetScript: -1}
	if v, ok := scriptCode(target); ok {
		a.targetScript = int(v)
	}
	if variant != "" {
		a.target += "/" + variant
	}
	return &transform{h: a}
}

func (a *anyTransform) handle(t *text, pos *position, st *state) {
	allStart, allLimit := pos.start, pos.limit
	textStart, textLimit := pos.contextStart, pos.contextLimit
	limit := textStart
	// Each run of a script takes in the code points of the scripts Common
	// and Inherited around it, as ICU's ScriptRunIterator.
	for limit < textLimit {
		start := limit
		for start > textStart {
			if s := scriptOf(t.at(start - 1)); s != scriptCommon && s != scriptInherited {
				break
			}
			start--
		}
		script := -1
		for ; limit < textLimit; limit++ {
			s := scriptOf(t.at(limit))
			if s == scriptCommon || s == scriptInherited {
				continue
			}
			if script < 0 {
				script = s
			} else if s != script {
				break
			}
		}
		if limit <= allStart {
			continue // A run in the context before the text.
		}
		tr := a.transform(script)
		if tr == nil {
			pos.start = limit
			continue
		}
		pos.start = max(allStart, start)
		pos.limit = min(allLimit, limit)
		runLimit := pos.limit
		tr.run(t, pos, st)
		delta := pos.limit - runLimit
		allLimit += delta
		limit += delta
		textLimit += delta
		if limit >= allLimit {
			break
		}
	}
	pos.limit = allLimit
}

// transform returns the transform from script to the target, or nil, as
// ICU's AnyTransliterator::getTransliterator: Script-Target. ICU4C would
// then try Script-Latin;Latin-Target, but passes it the error of the first
// try, so that it fails.
func (a *anyTransform) transform(script int) *transform {
	if script < 0 || script == a.targetScript {
		return nil
	}
	tr := a.transforms[script].Load()
	if tr == nil {
		short := ucd().scripts[script][0]
		var err error
		if tr, err = newTransform(short + "-" + a.target); err != nil {
			tr = none
		}
		if !a.transforms[script].CompareAndSwap(nil, tr) {
			tr = a.transforms[script].Load()
		}
	}
	if tr == none {
		return nil
	}
	return tr
}
