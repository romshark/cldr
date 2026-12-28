package main

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/rbt"
)

// ModelTransform is the metadata of a transform of cldr-json.
type ModelTransform struct {
	Visibility    string  `json:"_visibility"`
	Variant       string  `json:"_variant"`
	Alias         *string `json:"_alias"`
	BackwardAlias *string `json:"_backwardAlias"`
	Source        string  `json:"_source"`
	Target        string  `json:"_target"`
	Direction     string  `json:"_direction"`
	RulesFile     string  `json:"_rulesFile"`
}

// entryKind is the kind of an entry of the registry.
type entryKind uint8

const (
	kindRules   entryKind = iota // The rules of a file.
	kindAlias                    // Another ID.
	kindBuiltin                  // A transform implemented in Go.
	kindAny                      // An Any-X transform, as ICU's AnyTransliterator.
)

// entry is an entry of the registry, as ICU's TransliteratorEntry.
type entry struct {
	id     string
	kind   entryKind
	file   string        // The rules file, for kindRules.
	dir    rbt.Direction // The direction of the rules, for kindRules.
	alias  string        // The IDs, for kindAlias.
	hidden bool          // Whether the ID isn't listed.
}

// registry holds the IDs of ICU, by the lowercase ID.
type registry struct {
	entries map[string]*entry
	files   []string // The rules files, sorted.
}

// builtins lists the transforms that ICU implements in code, and package
// translit in Go, with the IDs of ICU.
var builtins = []string{
	"Any-Null", "Any-Remove", "Any-Lower", "Any-Upper", "Any-Title",
	"Any-NFC", "Any-NFD", "Any-NFKC", "Any-NFKD",
	"Any-Hex", "Any-Hex/Unicode", "Any-Hex/Java", "Any-Hex/C", "Any-Hex/XML",
	"Any-Hex/XML10", "Any-Hex/Perl",
	"Hex-Any", "Hex-Any/Unicode", "Hex-Any/Java", "Hex-Any/C", "Hex-Any/XML",
	"Hex-Any/XML10", "Hex-Any/Perl",
}

// hiddenBuiltins lists the transforms that ICU implements in code but
// doesn't list, and those that it lists but package translit lacks.
var hiddenBuiltins = []string{
	"Any-BreakInternal", "Any-FCD", "Any-FCC", "Any-Name", "Name-Any",
}

// icuAliases lists the aliases of ICU that cldr-json lacks.
var icuAliases = [][2]string{
	{"Digit-Tone", "NumericPinyin-Pinyin"},
	{"Tone-Digit", "Pinyin-NumericPinyin"},
}

// readRegistry returns the registry of the transforms of the folder
// transforms in fsys and of ICU, whose IDs icuIDs lists.
func readRegistry(fsys fs.FS, icuIDs []string) (*registry, error) {
	r := &registry{entries: make(map[string]*entry)}
	names, err := fs.Glob(fsys, "transforms/*.json")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		m, err := gen.ReadJSON[ModelTransform](fsys, name)
		if err != nil {
			return nil, err
		}
		if m.RulesFile == "" || path.Ext(m.RulesFile) != ".txt" {
			return nil, fmt.Errorf("%s: bad rules file %q", name, m.RulesFile)
		}
		hidden := false
		switch m.Visibility {
		case "external":
		case "internal":
			hidden = true
		default:
			return nil, fmt.Errorf("%s: bad visibility %q", name, m.Visibility)
		}
		forward := rbt.JoinID(m.Source, m.Target, m.Variant)
		backward := rbt.JoinID(m.Target, m.Source, m.Variant)
		file := "transforms/" + m.RulesFile
		r.files = append(r.files, file)
		e := &entry{id: forward, file: file, dir: rbt.Forward, hidden: hidden}
		if err := r.add(e); err != nil {
			return nil, err
		}
		switch m.Direction {
		case "forward":
		case "both":
			e := &entry{id: backward, file: file, dir: rbt.Reverse, hidden: hidden}
			if err := r.add(e); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%s: bad direction %q", name, m.Direction)
		}
		for _, a := range []struct {
			aliases *string
			id      string
		}{{m.Alias, forward}, {m.BackwardAlias, backward}} {
			if a.aliases == nil {
				continue
			}
			for alias := range strings.FieldsSeq(*a.aliases) {
				e := &entry{id: alias, kind: kindAlias, alias: a.id}
				if err := r.add(e); err != nil {
					return nil, err
				}
			}
		}
	}
	slices.Sort(r.files)
	for _, id := range builtins {
		if err := r.add(&entry{id: id, kind: kindBuiltin}); err != nil {
			return nil, err
		}
	}
	for _, id := range hiddenBuiltins {
		if err := r.add(&entry{id: id, kind: kindBuiltin, hidden: true}); err != nil {
			return nil, err
		}
	}
	for _, a := range icuAliases {
		if err := r.add(&entry{id: a[0], kind: kindAlias, alias: a[1]}); err != nil {
			return nil, err
		}
	}
	// The remaining IDs of ICU are those of AnyTransliterator, whose
	// targets are scripts.
	for _, id := range icuIDs {
		if r.entries[strings.ToLower(id)] != nil {
			continue
		}
		source, _, _, _ := rbt.SplitID(id)
		if source != "Any" {
			return nil, fmt.Errorf("ICU's %s isn't in CLDR", id)
		}
		if err := r.add(&entry{id: id, kind: kindAny}); err != nil {
			return nil, err
		}
	}
	listed := make(map[string]bool)
	for _, id := range icuIDs {
		listed[strings.ToLower(id)] = true
	}
	for key, e := range r.entries {
		if !e.hidden && !listed[key] {
			return nil, fmt.Errorf("ICU doesn't list %s", e.id)
		}
	}
	return r, nil
}

// add adds e, unless it has the ID of another entry.
func (r *registry) add(e *entry) error {
	// ICU skips the aliases of BCP 47 transform extensions.
	if strings.Contains(e.id, "-t-") {
		return nil
	}
	key := strings.ToLower(e.id)
	if r.entries[key] != nil {
		return fmt.Errorf("duplicate ID %s", e.id)
	}
	r.entries[key] = e
	return nil
}

// sorted returns the entries sorted by ID.
func (r *registry) sorted() []*entry {
	var list []*entry
	for _, e := range r.entries {
		list = append(list, e)
	}
	slices.SortFunc(list, func(a, b *entry) int {
		return strings.Compare(strings.ToLower(a.id), strings.ToLower(b.id))
	})
	return list
}
