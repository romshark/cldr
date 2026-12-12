package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/rbt"
)

// deflate returns b compressed with DEFLATE.
func deflate(b []byte) []byte {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		panic(err)
	}
	if _, err := w.Write(b); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// writer holds the Go source that gentranslit writes.
type writer struct{ bytes.Buffer }

func (w *writer) printf(format string, args ...any) {
	fmt.Fprintf(&w.Buffer, format, args...)
}

// doc writes a blank line and then a comment, wrapped at 76 columns.
func (w *writer) doc(format string, args ...any) {
	w.WriteString("\n")
	line := "//"
	for word := range strings.FieldsSeq(fmt.Sprintf(format, args...)) {
		if len(line)+1+len(word) > 76 {
			w.WriteString(line + "\n")
			line = "//"
		}
		line += " " + word
	}
	w.WriteString(line + "\n")
}

// list writes the elements of a composite literal, 16 per line.
func list[T any](w *writer, format string, values []T) {
	for i, v := range values {
		if i%16 == 0 {
			w.printf("\n")
		}
		w.printf(format+", ", v)
	}
	w.printf("\n")
}

// ends returns where each of the sequences of lengths ends, after the
// previous one, as package translit slices them by a uint16.
func ends(name string, lengths []int) ([]int, error) {
	e := make([]int, len(lengths))
	n := 0
	for i, l := range lengths {
		n += l
		e[i] = n
	}
	if n > 0xFFFF {
		return nil, fmt.Errorf("%s: %d elements don't fit a uint16", name, n)
	}
	return e, nil
}

