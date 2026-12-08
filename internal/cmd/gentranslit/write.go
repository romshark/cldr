package main

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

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

func appendInt(b []byte, v int) []byte {
	if v < 0 {
		panic("negative value")
	}
	return binary.AppendUvarint(b, uint64(v))
}

func appendRunes(b []byte, s string) []byte {
	b = appendInt(b, len([]rune(s)))
	for _, c := range s {
		b = appendInt(b, int(c))
	}
	return b
}

func appendNames(b []byte, names []string) []byte {
	b = appendInt(b, len(names))
	for _, n := range names {
		b = appendInt(b, len(n))
		b = append(b, n...)
	}
	return b
}

// ucdTables holds the values that ucdBlob assigns to the scripts and
// general categories, and the indexes of the binary properties.
type ucdTables struct {
	blob    []byte
	scripts []string // Short names by value.
	gcs     []string // Short names by value.
	binary  []string // Short names by index.
}

// ucdBlob returns the Unicode properties in the format that package
// translit reads in ucd.go.
func ucdBlob(u *ucd) (*ucdTables, error) {
	t := new(ucdTables)
	// The scripts Common and Inherited come first.
	t.scripts = []string{"Zyyy", "Zinh"}
	t.gcs = nil
	names := map[string][][]string{}
	for _, line := range u.values {
		names[line[0]] = append(names[line[0]], line[1:])
		switch line[0] {
		case "sc":
			if line[1] != "Zyyy" && line[1] != "Zinh" {
				t.scripts = append(t.scripts, line[1])
			}
		case "gc":
			t.gcs = append(t.gcs, line[1])
		}
	}
	for _, p := range ucdFields {
		if u.binary[p] != nil {
			t.binary = append(t.binary, p)
		}
	}
	index := func(list []string) map[string]int {
		m := make(map[string]int)
		for i, s := range list {
			m[s] = i
		}
		return m
	}
	scIndex, gcIndex := index(t.scripts), index(t.gcs)
	if len(t.scripts) > 256 || len(t.gcs) > 256 {
		return nil, errors.New("too many scripts or categories")
	}

	var b []byte
	runs := func(values []string, code func(string) (int, error)) error {
		var out []byte
		n := 0
		start := 0
		for c := 1; c <= numRunes; c++ {
			if c < numRunes && values[c] == values[start] {
				continue
			}
			v, err := code(values[start])
			if err != nil {
				return fmt.Errorf("U+%04X: %w", start, err)
			}
			out = appendInt(out, c-start)
			out = appendInt(out, v)
			n++
			start = c
		}
		b = appendInt(b, n)
		b = append(b, out...)
		return nil
	}
	lookup := func(m map[string]int) func(string) (int, error) {
		return func(s string) (int, error) {
			v, ok := m[s]
			if !ok {
				return 0, fmt.Errorf("unknown value %q", s)
			}
			return v, nil
		}
	}
	if err := runs(u.enum["sc"], lookup(scIndex)); err != nil {
		return nil, err
	}
	if err := runs(u.enum["gc"], lookup(gcIndex)); err != nil {
		return nil, err
	}
	ccc := func(s string) (int, error) {
		var v int
		if _, err := fmt.Sscan(s, &v); err != nil || v > 255 {
			return 0, fmt.Errorf("bad ccc %q", s)
		}
		return v, nil
	}
	if err := runs(u.enum["ccc"], ccc); err != nil {
		return nil, err
	}
	for _, p := range t.binary {
		s := setOf(func(c rune) bool { return u.binary[p][c] })
		b = appendRanges(b, s.Ranges)
	}

	// The decompositions of one level, but for the Hangul syllables, which
	// package translit decomposes itself.
	var dms []rune
	for c := range u.str["dm"] {
		if c < 0xAC00 || c > 0xD7A3 {
			dms = append(dms, c)
		}
	}
	slices.Sort(dms)
	b = appendInt(b, len(dms))
	prev := rune(-1)
	for _, c := range dms {
		b = appendInt(b, int(c-prev-1))
		prev = c
		canonical := 0
		if u.enum["dt"][c] == "Can" {
			canonical = 1
		}
		b = appendInt(b, canonical)
		b = appendRunes(b, u.str["dm"][c])
	}

	// The case forms, empty if they are the code point.
	for c := range u.finalSigma {
		if c != 0x3A3 {
			return nil, fmt.Errorf("U+%04X has Final_Sigma", c)
		}
	}
	type caseForms struct {
		c     rune
		forms [3]string
	}
	var forms []caseForms
	for c := range rune(numRunes) {
		f := caseForms{c, [3]string{
			u.caseMapping(c, "lc", "slc"),
			u.caseMapping(c, "uc", "suc"),
			u.caseMapping(c, "tc", "stc"),
		}}
		differs := false
		for i, s := range f.forms {
			if s == string(c) {
				f.forms[i] = ""
			} else {
				differs = true
			}
		}
		if differs {
			forms = append(forms, f)
		}
	}
	b = appendInt(b, len(forms))
	prev = -1
	for _, f := range forms {
		b = appendInt(b, int(f.c-prev-1))
		prev = f.c
		for _, s := range f.forms {
			b = appendRunes(b, s)
		}
	}

	// The names of the values of the scripts, general categories and
	// combining classes, and of the binary properties.
	for _, e := range []struct {
		prop  string
		value func(string) (int, error)
	}{{"sc", lookup(scIndex)}, {"gc", lookup(gcIndex)}, {"ccc", ccc}} {
		b = appendInt(b, len(names[e.prop]))
		for _, n := range names[e.prop] {
			v, err := e.value(n[0])
			if err != nil {
				return nil, err
			}
			b = appendInt(b, v)
			b = appendNames(b, n)
		}
	}
	for _, p := range t.binary {
		b = appendNames(b, u.names[p])
	}
	t.blob = b
	return t, nil
}

