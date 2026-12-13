package keyboard

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/genkeyboard

// Keyboard is a keyboard layout. It is safe for concurrent use.
type Keyboard struct {
	id      locale.Tag
	info    Info
	locales []locale.Tag
	// raw keeps text unnormalized, as normalization="disabled" asks.
	raw     bool
	keys    []Key  // Sorted by ID.
	outputs []span // The outputs of keys, with markers.
	layers  []layer
	classes []class
	sets    [][]span
	maps    []mapping
	simple  []group
	bksp    []group
	// elems and insts hold the elements and pattern instructions that spans refer to.
	elems []rune
	insts []uint32
}

// Info describes a keyboard.
type Info struct {
	Name string // Such as Naijíriá Píjin.
	// Author and Attribution name the author of the keyboard and the
	// organization of its standard, if any.
	Author, Attribution string
	// Layout names the arrangement of the letters, such as QWERTY.
	// Indicator labels the keyboard in a language switcher, such as FR.
	Layout, Indicator string
}

// Key is a key of a keyboard.
type Key struct {
	ID      string  // Such as a or e-acute.
	Output  string  // The text that the key emits, without markers.
	Display string  // The text of the keycap.
	Gap     bool    // An empty space in a row.
	Width   float64 // In widths of a standard key, such as 1.5.
	// Stretch reports whether the key fills the free space of its row of
	// a touch layout, as space bars do.
	Stretch bool
	// LayerID is the touch layer that the key switches to, if any.
	LayerID string
	// LongPress holds the keys that a long press offers, and
	// LongPressDefault the one that it selects first.
	LongPress        []string
	LongPressDefault string
	// MultiTap holds the keys that two taps, three taps and so on emit.
	MultiTap []string
	Flicks   []Flick
}

// Flick is a flick of a touch key along Path, which emits the key KeyID.
type Flick struct {
	Path  []Direction
	KeyID string
}

// Direction is a direction of a flick.
type Direction uint8

const (
	North Direction = iota
	NorthEast
	East
	SouthEast
	South
	SouthWest
	West
	NorthWest
)

var directionNames = [...]string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}

// String returns the name of d in CLDR, such as nw for NorthWest.
func (d Direction) String() string {
	if int(d) < len(directionNames) {
		return directionNames[d]
	}
	return "unknown"
}

// Form is the form of a keyboard: touch or the arrangement of the keys of
// a hardware keyboard.
type Form uint8

const (
	Touch Form = iota
	ABNT2      // Brazilian, with 103 keys.
	ISO        // European, with 102 keys.
	JIS        // Japanese, with 109 keys.
	KS         // Korean.
	US         // ANSI, with 101 keys.
)

var formNames = [...]string{"touch", "abnt2", "iso", "jis", "ks", "us"}

// String returns the ID of f in CLDR, such as iso.
func (f Form) String() string {
	if int(f) < len(formNames) {
		return formNames[f]
	}
	return "unknown"
}

// Modifiers is a set of modifier keys that are down.
// In the modifiers of a [Layer], Alt and Ctrl stand for either key.
type Modifiers uint8

const (
	Shift Modifiers = 1 << iota
	Caps
	AltL
	AltR
	CtrlL
	CtrlR
	// Other matches the modifiers that the other layers don't match.
	Other

	Alt  = AltL | AltR
	Ctrl = CtrlL | CtrlR
)

// match reports whether the modifiers down match m, the modifiers of a layer.
func (m Modifiers) match(down Modifiers) bool {
	return m&(Shift|Caps) == down&(Shift|Caps) &&
		matchSide(m&Alt, down&Alt, Alt) && matchSide(m&Ctrl, down&Ctrl, Ctrl)
}

func matchSide(m, down, either Modifiers) bool {
	if m == either {
		return down != 0
	}
	return m == down
}

// Layer is a layer of keys of a touch or hardware layout.
type Layer struct {
	// ID identifies the touch layers, which keys switch to by their [Key.LayerID].
	// A touch layout starts with the layer base.
	ID   string
	Form Form
	// MinDeviceWidth is the width of the smallest device for the layer,
	// in millimeters, or 0.
	MinDeviceWidth int
	// Modifiers holds the sets of modifier keys that select a hardware layer,
	// 0 for the base layer. Touch layers have none.
	Modifiers []Modifiers
	Rows      [][]Key
}

type layer struct {
	id        string
	form      Form
	minWidth  int
	modifiers []Modifiers
	rows      [][]int
}