// writeUCD writes the Unicode properties of u as the tables of ucd.go.
func writeUCD(w *writer, u *ucd) error {
	// The scripts Common and Inherited come first.
	scripts := []string{"Zyyy", "Zinh"}
	var gcs []string
	names := map[string][][]string{}
	for _, line := range u.values {
		names[line[0]] = append(names[line[0]], line[1:])
		switch {
		case line[0] == "sc" && line[1] != "Zyyy" && line[1] != "Zinh":
			scripts = append(scripts, line[1])
		case line[0] == "gc":
			gcs = append(gcs, line[1])
		}
	}
	if len(scripts) > 256 || len(gcs) > 256 {
		return errors.New("too many scripts or categories")
	}
	var binaryProps []string
	for _, p := range ucdFields {
		if u.binary[p] != nil {
			binaryProps = append(binaryProps, p)
		}
	}
	lookup := func(list []string) func(string) (int, error) {
		return func(s string) (int, error) {
			i := slices.Index(list, s)
			if i < 0 {
				return 0, fmt.Errorf("unknown value %q", s)
			}
			return i, nil
		}
	}
	ccc := func(s string) (int, error) {
		var v int
		if _, err := fmt.Sscan(s, &v); err != nil || v > 255 {
			return 0, fmt.Errorf("bad ccc %q", s)
		}
		return v, nil
	}

	w.doc("unicodeVersion is the version of Unicode of the properties.")
	w.printf("const unicodeVersion = %q\n", u.version)
	w.doc("numBinaryProps is the number of binary properties, " +
		"and binaryCased and binaryCI the indexes of Cased and CI.")
	w.printf("const (\n")
	w.printf("numBinaryProps = %d\n", len(binaryProps))
	for _, p := range []string{"Cased", "CI"} {
		i := slices.Index(binaryProps, p)
		if i < 0 {
			return fmt.Errorf("no binary property %s", p)
		}
		w.printf("binary%s = %d\n", p, i)
	}
	w.printf(")\n")
	nd := slices.Index(gcs, "Nd")
	if nd < 0 {
		return errors.New("no general category Nd")
	}
	w.doc("gcNd is the general category Nd.")
	w.printf("const gcNd = %d\n", nd)

	for _, r := range []struct {
		name, prop, doc string
		value           func(string) (int, error)
	}{
		{"scriptRuns", "sc", "script", lookup(scripts)},
		{"gcRuns", "gc", "general category", lookup(gcs)},
		{"cccRuns", "ccc", "canonical combining class", ccc},
	} {
		var starts []rune
		var values []int
		byRune := u.enum[r.prop]
		start := 0
		for c := 1; c <= numRunes; c++ {
			if c < numRunes && byRune[c] == byRune[start] {
				continue
			}
			v, err := r.value(byRune[start])
			if err != nil {
				return fmt.Errorf("U+%04X: %w", start, err)
			}
			starts = append(starts, rune(start))
			values = append(values, v)
			start = c
		}
		w.doc("%s holds the %s of each run of code points.", r.name, r.doc)
		w.printf("var %s = runs{\nstarts: []rune{", r.name)
		list(w, "%#x", starts)
		w.printf("},\nvalues: []uint8{")
		list(w, "%d", values)
		w.printf("},\n}\n")
	}

	w.doc("binaryRanges holds the inclusive ranges of each binary property.")
	w.printf("var binaryRanges = [numBinaryProps][]rune{\n")
	for _, p := range binaryProps {
		s := setOf(func(c rune) bool { return u.binary[p][c] })
		w.printf("{ // %s", p)
		list(w, "%#x", s.Ranges)
		w.printf("},\n")
	}
	w.printf("}\n")

	if err := writeDecompositions(w, u); err != nil {
		return err
	}
	if err := writeCaseForms(w, u); err != nil {
		return err
	}

	// The loose names of the values of the scripts, general categories and
	// combining classes, and of the binary properties. A later name wins,
	// as in ICU.
	nameTable := func(name, of, their string, m map[string]int) error {
		table, err := phash.New(slices.Collect(maps.Keys(m)))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		w.doc("%s holds the loose names of %s, and %sValues their %s.",
			name, of, name, their)
		w.printf("var %s = %#v\n", name, table)
		values := make([]int, table.Len())
		for i := range values {
			values[i] = m[table.Key(i)]
		}
		w.printf("\nvar %sValues = [...]uint8{", name)
		list(w, "%d", values)
		w.printf("}\n")
		return nil
	}
	for _, e := range []struct {
		name, prop, of, their string
		value                 func(string) (int, error)
	}{
		{"scriptNames", "sc", "the scripts", "scripts", lookup(scripts)},
		{"gcNames", "gc", "the general categories", "categories", lookup(gcs)},
		{"cccNames", "ccc", "the canonical combining classes", "classes", ccc},
	} {
		m := make(map[string]int)
		for _, n := range names[e.prop] {
			v, err := e.value(n[0])
			if err != nil {
				return err
			}
			for _, name := range n {
				m[rbt.LooseName(name)] = v
			}
		}
		if err := nameTable(e.name, e.of, e.their, m); err != nil {
			return err
		}
	}
	m := make(map[string]int)
	for i, p := range binaryProps {
		for _, name := range u.names[p] {
			m[rbt.LooseName(name)] = i
		}
	}
	err := nameTable("binaryNames", "the binary properties", "indexes in binaryRanges", m)
	if err != nil {
		return err
	}

	// The short and long names of the scripts, and the short names of the
	// general categories.
	long := make([]string, len(scripts))
	for _, n := range names["sc"] {
		v, err := lookup(scripts)(n[0])
		if err != nil {
			return err
		}
		long[v] = n[min(1, len(n)-1)]
	}
	w.doc("scriptCodes holds the short names of the scripts.")
	w.printf("var scriptCodes = [...]string{")
	list(w, "%q", scripts)
	w.printf("}\n")
	w.doc("scriptLongNames holds the long names of the scripts, " +
		"or else their short ones.")
	w.printf("var scriptLongNames = [...]string{")
	list(w, "%q", long)
	w.printf("}\n")
	w.doc("gcCodes holds the short names of the general categories.")
	w.printf("var gcCodes = [...]string{")
	list(w, "%q", gcs)
	w.printf("}\n")
	return nil
}

