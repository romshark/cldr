package ldmlkeyboard

import "encoding/binary"

// encoder writes the data of a keyboard as varints.
type encoder struct {
	b            []byte
	elems, insts int // The numbers of elements and instructions written.
}

func (e *encoder) uint(v int) { e.b = binary.AppendUvarint(e.b, uint64(v)) }

func (e *encoder) int(v int) { e.b = binary.AppendVarint(e.b, int64(v)) }

func (e *encoder) bool(v bool) {
	if v {
		e.uint(1)
	} else {
		e.uint(0)
	}
}

func (e *encoder) string(s string) {
	e.uint(len(s))
	e.b = append(e.b, s...)
}

func (e *encoder) ints(v []int) {
	e.uint(len(v))
	for _, x := range v {
		e.uint(x)
	}
}

func (e *encoder) elements(r []rune) {
	e.elems += len(r)
	e.uint(len(r))
	for _, c := range r {
		e.uint(int(c))
	}
}

// Encode returns the data of kb, which package keyboard decodes.
// The data starts with the numbers of elements and instructions it holds.
func Encode(kb *Keyboard) []byte {
	var e encoder
	for _, s := range kb.info {
		e.string(s)
	}
	e.uint(len(kb.locales))
	for _, l := range kb.locales {
		e.string(l)
	}
	e.bool(kb.raw)
	e.uint(len(kb.keys))
	for _, k := range kb.keys {
		e.string(k.id)
		e.elements(k.output)
		e.string(k.display)
		e.uint(btoi(k.gap) | btoi(k.stretch)<<1)
		e.uint(k.width)
		e.string(k.layerID)
		e.ints(k.longPress)
		e.uint(k.longPressDefault + 1)
		e.ints(k.multiTap)
		e.uint(len(k.flicks))
		for _, f := range k.flicks {
			e.ints(f.directions)
			e.uint(f.key)
		}
	}
	e.uint(len(kb.layers))
	for _, l := range kb.layers {
		e.uint(l.form)
		e.uint(l.minWidth)
		e.string(l.id)
		e.ints(l.modifiers)
		e.uint(len(l.rows))
		for _, r := range l.rows {
			e.ints(r)
		}
	}
	e.uint(len(kb.classes))
	for _, c := range kb.classes {
		e.bool(c.negate)
		e.uint(len(c.ranges) / 2)
		prev := rune(-1)
		for i := 0; i < len(c.ranges); i += 2 {
			e.uint(int(c.ranges[i] - prev - 1))
			e.uint(int(c.ranges[i+1] - c.ranges[i]))
			prev = c.ranges[i+1]
		}
	}
	e.uint(len(kb.sets))
	for _, s := range kb.sets {
		e.uint(len(s))
		for _, item := range s {
			e.elements(item)
		}
	}
	e.uint(len(kb.maps))
	for _, m := range kb.maps {
		e.uint(m.group)
		e.uint(m.from)
		e.uint(m.to)
	}
	for _, groups := range kb.transforms {
		e.uint(len(groups))
		for _, g := range groups {
			e.uint(len(g.transforms))
			for _, t := range g.transforms {
				if lit, ok := literal(t.from.prog); ok {
					e.uint(0)
					e.elements(lit)
				} else {
					e.insts += len(t.from.prog)
					e.uint(len(t.from.prog))
					for _, inst := range t.from.prog {
						e.uint(int(inst))
					}
					e.uint(t.from.min)
					e.uint(t.from.max)
				}
				e.elements(t.to)
			}
			e.uint(len(g.reorders))
			for _, r := range g.reorders {
				e.elements(r.from)
				e.elements(r.before)
				e.uint(btoi(r.order != nil) | btoi(r.tertiary != nil)<<1 |
					btoi(r.tertiaryBase != nil)<<2 | btoi(r.preBase != nil)<<3)
				for i := range r.from {
					if r.order != nil {
						e.int(int(r.order[i]))
					}
					if r.tertiary != nil {
						e.int(int(r.tertiary[i]))
					}
					if r.tertiaryBase != nil {
						e.bool(r.tertiaryBase[i])
					}
					if r.preBase != nil {
						e.bool(r.preBase[i])
					}
				}
			}
		}
	}
	b := binary.AppendUvarint(nil, uint64(e.elems))
	b = binary.AppendUvarint(b, uint64(e.insts))
	return append(b, e.b...)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// literal returns the elements that prog matches if it matches just them.
func literal(prog []uint32) ([]rune, bool) {
	var lit []rune
	for _, inst := range prog[:len(prog)-1] {
		if inst&(1<<opBits-1) != opChar {
			return nil, false
		}
		lit = append(lit, rune(inst>>opBits))
	}
	return lit, true
}