// mapping replaces the item of the set from that capture group group holds
// with the item of the set to at the same index, as $[1:to] does.
// Both index Keyboard.sets.
type mapping struct{ group, from, to int }

// group is a transformGroup, of transforms or reorders.
type group struct {
	transforms *transformGroup
	reorders   reorderGroup
}

// loaded holds the keyboards by index in keyboardIDs as New decodes them.
var loaded [len(keyboardEnds)]atomic.Pointer[Keyboard]

// New returns the keyboard with the ID id, such as fr or fr-t-k0-test,
// which [IDs] lists.
func New(id locale.Tag) (*Keyboard, bool) {
	var buf [32]byte
	key, _ := id.AppendText(buf[:0])
	i, ok := phash.Find(&keyboardIDs, key)
	if !ok {
		return nil, false
	}
	if kb := loaded[i].Load(); kb != nil {
		return kb, true
	}
	kb := decode(id, data(i))
	if !loaded[i].CompareAndSwap(nil, kb) {
		kb = loaded[i].Load()
	}
	return kb, true
}

// data returns the data of keyboard i in keyboardIDs.
func data(i int) string {
	start := uint32(0)
	if i > 0 {
		start = keyboardEnds[i-1]
	}
	return keyboardData[start:keyboardEnds[i]]
}

// IDs returns the IDs of the keyboards, sorted.
func IDs() []locale.Tag {
	ids := make([]string, keyboardIDs.Len())
	for i := range ids {
		ids[i] = keyboardIDs.Key(i)
	}
	slices.Sort(ids)
	tags := make([]locale.Tag, len(ids))
	for i, id := range ids {
		tags[i] = locale.MustParse(id)
	}
	return tags
}

// ID returns the ID of k, such as fr-t-k0-test.
func (k *Keyboard) ID() locale.Tag { return k.id }

// Info returns the description of k.
func (k *Keyboard) Info() Info { return k.info }

// Locales returns the locales that k also serves.
func (k *Keyboard) Locales() []locale.Tag { return slices.Clone(k.locales) }

// Key returns the key of k with the ID id.
func (k *Keyboard) Key(id string) (Key, bool) {
	i, ok := k.keyIndex(id)
	if !ok {
		return Key{}, false
	}
	return k.keys[i], true
}

func (k *Keyboard) keyIndex(id string) (int, bool) {
	return slices.BinarySearchFunc(k.keys, id, func(k Key, id string) int {
		return strings.Compare(k.ID, id)
	})
}

// Layers returns the layers of k.
func (k *Keyboard) Layers() []Layer {
	layers := make([]Layer, len(k.layers))
	for i, l := range k.layers {
		layers[i] = k.layer(&l)
	}
	return layers
}

func (k *Keyboard) layer(l *layer) Layer {
	rows := make([][]Key, len(l.rows))
	for i, r := range l.rows {
		rows[i] = make([]Key, len(r))
		for j, key := range r {
			rows[i][j] = k.keys[key]
		}
	}
	return Layer{
		ID:             l.id,
		Form:           l.form,
		MinDeviceWidth: l.minWidth,
		Modifiers:      slices.Clone(l.modifiers),
		Rows:           rows,
	}
}

// Layer returns the layer of the hardware form f that the modifiers down select.
// Layers match the modifiers exactly, and Other matches those that
// no other layer matches.
func (k *Keyboard) Layer(f Form, down Modifiers) (Layer, bool) {
	if l := k.hardwareLayer(f, down); l != nil {
		return k.layer(l), true
	}
	return Layer{}, false
}

func (k *Keyboard) hardwareLayer(f Form, down Modifiers) *layer {
	var other *layer
	for i := range k.layers {
		l := &k.layers[i]
		if l.form != f || f == Touch {
			continue
		}
		for _, m := range l.modifiers {
			if m == Other {
				other = l
			} else if m.match(down) {
				return l
			}
		}
	}
	return other
}

// KeyAt returns the key of the hardware form f with the scan code code
// that the modifiers down select. Scan codes are those of set 1,
// such as 0x10 for Q on a US keyboard.
func (k *Keyboard) KeyAt(f Form, code byte, down Modifiers) (Key, bool) {
	l := k.hardwareLayer(f, down)
	if l == nil || code == 0 {
		return Key{}, false
	}
	row, col := 0, 0
	for _, c := range []byte(scanCodes[f-1]) {
		switch c {
		case code:
			if row < len(l.rows) && col < len(l.rows[row]) {
				if key := k.keys[l.rows[row][col]]; !key.Gap {
					return key, true
				}
			}
			return Key{}, false
		case 0:
			row, col = row+1, 0
		default:
			col++
		}
	}
	return Key{}, false
}