// writeDecompositions writes the full canonical and compatibility
// decompositions, but for those of the Hangul syllables, which package
// translit makes itself, and the primary composites.
func writeDecompositions(w *writer, u *ucd) error {
	type mapping struct {
		canonical bool
		to        []rune
	}
	one := make(map[rune]mapping)
	for c, s := range u.str["dm"] {
		if c < 0xAC00 || c > 0xD7A3 {
			one[c] = mapping{u.enum["dt"][c] == "Can", []rune(s)}
		}
	}
	var full func(dst []rune, c rune, compat bool) []rune
	full = func(dst []rune, c rune, compat bool) []rune {
		m, ok := one[c]
		if !ok || !m.canonical && !compat {
			return append(dst, c)
		}
		for _, c := range m.to {
			dst = full(dst, c, compat)
		}
		return dst
	}
	type decompositions struct {
		keys, runes []rune
		lengths     []int
	}
	var nfd, nfkd decompositions
	add := func(d *decompositions, c rune, s []rune) {
		d.keys = append(d.keys, c)
		d.runes = append(d.runes, s...)
		d.lengths = append(d.lengths, len(s))
	}
	composites := make(map[string]rune)
	for _, c := range slices.Sorted(maps.Keys(one)) {
		m := one[c]
		if m.canonical {
			add(&nfd, c, full(nil, c, false))
			if len(m.to) == 2 && !u.binary["Comp_Ex"][c] {
				k := uint64(m.to[0])<<32 | uint64(m.to[1])
				composites[string(binary.LittleEndian.AppendUint64(nil, k))] = c
			}
		}
		add(&nfkd, c, full(nil, c, true))
	}
	for _, d := range []struct {
		name, doc string
		d         *decompositions
	}{{"nfd", "canonical", &nfd}, {"nfkd", "compatibility", &nfkd}} {
		e, err := ends(d.name, d.d.lengths)
		if err != nil {
			return err
		}
		w.doc("%s holds the full %s decompositions.", d.name, d.doc)
		w.printf("var %s = decompositions{\nkeys: []rune{", d.name)
		list(w, "%#x", d.d.keys)
		w.printf("},\nends: []uint16{")
		list(w, "%d", e)
		w.printf("},\nrunes: []rune{")
		list(w, "%#x", d.d.runes)
		w.printf("},\n}\n")
	}

	table, err := phash.New(slices.Collect(maps.Keys(composites)))
	if err != nil {
		return err
	}
	w.doc("compositions holds the pairs of code points that compose canonically, " +
		"the first in the high 32 bits, and composites their primary composites.")
	w.printf("var compositions = %#v\n", table)
	values := make([]rune, table.Len())
	for i := range values {
		values[i] = composites[table.Key(i)]
	}
	w.printf("\nvar composites = [...]rune{")
	list(w, "%#x", values)
	w.printf("}\n")
	return nil
}

// writeCaseForms writes the full lowercase, uppercase and titlecase forms
// of the code points of which one differs, with an empty one for a form
// that is the code point.
func writeCaseForms(w *writer, u *ucd) error {
	for c := range u.finalSigma {
		if c != 0x3A3 {
			return fmt.Errorf("U+%04X has Final_Sigma", c)
		}
	}
	var keys, runes []rune
	var lengths []int
	for c := range rune(numRunes) {
		forms := [3]string{
			u.caseMapping(c, "lc", "slc"),
			u.caseMapping(c, "uc", "suc"),
			u.caseMapping(c, "tc", "stc"),
		}
		differs := false
		for i, s := range forms {
			if s == string(c) {
				forms[i] = ""
			} else {
				differs = true
			}
		}
		if !differs {
			continue
		}
		keys = append(keys, c)
		for _, s := range forms {
			runes = append(runes, []rune(s)...)
			lengths = append(lengths, len([]rune(s)))
		}
	}
	e, err := ends("caseRunes", lengths)
	if err != nil {
		return err
	}
	w.doc("caseKeys holds the code points of which a case form differs, and caseRunes " +
		"their lowercase, uppercase and titlecase forms, each ending at its caseEnds.")
	w.printf("var caseKeys = []rune{")
	list(w, "%#x", keys)
	w.printf("}\n\nvar caseEnds = []uint16{")
	list(w, "%d", e)
	w.printf("}\n\nvar caseRunes = []rune{")
	list(w, "%#x", runes)
	w.printf("}\n")
	return nil
}