// appendRanges appends inclusive ranges as gaps and spans.
func appendRanges(b []byte, r []rune) []byte {
	b = appendInt(b, len(r)/2)
	prev := rune(-1)
	for i := 0; i < len(r); i += 2 {
		b = appendInt(b, int(r[i]-prev-1))
		b = appendInt(b, int(r[i+1]-r[i]))
		prev = r[i+1]
	}
	return b
}

// The kinds of the lines of registryBlob.
const (
	lineRules   = 'r'
	lineAlias   = 'a'
	lineBuiltin = 'b'
	lineAny     = 'y'
)

// registryBlob returns the registry in the format that package translit
// reads in registry.go: a line per ID, sorted, of a kind, an ID and an
// argument, separated by spaces: the number of the program, 2 for each file
// in the order of files and 1 more for the reverse direction, or the ID of
// an alias. The kind is uppercase if the ID is hidden.
func registryBlob(r *registry, files map[string]int) []byte {
	var b []byte
	for _, e := range r.sorted() {
		var kind byte
		arg := ""
		switch e.kind {
		case kindRules:
			kind = lineRules
			arg = strconv.Itoa(2*files[e.file] + int(e.dir))
		case kindAlias:
			kind = lineAlias
			arg = e.alias
		case kindBuiltin:
			kind = lineBuiltin
		case kindAny:
			kind = lineAny
		}
		if e.hidden {
			kind -= 'a' - 'A'
		}
		b = append(b, kind, ' ')
		b = append(b, e.id...)
		if arg != "" {
			b = append(b, ' ')
			b = append(b, arg...)
		}
		b = append(b, '\n')
	}
	return b
}

// likelyBlob returns the likely scripts of languages in the format that
// package translit reads in likely.go: a bit for each language of two
// letters and then of three letters, set if it has likely subtags, and
// then lines of a script and the languages and language-region pairs of
// that likely script, separated by spaces. The lines omit the languages of
// the likely script Latn and the pairs of the likely script of their
// language, or of Latn for und. A last line of root and locales lists the
// locales whose parent is root.
func likelyBlob(data []byte) ([]byte, error) {
	known := make([]byte, (26*26+26*26*26+7)/8)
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
			return nil, fmt.Errorf("likely.txt: bad line %q", line)
		}
		k := strings.Split(key, "-")
		switch {
		case len(k) == 1:
			i, ok := languageIndex(key)
			if !ok {
				return nil, fmt.Errorf("likely.txt: bad language %q", key)
			}
			known[i/8] |= 1 << (i % 8)
			scripts[key] = v[1]
		case len(k) == 2 && len(k[1]) != 4:
			pairs = append(pairs, [2]string{key, v[1]})
		}
	}
	scripts["und"] = "Latn"
	byScript := make(map[string][]string)
	for lang, s := range scripts {
		if s != "Latn" {
			byScript[s] = append(byScript[s], lang)
		}
	}
	for _, p := range pairs {
		lang, _, _ := strings.Cut(p[0], "-")
		if p[1] != scripts[lang] {
			byScript[p[1]] = append(byScript[p[1]], p[0])
		}
	}
	b := known
	for _, s := range slices.Sorted(maps.Keys(byScript)) {
		slices.Sort(byScript[s])
		b = fmt.Appendf(b, "%s %s\n", s, strings.Join(byScript[s], " "))
	}
	if len(rootChildren) == 0 {
		return nil, errors.New("likely.txt: no locales of the parent root")
	}
	slices.Sort(rootChildren)
	b = fmt.Appendf(b, "root %s\n", strings.Join(rootChildren, " "))
	return b, nil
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

// programChunk returns the forward and reverse programs of a file, either
// of which may be nil, as package translit reads them in registry.go: each
// its length and binary form, or 0 if nil.
func programChunk(forward, reverse *rbt.Program) []byte {
	var b []byte
	for _, p := range []*rbt.Program{forward, reverse} {
		if p == nil {
			b = appendInt(b, 0)
			continue
		}
		enc := rbt.Encode(p)
		b = appendInt(b, len(enc))
		b = append(b, enc...)
	}
	return b
}
