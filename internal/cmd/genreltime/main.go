package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds relativetimes.json, which the package doc tells how to extract.
//
//go:embed relativetimes.json
var cldrFS embed.FS

type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelRelativeTimes struct {
	Version ModelVersion           `json:"version"`
	Locales map[string]ModelLocale `json:"locales"`
}

// ModelLocale holds the relative times of a locale by field, such as day-short,
// and key, such as -1 or future-one, where they differ from those of its
// truncation parent, such as de for de-CH. A null drops the key of the parent.
type ModelLocale map[string]map[string]*string

// units holds the units of CLDR in the order of reltime.Year to reltime.Second,
// and widths the suffixes of their fields in the order of reltime.Long,
// reltime.Short and reltime.Narrow.
var (
	units = [...]string{
		"year", "quarter", "month", "week", "day", "hour", "minute", "second",
	}
	widths = [...]string{"", "-short", "-narrow"}
)

// keys holds the keys of a field in the order of a set in reltime_gen.go:
// the phrases of -2 to 2, such as yesterday for -1, then the patterns
// of the future and of the past by plural category.
var keys = [...]string{
	"-2", "-1", "0", "1", "2",
	"future-zero", "future-one", "future-two",
	"future-few", "future-many", "future-other",
	"past-zero", "past-one", "past-two",
	"past-few", "past-many", "past-other",
}

// phrases is the number of phrases in keys.
const phrases = 5

// ignored holds the keys that ICU doesn't read, such as 3 in gd for in three days.
var ignored = map[string]bool{"-3": true, "3": true}

// set holds the texts of a field in the order of keys.
type set [len(keys)]string

// fields holds the sets of a locale by unit and width.
type fields [len(units)][len(widths)]set

func main() {
	fOut := flag.String("out", "reltime_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "reltime", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the relative times in fsys as Go source to path.
func generate(path, pkgName string, fsys fs.FS) error {
	data, err := gen.ReadJSON[ModelRelativeTimes](fsys, "relativetimes.json")
	if err != nil {
		return err
	}
	t, err := build(data.Locales)
	if err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, data.Version.CLDRVersion, t); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// tables holds the data of reltime_gen.go. Each slice holds each distinct value once.
type tables struct {
	texts   []string                       // The empty text comes first.
	sets    [][len(keys)]int               // The index in texts of each key.
	locales [][len(units)][len(widths)]int // The index in sets of each field.
	ids     map[string]int                 // The index in locales of each tag.
}

// build resolves the relative times of each locale in own, and adds the likely
// region of each locale without one, such as en-US for en, so that common tags
// take one lookup. The root locale und comes first in each table, and its long
// years first in sets, so that the zero reltime.Format is reltime.Long of years
// in und.
func build(own map[string]ModelLocale) (*tables, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no relative times of the root locale und")
	}
	for _, k := range slices.Sorted(maps.Keys(own)) {
		for _, field := range slices.Sorted(maps.Keys(own[k])) {
			if _, _, ok := fieldIndex(field); !ok {
				return nil, fmt.Errorf("%s: unknown field %s", k, field)
			}
			for _, key := range slices.Sorted(maps.Keys(own[k][field])) {
				if !slices.Contains(keys[:], key) && !ignored[key] {
					return nil, fmt.Errorf("%s: %s: unknown key %s", k, field, key)
				}
			}
		}
	}
	resolved := make(map[string]*fields, len(own))
	var resolve func(k string) *fields
	resolve = func(k string) *fields {
		if f, ok := resolved[k]; ok {
			return f
		}
		f := new(fields)
		if k != "und" {
			*f = *resolve(truncate(k, own))
		}
		for field, values := range own[k] {
			u, w, _ := fieldIndex(field)
			for i, key := range keys {
				if v, ok := values[key]; ok {
					f[u][w][i] = ""
					if v != nil {
						f[u][w][i] = *v
					}
				}
			}
		}
		resolved[k] = f
		return f
	}

	t := &tables{texts: []string{""}, ids: make(map[string]int, len(own))}
	textIndex := map[string]int{"": 0}
	setIndex := make(map[[len(keys)]int]int)
	localeIndex := make(map[[len(units)][len(widths)]int]int)
	add := func(k string, f *fields) (int, error) {
		var l [len(units)][len(widths)]int
		for u := range f {
			for w, s := range f[u] {
				field := units[u] + widths[w]
				// As in ICU, seconds have only the phrase of 0, now.
				if units[u] == "second" {
					s[0], s[1], s[3], s[4] = "", "", "", ""
				}
				var indexes [len(keys)]int
				for i, text := range s {
					if err := check(text, i >= phrases); err != nil {
						return 0, fmt.Errorf("%s: %s: %s: %w", k, field, keys[i], err)
					}
					indexes[i] = addIndex(textIndex, &t.texts, text)
				}
				for _, key := range [...]string{"future-other", "past-other"} {
					if s[slices.Index(keys[:], key)] == "" {
						return 0, fmt.Errorf("%s: %s: no pattern %s", k, field, key)
					}
				}
				l[u][w] = addIndex(setIndex, &t.sets, indexes)
			}
		}
		return addIndex(localeIndex, &t.locales, l), nil
	}
	if _, err := add("und", resolve("und")); err != nil {
		return nil, err
	}
	tags := make(map[string]string, len(own))
	for _, k := range slices.Sorted(maps.Keys(own)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return nil, err
		}
		if l, ok := tags[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", l, k)
		}
		tags[tag.String()] = k
		if t.ids[tag.String()], err = add(k, resolve(k)); err != nil {
			return nil, err
		}
	}
	if len(t.locales) > 1<<16 || len(t.sets) > 1<<16 || len(t.texts) > 1<<16 {
		return nil, errors.New("too many relative times")
	}
	data := maps.Clone(t.ids)
	for s := range data {
		if tag, ok := gen.LikelyRegion(locale.MustParse(s)); ok {
			if _, ok := t.ids[tag.String()]; !ok {
				t.ids[tag.String()] = nearest(tag, data)
			}
		}
	}
	return t, nil
}

