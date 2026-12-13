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

// cldrFS holds listpatterns.json, which the package doc tells how to extract.
//
//go:embed listpatterns.json
var cldrFS embed.FS

type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelListPatterns struct {
	Version ModelVersion           `json:"version"`
	Locales map[string]ModelLocale `json:"locales"`
}

// ModelLocale holds the list patterns of a locale by style and part,
// such as standard and end, where they differ from those of its truncation parent.
type ModelLocale map[string]map[string]string

// styles holds the styles of CLDR by type and width, in the order
// of list.And, list.Or and list.Unit, and of list.Wide, list.Short and list.Narrow.
var styles = [3][3]string{
	{"standard", "standard-short", "standard-narrow"},
	{"or", "or-short", "or-narrow"},
	{"unit", "unit-short", "unit-narrow"},
}

// parts holds the parts of a style in CLDR, in the order of the sets in list_gen.go.
var parts = [...]string{"2", "start", "middle", "end"}

// style holds the patterns of a style in the order of [parts].
type style [len(parts)]string

// patterns holds the styles of a locale in the order of [styles].
type patterns [3][3]style

func main() {
	fOut := flag.String("out", "list_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "list", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the list patterns in fsys as Go source to path.
func generate(path, pkgName string, fsys fs.FS) error {
	data, err := gen.ReadJSON[ModelListPatterns](fsys, "listpatterns.json")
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

// tables holds the data of list_gen.go. Each slice holds each distinct value once.
type tables struct {
	patterns []string       // {0}sep{1}suffix.
	sets     [][4]int       // The index in patterns of each part of a style.
	locales  [][3][3]int    // The index in sets of each style of a locale.
	ids      map[string]int // The index in locales of each tag.
}

// build resolves the patterns of each locale in own, and adds the likely region
// of each locale without one, such as en-US for en, so that common tags take
// one lookup. The root locale und comes first in each table, so that the zero
// list.Format is that of list.And in und.
func build(own map[string]ModelLocale) (*tables, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no list patterns of the root locale und")
	}
	for _, k := range slices.Sorted(maps.Keys(own)) {
		for _, name := range slices.Sorted(maps.Keys(own[k])) {
			if !slices.ContainsFunc(styles[:], func(s [3]string) bool {
				return slices.Contains(s[:], name)
			}) {
				return nil, fmt.Errorf("%s: unknown style %s", k, name)
			}
			for _, part := range slices.Sorted(maps.Keys(own[k][name])) {
				if !slices.Contains(parts[:], part) {
					return nil, fmt.Errorf("%s: %s: unknown part %s", k, name, part)
				}
			}
		}
	}
	resolved := make(map[string]patterns, len(own))
	var resolve func(k string) patterns
	resolve = func(k string) patterns {
		if p, ok := resolved[k]; ok {
			return p
		}
		var p patterns
		if k != "und" {
			p = resolve(truncate(k, own))
		}
		for t := range styles {
			for w, name := range styles[t] {
				for i, part := range parts {
					if s, ok := own[k][name][part]; ok {
						p[t][w][i] = s
					}
				}
			}
		}
		resolved[k] = p
		return p
	}

	t := &tables{ids: make(map[string]int, len(own))}
	patternIndex := make(map[string]int)
	setIndex := make(map[[4]int]int)
	localeIndex := make(map[[3][3]int]int)
	add := func(k string, p patterns) (int, error) {
		var l [3][3]int
		for ti := range styles {
			for w, name := range styles[ti] {
				var set [4]int
				for i, s := range p[ti][w] {
					if _, _, err := split(s); err != nil {
						return 0, fmt.Errorf("%s: %s: %s: %w", k, name, parts[i], err)
					}
					set[i] = addIndex(patternIndex, &t.patterns, s)
				}
				l[ti][w] = addIndex(setIndex, &t.sets, set)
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
	if len(t.locales) > 1<<8 || len(t.sets) > 1<<16 || len(t.patterns) > 1<<16 {
		return nil, errors.New("too many list patterns")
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

// split returns the separator and the suffix of the pattern {0}sep{1}suffix.
// It fails on apostrophes, which quote in patterns, and on other braces.
func split(pattern string) (sep, suffix string, err error) {
	rest, ok := strings.CutPrefix(pattern, "{0}")
	if ok {
		sep, suffix, ok = strings.Cut(rest, "{1}")
	}
	if !ok || strings.ContainsAny(sep+suffix, "{}'") {
		return "", "", fmt.Errorf("pattern %q isn't {0}…{1}…", pattern)
	}
	if len(sep) >= 1<<8 || len(suffix) >= 1<<8 {
		return "", "", fmt.Errorf("pattern %q is too long", pattern)
	}
	return sep, suffix, nil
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

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genlist. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", cldrVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	texts := make([]string, len(t.patterns))
	for i, p := range t.patterns {
		sep, suffix, _ := split(p)
		texts[i] = sep + suffix
	}
	text, offsets, err := gen.Pack(texts)
	if err != nil {
		return err
	}
	if len(text) >= 1<<16 {
		return errors.New("list patterns too long")
	}
	writef("const patternText = %s\n\n", gen.LongString(text))
	writef("var patterns = [...]uint32{")
	for i, p := range t.patterns {
		if i%8 == 0 {
			writef("\n")
		}
		sep, suffix, _ := split(p)
		writef("0x%08x,", offsets[texts[i]]<<16|len(sep)<<8|len(suffix))
	}
	writef("\n}\n\n")

	writef("var sets = [...][4]uint16{")
	for i, s := range t.sets {
		if i%6 == 0 {
			writef("\n")
		}
		writef("{%d, %d, %d, %d},", s[0], s[1], s[2], s[3])
	}
	writef("\n}\n\n")

	writef("var locales = [...][3][3]uint16{\n")
	for _, l := range t.locales {
		writef("{")
		for _, s := range l {
			writef("{%d, %d, %d},", s[0], s[1], s[2])
		}
		writef("},\n")
	}
	writef("}\n\n")

	table, err := phash.New(slices.Collect(maps.Keys(t.ids)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var localesByID = [...]uint8{")
	for i := range table.Len() {
		if i%32 == 0 {
			writef("\n")
		}
		writef("%d,", t.ids[table.Key(i)])
	}
	writef("\n}\n")
	return nil
}