// decoder reads the varints of the data of a keyboard.
type decoder struct {
	s  string
	kb *Keyboard
}

func (d *decoder) uint() int {
	var v uint64
	for shift := 0; ; shift += 7 {
		b := d.s[0]
		d.s = d.s[1:]
		v |= uint64(b&0x7f) << shift
		if b < 0x80 {
			return int(v)
		}
	}
}

func (d *decoder) int() int {
	v := uint64(d.uint())
	return int(int64(v>>1) ^ -int64(v&1))
}

func (d *decoder) bool() bool { return d.uint() != 0 }

func (d *decoder) string() string {
	n := d.uint()
	s := d.s[:n]
	d.s = d.s[n:]
	return s
}

func (d *decoder) ints() []int {
	v := make([]int, d.uint())
	for i := range v {
		v[i] = d.uint()
	}
	return v
}

// elements adds elements to Keyboard.elems and returns where they are.
func (d *decoder) elements() span {
	start := len(d.kb.elems)
	for range d.uint() {
		d.kb.elems = append(d.kb.elems, rune(d.uint()))
	}
	return span{uint32(start), uint32(len(d.kb.elems))}
}

// span is a slice of Keyboard.elems or Keyboard.insts.
type span struct{ start, end uint32 }

func (s span) len() int { return int(s.end - s.start) }

func (k *Keyboard) elements(s span) []rune { return k.elems[s.start:s.end:s.end] }

// decode returns the keyboard of data, which ldmlkeyboard.Encode writes.
func decode(id locale.Tag, data string) *Keyboard {
	kb := &Keyboard{id: id}
	d := &decoder{data, kb}
	kb.elems = make([]rune, 0, d.uint())
	kb.insts = make([]uint32, 0, d.uint())
	kb.info.Name = d.string()
	kb.info.Author = d.string()
	kb.info.Layout = d.string()
	kb.info.Indicator = d.string()
	kb.info.Attribution = d.string()
	kb.locales = make([]locale.Tag, d.uint())
	for i := range kb.locales {
		kb.locales[i] = locale.MustParse(d.string())
	}
	kb.raw = d.bool()
	kb.keys = make([]Key, d.uint())
	kb.outputs = make([]span, len(kb.keys))
	type gestures struct {
		longPress        []int
		longPressDefault int
		multiTap         []int
		flicks           []int // Key indexes, by Flick.
	}
	g := make([]gestures, len(kb.keys))
	for i := range kb.keys {
		k := &kb.keys[i]
		k.ID = d.string()
		kb.outputs[i] = d.elements()
		k.Output = text(kb.elements(kb.outputs[i]))
		k.Display = d.string()
		flags := d.uint()
		k.Gap, k.Stretch = flags&1 != 0, flags&2 != 0
		k.Width = float64(d.uint()) / 100
		k.LayerID = d.string()
		g[i].longPress = d.ints()
		g[i].longPressDefault = d.uint() - 1
		g[i].multiTap = d.ints()
		if n := d.uint(); n > 0 {
			k.Flicks = make([]Flick, n)
		}
		for j := range k.Flicks {
			dirs := d.ints()
			k.Flicks[j].Path = make([]Direction, len(dirs))
			for i, v := range dirs {
				k.Flicks[j].Path[i] = Direction(v)
			}
			g[i].flicks = append(g[i].flicks, d.uint())
		}
	}
	ids := func(keys []int) []string {
		if len(keys) == 0 {
			return nil
		}
		s := make([]string, len(keys))
		for i, k := range keys {
			s[i] = kb.keys[k].ID
		}
		return s
	}
	for i := range kb.keys {
		k := &kb.keys[i]
		k.LongPress = ids(g[i].longPress)
		if d := g[i].longPressDefault; d >= 0 {
			k.LongPressDefault = kb.keys[d].ID
		}
		k.MultiTap = ids(g[i].multiTap)
		for j, f := range g[i].flicks {
			k.Flicks[j].KeyID = kb.keys[f].ID
		}
	}
	kb.layers = make([]layer, d.uint())
	for i := range kb.layers {
		l := &kb.layers[i]
		l.form = Form(d.uint())
		l.minWidth = d.uint()
		l.id = d.string()
		for _, m := range d.ints() {
			l.modifiers = append(l.modifiers, Modifiers(m))
		}
		l.rows = make([][]int, d.uint())
		for j := range l.rows {
			l.rows[j] = d.ints()
		}
	}
	kb.classes = make([]class, d.uint())
	for i := range kb.classes {
		c := &kb.classes[i]
		c.negate = d.bool()
		c.ranges = make([]rune, 2*d.uint())
		prev := rune(-1)
		for j := 0; j < len(c.ranges); j += 2 {
			c.ranges[j] = prev + 1 + rune(d.uint())
			c.ranges[j+1] = c.ranges[j] + rune(d.uint())
			prev = c.ranges[j+1]
		}
	}
	kb.sets = make([][]span, d.uint())
	for i := range kb.sets {
		kb.sets[i] = make([]span, d.uint())
		for j := range kb.sets[i] {
			kb.sets[i][j] = d.elements()
		}
	}
	kb.maps = make([]mapping, d.uint())
	for i := range kb.maps {
		kb.maps[i] = mapping{d.uint(), d.uint(), d.uint()}
	}
	kb.simple = d.groups()
	kb.bksp = d.groups()
	return kb
}