// writeRegistry writes the IDs of r as the tables of registry.go, with the
// program of each file and direction 2 times its index in files, plus 1 in
// reverse.
func writeRegistry(w *writer, r *registry, files map[string]int) error {
	entries := r.sorted()
	index := make(map[string]int)
	var ids strings.Builder
	var kinds []byte
	lengths := make([]int, len(entries))
	for i, e := range entries {
		for _, c := range []byte(e.id) {
			if c >= 0x80 {
				return fmt.Errorf("ID %q isn't ASCII", e.id)
			}
		}
		index[strings.ToLower(e.id)] = i
		ids.WriteString(e.id)
		lengths[i] = len(e.id)
	}
	idEnds, err := ends("registryIDs", lengths)
	if err != nil {
		return err
	}
	args := make([]int, len(entries))
	var listed []int
	targets := make(map[string]bool)
	for i, e := range entries {
		var kind byte
		switch e.kind {
		case kindRules:
			kind = 'r'
			args[i] = 2*files[e.file] + int(e.dir)
		case kindAlias:
			kind = 'a'
			j, ok := index[strings.ToLower(e.alias)]
			if !ok {
				return fmt.Errorf("alias %s of the unknown ID %s", e.id, e.alias)
			}
			args[i] = j
		case kindBuiltin:
			kind = 'b'
		case kindAny:
			kind = 'y'
			_, target, _, _ := rbt.SplitID(e.id)
			targets[strings.ToLower(target)] = true
		}
		kinds = append(kinds, kind)
		if !e.hidden {
			listed = append(listed, i)
		}
	}
	slices.SortFunc(listed, func(a, b int) int {
		return strings.Compare(entries[a].id, entries[b].id)
	})
	w.doc("registryIDs holds the IDs, sorted by their lowercase forms, " +
		"each ending at its registryEnds.")
	w.printf("const registryIDs = %s\n\n", gen.LongString(ids.String()))
	w.printf("var registryEnds = [...]uint16{")
	list(w, "%d", idEnds)
	w.printf("}\n")
	w.doc("registryKinds holds the kind of each ID.")
	w.printf("const registryKinds = %s\n", gen.LongString(string(kinds)))
	w.doc("registryArgs holds the program of each ID of rules, " +
		"and the entry of each alias.")
	w.printf("var registryArgs = [...]uint16{")
	list(w, "%d", args)
	w.printf("}\n")
	w.doc("listedIDs holds the entries of the IDs that IDs lists, in order.")
	w.printf("var listedIDs = [...]uint16{")
	list(w, "%d", listed)
	w.printf("}\n")
	w.doc("anyTargets holds the targets of the IDs of anyTransform, in lowercase.")
	w.printf("var anyTargets = [...]string{")
	list(w, "%q", slices.Sorted(maps.Keys(targets)))
	w.printf("}\n")
	return nil
}

