package ldmlkeyboard

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Forms holds the forms in the order of keyboard.Form.
var Forms = []string{"touch", "abnt2", "iso", "jis", "ks", "us"}

// directions holds the directions of flicks in the order of keyboard.Direction.
var directions = []string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}

// The modifiers in the bits of keyboard.Modifiers.
const (
	modShift = 1 << iota
	modCaps
	modAltL
	modAltR
	modCtrlL
	modCtrlR
	modOther
	modAlt  = modAltL | modAltR
	modCtrl = modCtrlL | modCtrlR
)

var modifierBits = map[string]int{
	"none": 0, "shift": modShift, "caps": modCaps, "alt": modAlt, "altL": modAltL,
	"altR": modAltR, "ctrl": modCtrl, "ctrlL": modCtrlL, "ctrlR": modCtrlR,
	"other": modOther,
}

// Keyboard is a built keyboard, which [Encode] writes for package keyboard.
type Keyboard struct {
	ID      string
	info    [5]string // Name, author, layout, indicator and attribution.
	locales []string
	// raw keeps text unnormalized, as normalization="disabled" asks.
	raw     bool
	keys    []key // Sorted by ID.
	layers  []layer
	classes []class
	sets    [][][]rune
	maps    []mapping
	// transforms holds the groups of the simple and backspace transforms.
	transforms [2][]group
}

type key struct {
	id               string
	output           []rune
	display          string
	gap, stretch     bool
	width            int // In hundredths of a key.
	layerID          string
	longPress        []int
	longPressDefault int // -1 if none.
	multiTap         []int
	flicks           []flick
}

type flick struct {
	directions []int
	key        int
}

type layer struct {
	id        string
	form      int
	minWidth  int
	modifiers []int
	rows      [][]int
}

// mapping replaces the item of the set from that capture group group holds
// with the item of the set to at the same index, as $[1:to] does.
// Both index Keyboard.sets.
type mapping struct{ group, from, to int }

// group holds the transforms or the reorders of a transformGroup.
type group struct {
	transforms []transform
	reorders   []reorder
}

type transform struct {
	from *pattern
	to   []rune
}

// reorder holds a reorder with its values for each element of from.
// Its elements are code points or classBase plus a class.
type reorder struct {
	from, before []rune
	order        []int8 // nil if missing, as for the others.
	tertiary     []int8
	tertiaryBase []bool
	preBase      []bool
}

// builder builds a keyboard from its model.
type builder struct {
	cldr     fs.FS
	nfdFunc  func([]rune) []rune
	kb       *Keyboard
	vars     variables
	classIdx map[string]int
	setIdx   map[string]int
	mapIndex map[mapping]int
}

// CLDRVersion is the major version of CLDR of the keyboards,
// which imports must not exceed.
const CLDRVersion = 49

// Build returns the keyboard of the file name in cldr, which holds the imports
// of CLDR in the folder import. Its ID is the file name without .xml.
// nfd returns elements in NFD, where markers, which are above U+10FFFF,
// stay before the code point after them.
func Build(cldr fs.FS, name string, nfd func([]rune) []rune) (*Keyboard, error) {
	m, err := readXML[ModelKeyboard](cldr, name)
	if err != nil {
		return nil, err
	}
	b := newBuilder(cldr, strings.TrimSuffix(path.Base(name), ".xml"), nfd)
	if err := b.build(m); err != nil {
		return nil, fmt.Errorf("%s: %w", path.Base(name), err)
	}
	return b.kb, nil
}

func newBuilder(cldr fs.FS, id string, nfd func([]rune) []rune) *builder {
	return &builder{
		cldr:    cldr,
		nfdFunc: nfd,
		kb:      &Keyboard{ID: id},
		vars: variables{
			strings: make(map[string][]rune),
			sets:    make(map[string][][]rune),
			usets:   make(map[string]ranges),
			markers: make(map[string]int),
		},
		classIdx: make(map[string]int),
		setIdx:   make(map[string]int),
		mapIndex: make(map[mapping]int),
	}
}

func readXML[T any](cldr fs.FS, name string) (*T, error) {
	data, err := fs.ReadFile(cldr, name)
	if err != nil {
		return nil, err
	}
	v := new(T)
	if err := xml.Unmarshal(data, v); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}