func (d *decoder) groups() []group {
	groups := make([]group, d.uint())
	for i := range groups {
		g := &groups[i]
		if n := d.uint(); n > 0 {
			g.transforms = d.transforms(n)
		}
		g.reorders = make(reorderGroup, d.uint())
		for j := range g.reorders {
			ro := &g.reorders[j]
			ro.from = d.elements()
			ro.before = d.elements()
			has := d.uint()
			n := ro.from.len()
			if has&1 != 0 {
				ro.order = make([]int8, n)
			}
			if has&2 != 0 {
				ro.tertiary = make([]int8, n)
			}
			if has&4 != 0 {
				ro.tertiaryBase = make([]bool, n)
			}
			if has&8 != 0 {
				ro.preBase = make([]bool, n)
			}
			for k := range n {
				if ro.order != nil {
					ro.order[k] = int8(d.int())
				}
				if ro.tertiary != nil {
					ro.tertiary[k] = int8(d.int())
				}
				if ro.tertiaryBase != nil {
					ro.tertiaryBase[k] = d.bool()
				}
				if ro.preBase != nil {
					ro.preBase[k] = d.bool()
				}
			}
		}
		slices.SortStableFunc(g.reorders, func(a, b reorder) int {
			if a.from.len() != b.from.len() {
				return b.from.len() - a.from.len()
			}
			return b.before.len() - a.before.len()
		})
	}
	return groups
}

// transforms decodes the n transforms of a transformGroup.
func (d *decoder) transforms(n int) *transformGroup {
	kb := d.kb
	t := &transformGroup{rules: make([]rule, n)}
	literals := 0
	for i := range t.rules {
		r := &t.rules[i]
		if n := d.uint(); n == 0 {
			r.from = d.elements()
			literals++
			if l := r.from.len(); !slices.Contains(t.literalLens, l) {
				t.literalLens = append(t.literalLens, l)
			}
		} else {
			start := len(kb.insts)
			for range n {
				kb.insts = append(kb.insts, uint32(d.uint()))
			}
			r.from = span{uint32(start), uint32(len(kb.insts))}
			r.min, r.max = uint16(d.uint()), uint16(d.uint())
			t.patterns = append(t.patterns, int32(i))
		}
		r.to = d.elements()
	}
	slices.Sort(t.literalLens)
	if literals == 0 {
		return t
	}
	// Keep the table less than 2/3 full.
	t.shift = 32
	for 1<<(32-t.shift) <= literals+literals/2 {
		t.shift--
	}
	t.literals = make([]int32, 1<<(32-t.shift))
	for i := range t.rules {
		r := &t.rules[i]
		if r.max != 0 {
			continue
		}
		e := kb.elements(r.from)
		for j := t.slot(e); ; j = (j + 1) & (len(t.literals) - 1) {
			if t.literals[j] == 0 {
				t.literals[j] = int32(i) + 1
				break
			}
			if slices.Equal(kb.elements(t.rules[t.literals[j]-1].from), e) {
				break
			}
		}
	}
	return t
}

// text returns the code points of the elements e without markers.
func text(e []rune) string {
	var b strings.Builder
	for _, c := range e {
		if c <= maxRune {
			b.WriteRune(c)
		}
	}
	return b.String()
}