// writeLikely writes the likely scripts of languages, from likely.txt,
// as the tables of likely.go. They omit the languages of the likely script
// Latn and the pairs of the likely script of their language, or of Latn
// for und.
func writeLikely(w *writer, data []byte) error {
	var known [(26*26 + 26*26*26 + 7) / 8]byte
	scripts := make(map[string]string)
	var pairs [][2]string
	var rootChildren []string
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, " ")
		if key == "root" {
			rootChildren = append(rootChildren, strings.ReplaceAll(value, "-", "_"))
			continue
		}
		v := strings.Split(value, "-")
		if !ok || len(v) != 3 {
			return fmt.Errorf("likely.txt: bad line %q", line)
		}
		k := strings.Split(key, "-")
		switch {
		case len(k) == 1:
			i, ok := languageIndex(key)
			if !ok {
				return fmt.Errorf("likely.txt: bad language %q", key)
			}
			known[i/8] |= 1 << (i % 8)
			scripts[key] = v[1]
		case len(k) == 2 && len(k[1]) != 4:
			pairs = append(pairs, [2]string{key, v[1]})
		}
	}
	if len(rootChildren) == 0 {
		return errors.New("likely.txt: no locales of the parent root")
	}
	scripts["und"] = "Latn"
	byKey := make(map[uint32]string)
	for lang, s := range scripts {
		if s != "Latn" {
			k, ok := packLanguage(lang)
			if !ok {
				return fmt.Errorf("likely.txt: bad language %q", lang)
			}
			byKey[k<<15] = s
		}
	}
	for _, p := range pairs {
		lang, region, _ := strings.Cut(p[0], "-")
		if p[1] == scripts[lang] {
			continue
		}
		l, ok1 := packLanguage(lang)
		r, ok2 := packRegion(region)
		if !ok1 || !ok2 {
			return fmt.Errorf("likely.txt: bad locale %q", p[0])
		}
		byKey[l<<15|r] = p[1]
	}
	keys := slices.Sorted(maps.Keys(byKey))
	codes := slices.Sorted(maps.Values(byKey))
	codes = slices.Compact(codes)
	if len(codes) > 256 {
		return errors.New("likely.txt: too many scripts")
	}
	values := make([]int, len(keys))
	for i, k := range keys {
		values[i], _ = slices.BinarySearch(codes, byKey[k])
	}
	slices.Sort(rootChildren)

	w.doc("likelyLanguages has a bit for each language of 2 letters and then of " +
		"3 letters, set if CLDR has its likely subtags.")
	w.printf("const likelyLanguages = %s\n", gen.LongString(string(known[:])))
	w.doc("likelyKeys holds the languages and language-region pairs, packed by " +
		"packLanguage and packRegion, and likelyScripts their scripts in likelyCodes.")
	w.printf("var likelyKeys = [...]uint32{")
	list(w, "%#x", keys)
	w.printf("}\n\nvar likelyScripts = [...]uint8{")
	list(w, "%d", values)
	w.printf("}\n\nvar likelyCodes = [...]string{")
	list(w, "%q", codes)
	w.printf("}\n")
	w.doc("rootChildren holds the locales whose parent is root.")
	w.printf("var rootChildren = [...]string{")
	list(w, "%q", rootChildren)
	w.printf("}\n")
	return nil
}

// languageIndex returns the index of the bit of a language of two or three
// letters.
func languageIndex(lang string) (int, bool) {
	i := 0
	for _, c := range []byte(lang) {
		if c < 'a' || c > 'z' {
			return 0, false
		}
		i = i*26 + int(c-'a')
	}
	switch len(lang) {
	case 2:
		return i, true
	case 3:
		return 26*26 + i, true
	}
	return 0, false
}

// packLanguage packs a language of 2 or 3 lowercase letters as package
// translit does.
func packLanguage(s string) (uint32, bool) {
	return pack(s, func(c byte) bool { return 'a' <= c && c <= 'z' })
}

// packRegion packs a region of 2 uppercase letters or 3 digits as package
// translit does.
func packRegion(s string) (uint32, bool) {
	if len(s) == 3 {
		return pack(s, func(c byte) bool { return '0' <= c && c <= '9' })
	}
	return pack(s, func(c byte) bool { return 'A' <= c && c <= 'Z' })
}

func pack(s string, valid func(byte) bool) (uint32, bool) {
	if len(s) < 2 || len(s) > 3 {
		return 0, false
	}
	var k uint32
	for i := range 3 {
		k <<= 5
		if i < len(s) {
			if !valid(s[i]) {
				return 0, false
			}
			k |= uint32(s[i] & 31)
		}
	}
	return k, true
}

// programChunk returns the forward and reverse programs of a file, either
// of which may be nil, as package translit reads them in registry.go: each
// its length and binary form, or 0 if nil.
func programChunk(forward, reverse *rbt.Program) []byte {
	var b []byte
	for _, p := range []*rbt.Program{forward, reverse} {
		if p == nil {
			b = binary.AppendUvarint(b, 0)
			continue
		}
		enc := rbt.Encode(p)
		b = binary.AppendUvarint(b, uint64(len(enc)))
		b = append(b, enc...)
	}
	return b
}
