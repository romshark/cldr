package collate

import (
	"bytes"
	"slices"
	"strings"
	"sync"

	"github.com/romshark/cldr/internal/collation"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/gencollate

// Collator compares strings in the collation order of a locale.
// The zero value is the collation of [locale.Root].
type Collator struct {
	data     *collation.Data // nil for the zero value.
	settings collation.Settings
}

// dataSet locates a [collation.Data] in the tables: its trie, CE32s, CEs,
// contexts and unsafe code points, and the index of the CE32s of the Jamo in
// its CE32s, or -1 for those of the root, which is dataSets[0].
type dataSet struct {
	trie                 uint32
	ce32s, ces, contexts [2]uint32
	unsafe               [2]uint16
	jamo                 int32
}

// reordering holds the [collation.Settings] that reorder scripts.
type reordering struct {
	table            [256]byte
	ranges           []uint32
	minHighNoReorder uint32
}

// tailoring holds the data set and the options of a collation, and the index
// of its reordering, or -1. tailorings[0] is the root collation.
type tailoring struct {
	set     uint16
	options uint32
	reorder int16
}

// localeData holds the default tailoring of a locale and its n collation
// types in types from first, sorted by name.
type localeData struct{ def, first, n uint16 }

// typeData holds a collation type of a locale.
type typeData struct {
	name      string
	tailoring uint16
}

var (
	initOnce sync.Once
	datas    [len(dataSets)]collation.Data
	root     collation.Root
	norm     collation.Norm
)

func initData() {
	norm = collation.Norm{
		FCD:         collation.NewTrie(trieIndex[:], trieData[:], fcdTrie),
		Decomposed:  decomposed[:],
		DecompIndex: decompIndex[:],
		Decomp:      decomp,
	}
	root = collation.Root{
		Norm:           &norm,
		NumericPrimary: numericPrimary,
		Compressible:   compressible,
		ScriptStarts:   scriptStarts[:],
		Scripts:        scripts[:],
		ScriptIndexes:  scriptIndexes[:],
		SpecialIndex:   specialIndex,
	}
	for i := range dataSets {
		s := &dataSets[i]
		d := &datas[i]
		d.Trie = collation.NewTrie(trieIndex[:], trieData[:], int(s.trie))
		d.CE32s = ce32s[s.ce32s[0]:s.ce32s[1]:s.ce32s[1]]
		d.CEs = ces[s.ces[0]:s.ces[1]:s.ces[1]]
		d.Contexts = contexts[s.contexts[0]:s.contexts[1]:s.contexts[1]]
		d.Unsafe = unsafe[s.unsafe[0]:s.unsafe[1]:s.unsafe[1]]
		d.Root = &root
		if i > 0 {
			d.Base = &datas[0]
		}
		if s.jamo >= 0 {
			d.JamoCE32s = d.CE32s[s.jamo : s.jamo+collation.JamoCE32sLength]
		} else {
			d.JamoCE32s = datas[0].JamoCE32s
		}
	}
}

// New returns the collator of tag, as ICU's ucol_open does. The keyword co of
// tag selects a collation type, such as phonebk in de-u-co-phonebk, and the
// keywords ka, kb, kc, kf, kk, kn, kr, ks and kv set the [collation settings]
// that override those of the collation. New ignores unknown types, which take
// the default collation of the locale, and invalid settings.
//
// [collation settings]: https://www.unicode.org/reports/tr35/tr35-collation.html#Setting_Options
func New(tag locale.Tag) Collator {
	initOnce.Do(initData)
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	l := lookup(tag, keyword(key, "va") == "posix")
	i := l.def
	if co := keyword(key, "co"); co != "" {
		if j, ok := findType(l, collationType(co)); ok {
			i = j
		}
	}
	t := &tailorings[i]
	c := Collator{data: &datas[t.set]}
	c.settings.Options = t.options
	c.settings.VariableTop = root.LastPrimaryForGroup(c.settings.MaxVariable())
	if t.reorder >= 0 {
		r := &reorderings[t.reorder]
		c.settings.ReorderTable = &r.table
		c.settings.ReorderRanges = r.ranges
		c.settings.MinHighNoReorder = r.minHighNoReorder
	}
	c.setKeywords(key)
	return c
}

// collationType returns the name in CLDR of a value of the keyword co.
func collationType(co string) string {
	switch co {
	case "dict":
		return "dictionary"
	case "gb2312":
		return "gb2312han"
	case "phonebk":
		return "phonebook"
	case "trad":
		return "traditional"
	}
	return co
}

// findType returns the tailoring of a collation type of l, falling back from
// types such as searchjl to search, as ICU does.
func findType(l *localeData, name string) (uint16, bool) {
	for _, t := range types[l.first : l.first+l.n] {
		if t.name == name {
			return t.tailoring, true
		}
	}
	if len(name) > 6 && strings.HasPrefix(name, "search") {
		return findType(l, "search")
	}
	return 0, false
}

// lookup returns the data of tag or its nearest parent that has data. As in
// ICU, a tag without a script also tries its likely script, so that zh-TW
// takes the data of zh-Hant, and the parent of zh-Hant is zh.
func lookup(tag locale.Tag, posix bool) *localeData {
	lang, script, region := tag.Language(), tag.Script(), tag.Region()
	if lang == "und" {
		return &locales[findID("root")]
	}
	variants := tag.Variants()
	if posix {
		variants = append(variants, "POSIX")
	}
	var buf [64]byte
	id := func(script, region string, variants []string) []byte {
		b := append(buf[:0], lang...)
		for _, s := range []string{script, region} {
			if s != "" {
				b = append(append(b, '_'), s...)
			}
		}
		for _, v := range variants {
			b = append(append(b, '_'), strings.ToUpper(v)...)
		}
		return b
	}
	try := func(script, region string) (int, bool) {
		for n := len(variants); n >= 0; n-- {
			if i := findID(string(id(script, region, variants[:n]))); i >= 0 {
				return i, true
			}
			if region == "" && script == "" {
				break
			}
		}
		return 0, false
	}
	likely := script
	if likely == "" {
		likely = tag.Maximize().Script()
	}
	if likely != "" {
		if i, ok := try(likely, region); ok {
			return &locales[i]
		}
		if region != "" {
			if i, ok := try(likely, ""); ok {
				return &locales[i]
			}
		}
	}
	if script == "" && region != "" {
		if i, ok := try("", region); ok {
			return &locales[i]
		}
	}
	if i := findID(lang); i >= 0 {
		return &locales[i]
	}
	return &locales[findID("root")]
}

// findID returns the index of id in localeIDs, or -1.
func findID(id string) int {
	lo, hi := 0, len(localeIDs)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if localeIDs[m] < id {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(localeIDs) && localeIDs[lo] == id {
		return lo
	}
	return -1
}

// setKeywords applies the collation keywords of the locale identifier key.
func (c *Collator) setKeywords(key []byte) {
	s := &c.settings
	switch keyword(key, "ks") {
	case "level1":
		s.SetStrength(collation.Primary)
	case "level2":
		s.SetStrength(collation.Secondary)
	case "level3":
		s.SetStrength(collation.Tertiary)
	case "level4":
		s.SetStrength(collation.Quaternary)
	case "identic":
		s.SetStrength(collation.Identical)
	}
	switch keyword(key, "ka") {
	case "noignore":
		s.SetFlag(collation.Shifted, false)
	case "shifted":
		s.SetFlag(collation.Shifted, true)
	}
	switch keyword(key, "kf") {
	case "upper":
		s.SetCaseFirst(collation.CaseFirstAndUpper)
	case "lower":
		s.SetCaseFirst(collation.CaseFirst)
	case "false":
		s.SetCaseFirst(0)
	}
	for _, f := range []struct {
		key string
		bit uint32
	}{
		{"kb", collation.BackwardSecondary},
		{"kc", collation.CaseLevel},
		{"kk", collation.CheckFCD},
		{"kn", collation.Numeric},
	} {
		switch keyword(key, f.key) {
		case "true":
			s.SetFlag(f.bit, true)
		case "false":
			s.SetFlag(f.bit, false)
		}
	}
	if codes, ok := reorderCodes(keyword(key, "kr")); ok {
		saved := *s
		if s.SetReordering(&root, codes) != nil {
			*s = saved
		}
	}
	kv := keyword(key, "kv")
	if g := slices.Index([]string{"space", "punct", "symbol", "currency"}, kv); g >= 0 {
		s.SetMaxVariable(&root, collation.GroupSpace+g)
	}
}

// reorderCodes returns the codes of the value of the keyword kr, such as
// latn-digit, as [collation.Settings.SetReordering] takes them.
func reorderCodes(kr string) ([]string, bool) {
	if kr == "" {
		return nil, false
	}
	var codes []string
	for code := range strings.SplitSeq(kr, "-") {
		switch code {
		case "zzzz":
			code = "others"
		case "space", "punct", "symbol", "currency", "digit":
		default:
			if len(code) != 4 {
				return nil, false
			}
			code = strings.ToUpper(code[:1]) + code[1:]
		}
		codes = append(codes, code)
	}
	return codes, true
}

// keyword returns the value of the keyword k of the u extension of the locale
// identifier key, with its subtags joined by '-', true if it has none, or "".
func keyword(key []byte, k string) string {
	_, rest, ok := bytes.Cut(key, []byte("-u-"))
	if !ok {
		return ""
	}
	start := -1
	for pos := 0; pos < len(rest); {
		j := bytes.IndexByte(rest[pos:], '-')
		if j < 0 {
			j = len(rest) - pos
		}
		// A key or a singleton ends the value.
		if subtag := rest[pos : pos+j]; len(subtag) <= 2 {
			if start >= 0 {
				return value(rest[start:max(pos-1, start)])
			}
			if len(subtag) == 1 {
				return ""
			}
			if string(subtag) == k {
				start = min(pos+j+1, len(rest))
			}
		}
		pos += j + 1
	}
	if start < 0 {
		return ""
	}
	return value(rest[start:])
}

// value returns the value of a keyword, where none means true.
func value(v []byte) string {
	if len(v) == 0 {
		return "true"
	}
	return string(v)
}

// Compare returns -1, 0 or 1 as a sorts before, equal to or after b.
func (c Collator) Compare(a, b string) int {
	d, s := c.dataAndSettings()
	return collation.Compare(d, s, a, b)
}

// Key appends the sort key of s to dst. Sort keys compare with
// [bytes.Compare] as their strings do with [Collator.Compare].
func (c Collator) Key(dst []byte, s string) []byte {
	d, set := c.dataAndSettings()
	return collation.AppendKey(dst, d, set, s)
}

func (c *Collator) dataAndSettings() (*collation.Data, *collation.Settings) {
	if c.data == nil {
		*c = New(locale.Root)
	}
	return c.data, &c.settings
}
