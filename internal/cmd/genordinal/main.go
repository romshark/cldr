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
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds rules.json, which the package doc tells how to extract.
//
//go:embed rules.json
var cldrFS embed.FS

type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

// ModelRules holds the ordinal rules of each locale that has them, in ICU's syntax.
type ModelRules struct {
	Version ModelVersion      `json:"version"`
	Locales map[string]string `json:"locales"`
}

func main() {
	fOut := flag.String("out", "ordinal_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "ordinal", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the rules in fsys as Go source to path.
func generate(path, pkgName string, fsys fs.FS) error {
	data, err := gen.ReadJSON[ModelRules](fsys, "rules.json")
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

var errUnsupported = errors.New("unsupported")

// The substitutions of package ordinal.
const (
	subNone = iota
	subSelf
	subGroups3
	subGroups32
)

var subNames = [...]string{"subNone", "subSelf", "subGroups3", "subGroups32"}

// rule writes prefix, the number, infix, the text for the plural category
// of the number, and suffix.
type rule struct {
	base                  int
	prefix, infix, suffix string
	sub                   int
	plural                [6]string // By [categories], or empty.
	alias                 string    // The rule set that a rule =%name= formats with.
}

type ruleSet struct {
	negative *rule
	rules    []rule
}

// categories holds the plural categories in the order of package ordinal.
var categories = [...]string{"zero", "one", "two", "few", "many", "other"}

// parse returns the rule sets in text by name. A rule set that only formats
// with another, such as 0: =%digits-ordinal-feminine=;, becomes that one.
// As in ICU, spaces at the start of a rule set, a rule and its text don't count.
// It leaves out the rules of fractions, x.x, which integers don't use.
func parse(text string) (map[string]*ruleSet, error) {
	sets := make(map[string]*ruleSet)
	var set *ruleSet
	var name string
	pieces := strings.Split(text, ";")
	if last := pieces[len(pieces)-1]; strings.TrimLeftFunc(last, isSpace) != "" {
		return nil, fmt.Errorf("text after the last rule: %q", last)
	}
	for _, p := range pieces[:len(pieces)-1] {
		p = strings.TrimLeftFunc(p, isSpace)
		if strings.HasPrefix(p, "%") {
			var rest string
			var ok bool
			name, rest, ok = strings.Cut(p, ":")
			if !ok || !isName(name) {
				return nil, fmt.Errorf("%w: rule set %q", errUnsupported, p)
			}
			if sets[name] != nil {
				return nil, fmt.Errorf("rule set %s twice", name)
			}
			set = new(ruleSet)
			sets[name] = set
			p = strings.TrimLeftFunc(rest, isSpace)
		}
		if set == nil {
			return nil, fmt.Errorf("rule %q before a rule set", p)
		}
		desc, text, ok := strings.Cut(p, ":")
		text = strings.TrimLeftFunc(text, isSpace)
		if !ok || strings.HasPrefix(text, "'") {
			return nil, fmt.Errorf("%w: rule %q of %s", errUnsupported, p, name)
		}
		var err error
		switch desc {
		case "x.x":
			continue
		case "-x":
			if set.negative != nil {
				return nil, fmt.Errorf("negative rule of %s twice", name)
			}
			set.negative = new(rule)
			*set.negative, err = parseRule(text, true)
		default:
			var r rule
			r, err = parseRule(text, false)
			if err == nil {
				r.base, err = parseBase(desc, set.rules)
			}
			set.rules = append(set.rules, r)
		}
		if err != nil {
			return nil, fmt.Errorf("rule %q of %s: %w", p, name, err)
		}
	}
	aliases := make(map[string]string)
	for name, set := range sets {
		if r := set.rules; len(r) == 1 && r[0].alias != "" && set.negative == nil {
			aliases[name] = r[0].alias
			delete(sets, name)
		}
	}
	for name, alias := range aliases {
		target := alias
		for i := 0; sets[target] == nil; i++ {
			if aliases[target] == "" || i == len(aliases) {
				return nil, fmt.Errorf("rule set %s formats with %s, which is missing",
					name, alias)
			}
			target = aliases[target]
		}
		sets[name] = sets[target]
	}
	for name, set := range sets {
		switch {
		case len(set.rules) == 0:
			return nil, fmt.Errorf("rule set %s without rules", name)
		case set.rules[0].base != 0:
			return nil, fmt.Errorf("rule set %s without a rule for 0", name)
		}
		for _, r := range append([]rule{orEmpty(set.negative)}, set.rules...) {
			if r.alias != "" {
				return nil, fmt.Errorf("%w: rule set %s formats with %s",
					errUnsupported, name, r.alias)
			}
		}
	}
	return sets, nil
}

// orEmpty returns *r, or an empty rule if r is nil.
func orEmpty(r *rule) rule {
	if r == nil {
		return rule{}
	}
	return *r
}

// isSpace reports whether r is in Pattern_White_Space, which ICU skips in rules.
func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u0085',
		'\u200e', '\u200f', '\u2028', '\u2029':
		return true
	}
	return false
}

// isName reports whether s is the name of a public rule set, such as
// %digits-ordinal-feminine.
func isName(s string) bool {
	rest, ok := strings.CutPrefix(s, "%")
	if !ok || rest == "" || strings.HasPrefix(rest, "%") {
		return false
	}
	for i := range len(rest) {
		if c := rest[i]; (c < 'a' || 'z' < c) && c != '-' {
			return false
		}
	}
	return true
}

// parseBase returns the base value desc of a rule that follows rules.
// Base values must ascend, as in ICU, and fit in a byte of package ordinal.
func parseBase(desc string, rules []rule) (int, error) {
	base, err := strconv.Atoi(desc)
	if err != nil || base < 0 || base > 255 || strconv.Itoa(base) != desc {
		return 0, fmt.Errorf("%w: base value %q", errUnsupported, desc)
	}
	if len(rules) > 0 && base <= rules[len(rules)-1].base {
		return 0, fmt.Errorf("base value %d after %d", base, rules[len(rules)-1].base)
	}
	return base, nil
}

// parseRule parses the text of a rule, that of negative numbers if negative.
// It takes the substitutions =#,##0= and =#,##,##0=, or >>, >#,##0> and >#,##,##0>
// if negative, then a plural $(ordinal,...)$. A rule =%name= alone formats with
// another rule set.
func parseRule(text string, negative bool) (rule, error) {
	var r rule
	lit, rest := &r.prefix, text
	for rest != "" {
		i := strings.IndexAny(rest, "=<>$")
		if i < 0 {
			*lit += rest
			break
		}
		if rest[i] == '$' && !strings.HasPrefix(rest[i:], "$(") {
			*lit, rest = *lit+rest[:i+1], rest[i+1:]
			continue
		}
		*lit, rest = *lit+rest[:i], rest[i:]
		switch c := rest[0]; c {
		case '=', '>':
			j := strings.IndexByte(rest[1:], c)
			if j < 0 || r.sub != subNone || r.alias != "" {
				return r, fmt.Errorf("%w: substitution in %q", errUnsupported, text)
			}
			sub := rest[:j+2]
			rest = rest[j+2:]
			switch {
			case negative && sub == ">>":
				r.sub = subSelf
			case sub == "=#,##0=" && !negative, sub == ">#,##0>" && negative:
				r.sub = subGroups3
			case sub == "=#,##,##0=" && !negative, sub == ">#,##,##0>" && negative:
				r.sub = subGroups32
			case !negative && text == sub && isName(sub[1:len(sub)-1]):
				r.alias = sub[1 : len(sub)-1]
			default:
				return r, fmt.Errorf("%w: substitution %s", errUnsupported, sub)
			}
			lit = &r.infix
		case '$':
			j := strings.Index(rest, ")$")
			if j < 0 || negative || r.sub == subNone || lit != &r.infix {
				return r, fmt.Errorf("%w: plural in %q", errUnsupported, text)
			}
			var err error
			if r.plural, err = parsePlural(rest[2:j]); err != nil {
				return r, err
			}
			rest = rest[j+2:]
			lit = &r.suffix
		default:
			return r, fmt.Errorf("%w: substitution in %q", errUnsupported, text)
		}
	}
	if r.plural == [6]string{} {
		r.infix, r.suffix = "", r.infix+r.suffix
	}
	return r, nil
}

// parsePlural returns the texts by plural category of a plural pattern,
// such as ordinal,one{st}two{nd}few{rd}other{th}. As in ICU, categories
// without a text take that of other.
func parsePlural(s string) ([6]string, error) {
	var texts [6]string
	var seen [6]bool
	rest, ok := strings.CutPrefix(s, "ordinal,")
	for ok && rest != "" {
		var k, text string
		k, rest, ok = strings.Cut(rest, "{")
		i := slices.Index(categories[:], k)
		if ok {
			text, rest, ok = strings.Cut(rest, "}")
		}
		if !ok || i < 0 || seen[i] || strings.ContainsAny(text, "{'#") {
			ok = false
			break
		}
		texts[i], seen[i] = text, true
	}
	if !ok || !seen[len(seen)-1] {
		return texts, fmt.Errorf("%w: plural %q", errUnsupported, s)
	}
	for i := range texts {
		if !seen[i] {
			texts[i] = texts[len(texts)-1]
		}
	}
	return texts, nil
}

// tables holds the data of ordinal_gen.go.
type tables struct {
	sets    []*ruleSet   // Each distinct one once.
	locales []localeSets // und first.
}

// localeSets holds the rule sets of a locale by name, as indexes in sets.
type localeSets struct {
	tag   string
	names []string
	sets  []int
}

// build parses the rules of each locale into tables.
func build(rules map[string]string) (*tables, error) {
	if _, ok := rules["und"]; !ok {
		return nil, errors.New("no rules of the root locale und")
	}
	tags := make(map[string]string, len(rules))
	for _, k := range slices.Sorted(maps.Keys(rules)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return nil, err
		}
		if l, ok := tags[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", l, k)
		}
		tags[tag.String()] = k
	}
	sorted := slices.Sorted(maps.Keys(tags))
	i := slices.Index(sorted, "und")
	sorted = slices.Insert(slices.Delete(sorted, i, i+1), 0, "und")

	t := new(tables)
	index := make(map[string]int)
	for _, tag := range sorted {
		k := tags[tag]
		sets, err := parse(rules[k])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if sets["%digits-ordinal"] == nil {
			return nil, fmt.Errorf("%s: no rule set %%digits-ordinal", k)
		}
		// The default comes first, which makes that of und set 0, for the zero Format.
		names := slices.Sorted(maps.Keys(sets))
		i := slices.Index(names, "%digits-ordinal")
		names = slices.Insert(slices.Delete(names, i, i+1), 0, "%digits-ordinal")
		l := localeSets{tag: tag, names: names}
		for _, name := range l.names {
			key := fmt.Sprintf("%+v %+v", orEmpty(sets[name].negative), sets[name].rules)
			j, ok := index[key]
			if !ok {
				j = len(t.sets)
				index[key] = j
				t.sets = append(t.sets, sets[name])
			}
			l.sets = append(l.sets, j)
		}
		t.locales = append(t.locales, l)
	}
	return t, nil
}

