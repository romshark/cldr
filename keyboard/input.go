package keyboard

import "slices"

// Input is the text before the cursor, which keystrokes edit.
// It keeps the markers that dead keys leave between keystrokes.
// An Input isn't safe for concurrent use.
type Input struct {
	kb *Keyboard
	// b holds the elements of the text, in NFD unless the keyboard disables
	// normalization.
	b   []rune
	tmp []rune
	n   normalizer
	r   reorderer
}

// NewInput returns an Input that starts with the text context.
func (k *Keyboard) NewInput(context string) *Input {
	in := &Input{kb: k, b: []rune(context)}
	in.normalize(0)
	return in
}

// String returns the text of in, in NFC unless the keyboard disables
// normalization.
func (in *Input) String() string {
	if in.kb.raw {
		return text(in.b)
	}
	in.tmp = appendNFC(in.tmp[:0], in.b)
	return string(in.tmp)
}

// Press presses the key id and reports whether the keyboard has it.
// Input doesn't track layers, so Press takes any key, and keys that only
// switch layers, such as shift, emit nothing.
func (in *Input) Press(id string) bool {
	i, ok := in.kb.keyIndex(id)
	if !ok {
		return false
	}
	in.emit(in.kb.elements(in.kb.outputs[i]))
	return true
}

// LongPress emits the long-press key i of the key id, counting from 1.
// With i 0, it emits [Key.LongPressDefault], or else the first.
// It reports whether there is such a key.
func (in *Input) LongPress(id string, i int) bool {
	k, ok := in.kb.Key(id)
	switch {
	case !ok || i < 0 || i > len(k.LongPress) || len(k.LongPress) == 0:
		return false
	case i > 0:
		return in.Press(k.LongPress[i-1])
	case k.LongPressDefault != "":
		return in.Press(k.LongPressDefault)
	}
	return in.Press(k.LongPress[0])
}

// MultiTap taps the key id taps times in quick succession, which emits
// the key or one of its [Key.MultiTap] keys. It reports whether the key has as many.
func (in *Input) MultiTap(id string, taps int) bool {
	k, ok := in.kb.Key(id)
	switch {
	case !ok || taps < 1 || taps-1 > len(k.MultiTap):
		return false
	case taps == 1:
		return in.Press(id)
	}
	return in.Press(k.MultiTap[taps-2])
}

// Flick flicks the key id along path and reports whether the key has such a flick.
func (in *Input) Flick(id string, path ...Direction) bool {
	k, ok := in.kb.Key(id)
	if !ok {
		return false
	}
	for _, f := range k.Flicks {
		if slices.Equal(f.Path, path) {
			return in.Press(f.KeyID)
		}
	}
	return false
}

// Emit types s as if a key emitted it.
func (in *Input) Emit(s string) { in.emit([]rune(s)) }

// Backspace deletes text before the cursor as the backspace transforms of
// the keyboard tell, or else the last code point with the markers around it.
func (in *Input) Backspace() {
	if len(in.b) == 0 || in.transform(in.kb.bksp) {
		return
	}
	i := len(in.b)
	for i > 0 && in.b[i-1] > maxRune {
		i--
	}
	if i > 0 {
		i--
	}
	for i > 0 && in.b[i-1] > maxRune {
		i--
	}
	in.b = in.b[:i]
}

func (in *Input) emit(out []rune) {
	if len(out) == 0 {
		return
	}
	start := len(in.b)
	in.b = append(in.b, out...)
	in.normalize(start)
	in.transform(in.kb.simple)
}

func (in *Input) normalize(start int) {
	if !in.kb.raw {
		in.b = in.n.normalize(in.b, start)
	}
}

// transform runs groups at the end of the text and reports whether any of
// their transforms matched.
func (in *Input) transform(groups []group) bool {
	matched := false
	for _, g := range groups {
		if g.transforms == nil {
			var changed bool
			if in.b, changed = in.r.apply(in.kb, g.reorders, in.b); changed {
				in.normalize(0)
			}
			continue
		}
		m, ok := g.transforms.find(in.kb, in.b)
		if !ok {
			continue
		}
		matched = true
		in.tmp = in.kb.replace(in.tmp[:0], &g.transforms.rules[m.rule], &m, in.b)
		in.b = append(in.b[:m.start], in.tmp...)
		in.normalize(m.start)
	}
	return matched
}
