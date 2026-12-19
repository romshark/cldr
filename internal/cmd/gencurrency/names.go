package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/locale"
)

// ModelNames holds the currency names of each locale that differ from those
// of its parent by truncation, by code and kind. null decodes as "".
type ModelNames struct {
	Version ModelVersion                            `json:"version"`
	Locales map[string]map[string]map[string]string `json:"locales"`
}

// nameKinds holds the kinds of names in the order of package currency.
var nameKinds = [...]string{"zero", "one", "two", "few", "many", "other", "name"}

// otherKind and displayKind index nameKinds.
const (
	otherKind   = 5
	displayKind = 6
)

// name is a name keyed by code*8 + kind, which index the codes and nameKinds.
type name struct {
	key  int
	text string
}

// buildNames returns, by tag, the names that each locale of own keeps, sorted
// by key: those that package currency wouldn't find through [locale.Tag.Parent],
// falling back from the display name to one, and from a plural category to other.
func buildNames(
	codes []code, own map[string]map[string]map[string]string,
) (map[string][]name, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no names of the root locale und")
	}
	if len(codes)*8 > 1<<16 {
		return nil, errors.New("too many currencies for the keys of their names")
	}
	index := make(map[string]int, len(codes))
	for i, c := range codes {
		index[c.code] = i
	}
	for l, names := range own {
		for c := range names {
			if _, ok := index[c]; !ok {
				return nil, fmt.Errorf("%s: names of unknown currency %q", l, c)
			}
			for k, text := range names[c] {
				if !slices.Contains(nameKinds[:], k) {
					return nil, fmt.Errorf("%s: unknown name %q of %s", l, k, c)
				}
				// Package unit puts names into unit patterns.
				if strings.ContainsAny(text, "{}'") {
					return nil, fmt.Errorf("%s: invalid name %q of %s", l, text, c)
				}
			}
		}
	}

	// tags maps tags to the locales of own, and parents each tag but und
	// to its nearest parent in tags.
	tags := make(map[string]string, len(own))
	for _, l := range slices.Sorted(maps.Keys(own)) {
		tag, err := locale.Parse(l)
		if err != nil {
			return nil, err
		}
		if k, ok := tags[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", k, l)
		}
		tags[tag.String()] = l
	}
	parents := make(map[string]string, len(tags))
	for k := range tags {
		if k == "und" {
			continue
		}
		p := locale.MustParse(k).Parent()
		for tags[p.String()] == "" {
			p = p.Parent()
		}
		parents[k] = p.String()
	}

	resolved := resolveNames(own)
	stored := make(map[string]map[int]string, len(tags))
	// lookup returns the name of key that k or its nearest parent keeps.
	lookup := func(k string, key int) (string, bool) {
		for ; k != ""; k = parents[k] {
			if s, ok := stored[k][key]; ok {
				return s, true
			}
		}
		return "", false
	}
	var store func(k string)
	store = func(k string) {
		if _, ok := stored[k]; ok {
			return
		}
		if p, ok := parents[k]; ok {
			store(p)
		}
		s := make(map[int]string)
		stored[k] = s
		names := resolved[tags[k]]
		for ci, c := range codes {
			n := names[c.code]
			otherName := cmp.Or(n["other"], n["name"], c.code)
			// found returns the name of kind j that package currency finds
			// if k doesn't keep it.
			found := func(j int) string {
				if s, ok := lookup(parents[k], ci*8+j); ok {
					return s
				}
				switch j {
				case otherKind:
					return c.code
				case displayKind:
					return cmp.Or(n["one"], otherName)
				}
				return otherName
			}
			for j, kind := range nameKinds {
				text := cmp.Or(n[kind], otherName)
				if j == displayKind {
					text = cmp.Or(n[kind], c.code)
				}
				if found(j) != text {
					s[ci*8+j] = text
				}
			}
		}
	}
	byTag := make(map[string][]name, len(tags))
	for k := range tags {
		store(k)
	}
	for k, s := range stored {
		var list []name
		for _, key := range slices.Sorted(maps.Keys(s)) {
			list = append(list, name{key, s[key]})
		}
		byTag[k] = list
	}
	return byTag, nil
}

// resolveNames returns the names of each locale of own, inherited ones
// included and empty ones dropped.
func resolveNames(
	own map[string]map[string]map[string]string,
) map[string]map[string]map[string]string {
	resolved := make(map[string]map[string]map[string]string, len(own))
	var namesOf func(l string) map[string]map[string]string
	namesOf = func(l string) map[string]map[string]string {
		if r, ok := resolved[l]; ok {
			return r
		}
		r := make(map[string]map[string]string)
		if l != "und" {
			for c, names := range namesOf(truncate(l, own)) {
				r[c] = maps.Clone(names)
			}
		}
		for c, names := range own[l] {
			if r[c] == nil {
				r[c] = make(map[string]string)
			}
			maps.Copy(r[c], names)
			maps.DeleteFunc(r[c], func(_, text string) bool { return text == "" })
			if len(r[c]) == 0 {
				delete(r, c)
			}
		}
		resolved[l] = r
		return r
	}
	for l := range own {
		namesOf(l)
	}
	return resolved
}

// nameTextBits matches that of package currency.
const nameTextBits = 8

// writeNames writes the names that each locale keeps, und last.
func writeNames(
	writef func(string, ...any), locales []string, byTag map[string][]name,
) error {
	order := append(slices.Clone(locales), "und")
	var all []string
	for _, k := range order {
		for _, n := range byTag[k] {
			all = append(all, n.text)
		}
	}
	texts, offsets, err := gen.Pack(all)
	if err != nil {
		return err
	}
	if len(texts) >= 1<<(32-nameTextBits) {
		return errors.New("names too long for the offsets of nameText")
	}
	writef("const nameTexts = %s\n\n", gen.LongString(texts))

	writef("var nameStarts = [...]uint32{")
	n := 0
	for i, k := range order {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d,", n)
		n += len(byTag[k])
	}
	writef("%d,\n}\n\n", n)
	writef("var nameKeys = [...]uint16{\n")
	for _, k := range order {
		for _, n := range byTag[k] {
			writef("%d,", n.key)
		}
		if len(byTag[k]) > 0 {
			writef(" // %s\n", k)
		}
	}
	writef("}\n\n")
	writef("var names = [...]nameText{\n")
	for _, k := range order {
		for _, n := range byTag[k] {
			if len(n.text) >= 1<<nameTextBits {
				return fmt.Errorf("name %q too long", n.text)
			}
			writef("%d,", offsets[n.text]<<nameTextBits|len(n.text))
		}
		if len(byTag[k]) > 0 {
			writef("\n")
		}
	}
	writef("}\n\n")
	return nil
}