// fieldIndex returns the indexes in units and widths of a field of CLDR,
// such as day-short, and reports whether it is one.
func fieldIndex(field string) (unit, width int, ok bool) {
	for u, name := range units {
		for w, suffix := range widths {
			if field == name+suffix {
				return u, w, true
			}
		}
	}
	return 0, 0, false
}

// check fails on texts that package reltime doesn't write as ICU does: patterns
// with apostrophes, which quote in them, or with braces other than one {0},
// and texts too long for reltime_gen.go.
func check(text string, pattern bool) error {
	if len(text) >= 1<<8 {
		return fmt.Errorf("text %q is too long", text)
	}
	before, after, _ := strings.Cut(text, "{0}")
	if pattern && strings.ContainsAny(before+after, "{}'") {
		return fmt.Errorf("pattern %q has quotes or other arguments than {0}", text)
	}
	return nil
}

// addIndex returns the index of v in values, adding it if new.
// index maps values to their indexes.
func addIndex[T comparable](index map[T]int, values *[]T, v T) int {
	i, ok := index[v]
	if !ok {
		i = len(*values)
		index[v] = i
		*values = append(*values, v)
	}
	return i
}

// truncate returns the nearest locale in own to l by truncation,
// such as de for de-CH, or else und.
func truncate(l string, own map[string]ModelLocale) string {
	for {
		i := strings.LastIndexByte(l, '-')
		if i < 0 {
			return "und"
		}
		l = l[:i]
		if _, ok := own[l]; ok {
			return l
		}
	}
}

// nearest returns the value in ids of tag or its nearest parent there.
// The root locale und must be there.
func nearest(tag locale.Tag, ids map[string]int) int {
	for {
		if i, ok := ids[tag.String()]; ok {
			return i
		}
		tag = tag.Parent()
	}
}

func write(b *bytes.Buffer, pkgName, cldrVersion string, t *tables) error {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genreltime. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", cldrVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	text, offsets, err := gen.Pack(t.texts)
	if err != nil {
		return err
	}
	if len(text) >= 1<<24 {
		return errors.New("relative times too long")
	}
	writef("const textData = %s\n\n", gen.LongString(text))
	writef("var texts = [...]uint32{")
	for i, s := range t.texts {
		if i%8 == 0 {
			writef("\n")
		}
		writef("0x%08x,", offsets[s]<<8|len(s))
	}
	writef("\n}\n\n")

	writef("var sets = [...][%d]uint16{\n", len(keys))
	for _, s := range t.sets {
		writef("{")
		for i, x := range s {
			if i > 0 {
				writef(", ")
			}
			writef("%d", x)
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var locales = [...][%d][%d]uint16{\n", len(units), len(widths))
	for _, l := range t.locales {
		writef("{")
		for _, u := range l {
			writef("{%d, %d, %d},", u[0], u[1], u[2])
		}
		writef("},\n")
	}
	writef("}\n\n")

	table, err := phash.New(slices.Collect(maps.Keys(t.ids)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var localesByID = [...]uint16{")
	for i := range table.Len() {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d,", t.ids[table.Key(i)])
	}
	writef("\n}\n")
	return nil
}