// load reads the file of the import imp, whose root element is of the kind
// of the element that holds imp.
func load[T any](b *builder, imp ModelImport) (*T, error) {
	version, file, ok := strings.Cut(imp.Path, "/")
	v, err := strconv.Atoi(version)
	if imp.Base != "cldr" || !ok || err != nil || v > CLDRVersion ||
		strings.Contains(file, "/") {
		return nil, fmt.Errorf("import %s %s isn't one of CLDR %d", imp.Base, imp.Path,
			CLDRVersion)
	}
	return readXML[T](b.cldr, path.Join("import", file))
}

func (b *builder) build(m *ModelKeyboard) error {
	kb := b.kb
	kb.info = [5]string{
		m.Info.Name, m.Info.Author, m.Info.Layout, m.Info.Indicator,
		m.Info.Attribution,
	}
	if kb.info[0] == "" {
		return errors.New("no info name")
	}
	if ind, err := b.vars.text(kb.info[3]); err == nil {
		kb.info[3] = text(ind)
	}
	for _, l := range m.Locales {
		kb.locales = append(kb.locales, l.ID)
	}
	switch m.Settings.Normalization {
	case "":
	case "disabled":
		kb.raw = true
	default:
		return fmt.Errorf("unknown normalization %q", m.Settings.Normalization)
	}
	if err := b.variables(m.Variables); err != nil {
		return err
	}
	keys, err := b.keys(m.Keys)
	if err != nil {
		return err
	}
	flicks, err := b.flicks(m.Flicks)
	if err != nil {
		return err
	}
	if err := b.forms(m.Forms); err != nil {
		return err
	}
	if err := b.layers(m.Layers, keys, flicks); err != nil {
		return err
	}
	if err := b.displays(m.Displays); err != nil {
		return err
	}
	for _, t := range m.Transforms {
		if err := b.transforms(t); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) variables(m ModelVariables) error {
	for _, v := range m.Variables {
		kind := v.XMLName.Local
		if kind == "import" {
			imp, err := load[ModelVariables](b, ModelImport{v.Base, v.Path})
			if err != nil {
				return err
			}
			if err := b.variables(*imp); err != nil {
				return err
			}
			continue
		}
		if !isVarID(v.ID) {
			return fmt.Errorf("bad variable id %q", v.ID)
		}
		var err error
		switch kind {
		case "string":
			b.vars.strings[v.ID], err = b.vars.text(v.Value)
		case "set":
			b.vars.sets[v.ID], err = b.vars.set(v.Value)
		case "uset":
			var rest string
			b.vars.usets[v.ID], rest, err = b.vars.uset(strings.TrimSpace(v.Value))
			if err == nil && rest != "" {
				err = fmt.Errorf("uset %s: trailing %q", v.ID, rest)
			}
		default:
			err = fmt.Errorf("unknown variable %s", kind)
		}
		if err != nil {
			return fmt.Errorf("variable %s: %w", v.ID, err)
		}
	}
	return nil
}

// modelKey holds a key of the model with its output.
type modelKey struct {
	ModelKey
	output []rune
}

// keys returns the keys by ID, with the implied keys and the imports,
// which later keys override.
func (b *builder) keys(m ModelKeys) (map[string]*modelKey, error) {
	keys := make(map[string]*modelKey)
	var add func(m ModelKeys) error
	add = func(m ModelKeys) error {
		for _, imp := range m.Imports {
			im, err := load[ModelKeys](b, imp)
			if err != nil {
				return err
			}
			if err := add(*im); err != nil {
				return err
			}
		}
		for _, k := range m.Keys {
			if !isNMToken(k.ID) {
				return fmt.Errorf("bad key id %q", k.ID)
			}
			out, err := b.vars.text(k.Output)
			if err != nil {
				return fmt.Errorf("key %s: %w", k.ID, err)
			}
			keys[k.ID] = &modelKey{k, out}
		}
		return nil
	}
	implied := ModelImport{"cldr", fmt.Sprintf("%d/keys-Latn-implied.xml", CLDRVersion)}
	m.Imports = append([]ModelImport{implied}, m.Imports...)
	return keys, add(m)
}

func (b *builder) flicks(m ModelFlicks) (map[string]ModelFlick, error) {
	flicks := make(map[string]ModelFlick)
	var add func(m ModelFlicks) error
	add = func(m ModelFlicks) error {
		for _, imp := range m.Imports {
			im, err := load[ModelFlicks](b, imp)
			if err != nil {
				return err
			}
			if err := add(*im); err != nil {
				return err
			}
		}
		for _, f := range m.Flicks {
			flicks[f.ID] = f
		}
		return nil
	}
	return flicks, add(m)
}

// forms fails on forms other than the implied ones, which package keyboard holds.
func (b *builder) forms(m ModelForms) error {
	if len(m.Imports) > 0 || len(m.Forms) > 0 {
		return errors.New("forms other than the implied ones")
	}
	return nil
}

// layers adds the layers and the keys that they reach, also by gestures.
func (b *builder) layers(m []ModelLayers, keys map[string]*modelKey,
	flicks map[string]ModelFlick,
) error {
	used := make(map[string]bool)
	var use func(id string) error
	use = func(id string) error {
		if used[id] {
			return nil
		}
		k, ok := keys[id]
		if !ok {
			return fmt.Errorf("unknown key %q", id)
		}
		used[id] = true
		ids := slices.Concat(strings.Fields(k.LongPressKeyIDs),
			strings.Fields(k.MultiTapKeyIDs))
		if k.FlickID != "" {
			f, ok := flicks[k.FlickID]
			if !ok {
				return fmt.Errorf("key %s: unknown flick %q", id, k.FlickID)
			}
			for _, s := range f.Segments {
				ids = append(ids, s.KeyID)
			}
		}
		for _, id := range ids {
			if err := use(id); err != nil {
				return err
			}
		}
		return nil
	}
	var all []ModelLayers
	for _, ls := range m {
		for _, imp := range ls.Imports {
			im, err := load[ModelLayers](b, imp)
			if err != nil {
				return err
			}
			ls.Layers = append(im.Layers, ls.Layers...)
		}
		all = append(all, ls)
	}
	for _, ls := range all {
		for _, l := range ls.Layers {
			for _, r := range l.Rows {
				for id := range strings.FieldsSeq(r.Keys) {
					if err := use(id); err != nil {
						return fmt.Errorf("layer %s%s: %w", l.ID, l.Modifiers, err)
					}
				}
			}
		}
	}
	ids := slices.Sorted(maps.Keys(used))
	index := make(map[string]int, len(ids))
	for i, id := range ids {
		index[id] = i
	}
	for _, id := range ids {
		k, err := b.key(keys[id], index, flicks)
		if err != nil {
			return fmt.Errorf("key %s: %w", id, err)
		}
		b.kb.keys = append(b.kb.keys, k)
	}
	for _, ls := range all {
		form := slices.Index(Forms, ls.FormID)
		if form < 0 {
			return fmt.Errorf("unknown form %q", ls.FormID)
		}
		minWidth := 0
		if ls.MinDeviceWidth != "" {
			w, err := strconv.Atoi(ls.MinDeviceWidth)
			if err != nil || w < 1 || w > 999 {
				return fmt.Errorf("bad minDeviceWidth %q", ls.MinDeviceWidth)
			}
			minWidth = w
		}
		for _, l := range ls.Layers {
			ly := layer{id: l.ID, form: form, minWidth: minWidth}
			if form == 0 && l.ID == "" {
				return errors.New("touch layer without id")
			}
			if l.Modifiers != "" {
				var err error
				if ly.modifiers, err = parseModifiers(l.Modifiers); err != nil {
					return err
				}
			} else if form != 0 {
				return fmt.Errorf("hardware layer %s without modifiers", l.ID)
			}
			for _, r := range l.Rows {
				var row []int
				for id := range strings.FieldsSeq(r.Keys) {
					row = append(row, index[id])
				}
				ly.rows = append(ly.rows, row)
			}
			b.kb.layers = append(b.kb.layers, ly)
		}
	}
	return nil
}

// parseModifiers returns the bits of the modifier sets of s,
// such as "ctrlL altL, altR".
func parseModifiers(s string) ([]int, error) {
	var sets []int
	for set := range strings.SplitSeq(s, ",") {
		bits, n := 0, 0
		for c := range strings.FieldsSeq(set) {
			bit, ok := modifierBits[c]
			if !ok {
				return nil, fmt.Errorf("unknown modifier %q", c)
			}
			if bits&bit != 0 {
				return nil, fmt.Errorf("modifiers %q mix sides", s)
			}
			bits |= bit
			n++
		}
		if n == 0 || n > 1 && bits&modOther != 0 ||
			n > 1 && strings.Contains(" "+set+" ", " none ") {
			return nil, fmt.Errorf("bad modifiers %q", s)
		}
		sets = append(sets, bits)
	}
	return sets, nil
}

func (b *builder) key(m *modelKey, index map[string]int, flicks map[string]ModelFlick,
) (key, error) {
	k := key{
		id:               m.ID,
		output:           m.output,
		gap:              m.Gap == "true",
		stretch:          m.Stretch == "true",
		width:            100,
		layerID:          m.LayerID,
		longPressDefault: -1,
	}
	if m.Width != "" {
		w, err := strconv.ParseFloat(m.Width, 64)
		k.width = int(math.Round(w * 100))
		if err != nil || w <= 0 || w > 100 || math.Abs(float64(k.width)-w*100) > 1e-6 {
			return k, fmt.Errorf("bad width %q", m.Width)
		}
	}
	if k.gap && (len(k.output) > 0 || k.layerID != "") {
		return k, errors.New("gap with output")
	}
	for id := range strings.FieldsSeq(m.LongPressKeyIDs) {
		k.longPress = append(k.longPress, index[id])
	}
	if id := m.LongPressDefaultKeyID; id != "" {
		i, ok := index[id]
		if !ok || !slices.Contains(k.longPress, i) {
			return k, fmt.Errorf("long press default %q isn't a long press key", id)
		}
		k.longPressDefault = i
	}
	for id := range strings.FieldsSeq(m.MultiTapKeyIDs) {
		if id == m.ID {
			return k, errors.New("multi-tap key of itself")
		}
		k.multiTap = append(k.multiTap, index[id])
	}
	if m.FlickID != "" {
		for _, s := range flicks[m.FlickID].Segments {
			f := flick{key: index[s.KeyID]}
			for d := range strings.FieldsSeq(s.Directions) {
				i := slices.Index(directions, d)
				if i < 0 {
					return k, fmt.Errorf("unknown flick direction %q", d)
				}
				f.directions = append(f.directions, i)
			}
			if len(f.directions) == 0 {
				return k, errors.New("flick without directions")
			}
			k.flicks = append(k.flicks, f)
		}
	}
	return k, nil
}

// displays sets the displays of the keys: that of their ID, else that of
// their output, else their output.
func (b *builder) displays(m ModelDisplays) error {
	for _, imp := range m.Imports {
		im, err := load[ModelDisplays](b, imp)
		if err != nil {
			return err
		}
		m.Displays = append(im.Displays, m.Displays...)
	}
	base := []rune{'◌'}
	if m.Options.BaseCharacter != "" {
		var err error
		if base, err = b.vars.text(m.Options.BaseCharacter); err != nil {
			return err
		}
	}
	byID := make(map[string]string)
	byOutput := make(map[string]string)
	for _, d := range m.Displays {
		elems, err := b.vars.text(d.Display)
		if err != nil {
			return fmt.Errorf("display %q: %w", d.Display, err)
		}
		display := strings.ReplaceAll(text(elems), "\u25cc", text(base))
		switch {
		case d.KeyID != "" && d.Output == "":
			byID[d.KeyID] = display
		case d.Output != "" && d.KeyID == "":
			out, err := b.vars.text(d.Output)
			if err != nil {
				return fmt.Errorf("display %q: %w", d.Display, err)
			}
			byOutput[fmt.Sprint(b.nfdFunc(out))] = display
		default:
			return fmt.Errorf("display %q needs either output or keyId", d.Display)
		}
	}
	for i := range b.kb.keys {
		k := &b.kb.keys[i]
		if d, ok := byID[k.id]; ok {
			k.display = d
		} else if d, ok := byOutput[fmt.Sprint(b.nfdFunc(k.output))]; ok {
			k.display = d
		} else {
			k.display = text(k.output)
		}
	}
	return nil
}

// text returns the code points of elements without markers.
func text(elements []rune) string {
	var b strings.Builder
	for _, c := range elements {
		if c <= maxRune {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func (b *builder) transforms(m ModelTransforms) error {
	kind := slices.Index([]string{"simple", "backspace"}, m.Type)
	if kind < 0 {
		return fmt.Errorf("unknown transforms type %q", m.Type)
	}
	if len(b.kb.transforms[kind]) > 0 {
		return fmt.Errorf("transforms %s twice", m.Type)
	}
	for _, imp := range m.Imports {
		im, err := load[ModelTransforms](b, imp)
		if err != nil {
			return err
		}
		m.Groups = append(im.Groups, m.Groups...)
	}
	for _, mg := range m.Groups {
		for _, imp := range mg.Imports {
			im, err := load[ModelGroup](b, imp)
			if err != nil {
				return err
			}
			mg.Transforms = append(im.Transforms, mg.Transforms...)
			mg.Reorders = append(im.Reorders, mg.Reorders...)
		}
		var g group
		if len(mg.Transforms) > 0 && len(mg.Reorders) > 0 {
			return errors.New("transformGroup with transforms and reorders")
		}
		for _, t := range mg.Transforms {
			p, err := b.compilePattern(t.From)
			if err != nil {
				return err
			}
			tr := transform{from: p}
			if t.To != nil {
				if tr.to, err = b.compileReplacement(*t.To, p); err != nil {
					return fmt.Errorf("transform from %q: %w", t.From, err)
				}
			}
			g.transforms = append(g.transforms, tr)
		}
		for _, r := range mg.Reorders {
			ro, err := b.reorder(r)
			if err != nil {
				return fmt.Errorf("reorder from %q: %w", r.From, err)
			}
			g.reorders = append(g.reorders, ro)
		}
		if len(g.transforms)+len(g.reorders) > 0 {
			b.kb.transforms[kind] = append(b.kb.transforms[kind], g)
		}
	}
	return nil
}

func (b *builder) reorder(m ModelReorder) (reorder, error) {
	var r reorder
	var err error
	if r.from, err = b.reorderElements(m.From); err != nil {
		return r, err
	}
	if len(r.from) == 0 {
		return r, errors.New("empty from")
	}
	if r.before, err = b.reorderElements(m.Before); err != nil {
		return r, err
	}
	n := len(r.from)
	if r.order, err = parseList(m.Order, n, parseWeight); err != nil {
		return r, err
	}
	if r.tertiary, err = parseList(m.Tertiary, n, parseWeight); err != nil {
		return r, err
	}
	if r.tertiaryBase, err = parseList(m.TertiaryBase, n, parseBool); err != nil {
		return r, err
	}
	if r.preBase, err = parseList(m.PreBase, n, parseBool); err != nil {
		return r, err
	}
	for i := range n {
		tertiary := r.tertiary != nil && r.tertiary[i] != 0
		order := r.order != nil && r.order[i] != 0
		switch {
		case tertiary && order:
			return r, errors.New("tertiary with order")
		case tertiary && r.tertiaryBase != nil && r.tertiaryBase[i]:
			return r, errors.New("tertiary with tertiaryBase")
		case r.preBase != nil && r.preBase[i] && tertiary:
			return r, errors.New("tertiary with preBase")
		}
	}
	return r, nil
}

// reorderElements returns the elements of the from or before attribute s of
// a reorder: code points, and UnicodeSets as classBase plus a class.
func (b *builder) reorderElements(s string) ([]rune, error) {
	var r []rune
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		if s == "" {
			return r, nil
		}
		if s[0] == '[' {
			set, rest, err := b.vars.uset(s)
			if err != nil {
				return nil, err
			}
			r, s = append(r, classBase+rune(b.class(class{ranges: set}))), rest
			continue
		}
		if body, rest, ok := cutBracketed(s, "$["); ok {
			set, ok := b.vars.usets[body]
			if !ok {
				return nil, fmt.Errorf("unknown uset $[%s]", body)
			}
			r, s = append(r, classBase+rune(b.class(class{ranges: set}))), rest
			continue
		}
		item, rest, err := b.vars.textItem(s)
		if err != nil {
			return nil, err
		}
		for _, c := range item {
			if c > maxRune {
				return nil, errors.New("marker in a reorder")
			}
		}
		r, s = append(r, item...), rest
	}
}

// class returns the index of c in the classes of the keyboard.
func (b *builder) class(c class) int {
	k := fmt.Sprint(c.negate, c.ranges)
	i, ok := b.classIdx[k]
	if !ok {
		i = len(b.kb.classes)
		b.classIdx[k] = i
		b.kb.classes = append(b.kb.classes, c)
	}
	return i
}

// set returns the index of the set variable id in the sets of the keyboard,
// with its items normalized.
func (b *builder) set(id string) int {
	i, ok := b.setIdx[id]
	if !ok {
		i = len(b.kb.sets)
		b.setIdx[id] = i
		var items [][]rune
		for _, item := range b.vars.sets[id] {
			items = append(items, b.nfd(item))
		}
		b.kb.sets = append(b.kb.sets, items)
	}
	return i
}

// nfd returns s in NFD unless the keyboard disables normalization.
func (b *builder) nfd(s []rune) []rune {
	if b.kb.raw {
		return s
	}
	return b.nfdFunc(s)
}