func write(b *bytes.Buffer, pkgName, cldrVersion string, t *tables) error {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genordinal. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", cldrVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	plurals := [][6]string{{}}
	writef("var rules = [...]rule{\n")
	for _, set := range t.sets {
		rules := set.rules
		if set.negative != nil {
			rules = append([]rule{*set.negative}, rules...)
		}
		for _, r := range rules {
			p := slices.Index(plurals, r.plural)
			if p < 0 {
				p = len(plurals)
				plurals = append(plurals, r.plural)
			}
			writef("{")
			for _, f := range [...]struct {
				name, value string
			}{
				{"prefix", strconv.Quote(r.prefix)},
				{"infix", strconv.Quote(r.infix)},
				{"suffix", strconv.Quote(r.suffix)},
				{"base", strconv.Itoa(r.base)},
				{"sub", subNames[r.sub]},
				{"plural", strconv.Itoa(p)},
			} {
				if f.value != `""` && f.value != "0" && f.value != "subNone" {
					writef("%s: %s, ", f.name, f.value)
				}
			}
			writef("},\n")
		}
	}
	writef("}\n\n")

	writef("var plurals = [...][%d]string{\n", len(categories))
	for _, p := range plurals {
		writef("{")
		for _, s := range p {
			writef("%q, ", s)
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var ruleSets = [...]ruleSet{\n")
	first := 0
	for _, set := range t.sets {
		n := len(set.rules)
		if set.negative != nil {
			n++
		}
		writef("{first: %d, n: %d, negative: %t},\n", first, n, set.negative != nil)
		first += n
	}
	writef("}\n\n")

	writef("var setNames = [...]setName{\n")
	for _, l := range t.locales {
		for i, name := range l.names {
			writef("{%q, %d},", name, l.sets[i])
		}
		writef("\n")
	}
	writef("}\n\n")

	writef("var locales = [...]localeData{\n")
	first = 0
	for _, l := range t.locales {
		writef("{first: %d, n: %d}, // %s\n", first, len(l.names), l.tag)
		first += len(l.names)
	}
	writef("}\n\n")

	return writeLocaleIDs(writef, t)
}

// writeLocaleIDs writes the locales by tag. So that common tags take one lookup,
// it adds the likely region to locales without one, such as en-US for en.
func writeLocaleIDs(writef func(string, ...any), t *tables) error {
	ids := make(map[string]int, len(t.locales))
	for i, l := range t.locales {
		ids[l.tag] = i
	}
	byID := maps.Clone(ids)
	for _, l := range t.locales {
		if tag, ok := gen.LikelyRegion(locale.MustParse(l.tag)); ok {
			if _, ok := byID[tag.String()]; !ok {
				byID[tag.String()] = nearest(tag, ids)
			}
		}
	}
	table, err := phash.New(slices.Collect(maps.Keys(byID)))
	if err != nil {
		return err
	}
	writef("var localeIDs = %#v\n\n", table)
	writef("var localesByID = [...]uint16{\n")
	for i := range table.Len() {
		writef("%d, // %s\n", byID[table.Key(i)], table.Key(i))
	}
	writef("}\n")
	return nil
}

// nearest returns the index in ids of tag or its nearest parent there.
// The root locale und must be there.
func nearest(tag locale.Tag, ids map[string]int) int {
	for {
		if i, ok := ids[tag.String()]; ok {
			return i
		}
		tag = tag.Parent()
	}
}
