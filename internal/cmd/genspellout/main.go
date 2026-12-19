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

// cldrFS holds rules.json, icu.json and transforms.json, made as the package
// doc says.
//
//go:embed rules.json icu.json transforms.json
var cldrFS embed.FS

type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
	ICUVersion  string `json:"icu"`
}

// ModelRules holds the rules of each locale that has them, in ICU's syntax.
type ModelRules struct {
	Version ModelVersion      `json:"version"`
	Locales map[string]string `json:"locales"`
}

// ModelICU holds what ICU adds to the rules of CLDR: locale aliases, such as yue
// for zh-Hant-HK, and the duration rules of locales.
type ModelICU struct {
	Version   ModelVersion      `json:"version"`
	Aliases   map[string]string `json:"aliases"`
	Durations map[string]string `json:"durations"`
}

func main() {
	fOut := flag.String("out", "spellout_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "spellout", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the rules in fsys as Go source to path.
func generate(path, pkgName string, fsys fs.FS) error {
	spellout, err := gen.ReadJSON[ModelRules](fsys, "rules.json")
	if err != nil {
		return err
	}
	icu, err := gen.ReadJSON[ModelICU](fsys, "icu.json")
	if err != nil {
		return err
	}
	// The context transforms of number-spellout of the locales whose transforms
	// differ from those of their parents.
	transforms, err := gen.ReadJSON[map[string]gen.ModelTransforms](
		fsys, "transforms.json")
	if err != nil {
		return err
	}
	t, err := build(spellout.Locales, icu.Durations, icu.Aliases)
	if err != nil {
		return err
	}
	if err := t.setCasing(transforms); err != nil {
		return err
	}
	var buffer bytes.Buffer
	err = write(&buffer, pkgName, spellout.Version.CLDRVersion,
		icu.Version.ICUVersion, t)
	if err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// tables holds the data of spellout_gen.go.
type tables struct {
	sets      []*ruleSet // One of each class, the default of und first.
	classes   map[*ruleSet]int
	locales   []localeSets   // und first.
	durations []localeSets   // Of the locales with duration rules.
	aliases   map[string]int // The index in locales of each alias.
}

// localeSets holds the public rule sets of a locale by name, the default first,
// as indexes in sets, and the index in durations of its duration rule sets.
type localeSets struct {
	tag      string
	names    []string
	sets     []int
	duration int
	casing   int // The bits of number-spellout in its context transforms.
}

// build parses the rules of each locale into tables.
func build(spellout, durations, aliases map[string]string) (*tables, error) {
	parsed, err := parseLocales(spellout)
	if err != nil {
		return nil, err
	}
	parsedDurations, err := parseLocales(durations)
	if err != nil {
		return nil, fmt.Errorf("durations: %w", err)
	}
	for tag, f := range parsedDurations {
		if f.def.name != "%duration" {
			return nil, fmt.Errorf("durations of %s: no rule set %%duration", tag)
		}
	}
	tags := slices.Sorted(maps.Keys(parsed))
	i := slices.Index(tags, "und")
	tags = slices.Insert(slices.Delete(tags, i, i+1), 0, "und")

	durationTags := slices.Sorted(maps.Keys(parsedDurations))

	// The default of und comes first, for the zero Format.
	all := []*ruleSet{parsed["und"].def}
	for _, tag := range tags {
		all = append(all, parsed[tag].sets...)
	}
	for _, tag := range durationTags {
		all = append(all, parsedDurations[tag].sets...)
	}
	t := &tables{classes: refine(all)}
	for _, s := range all {
		if t.classes[s] == len(t.sets) {
			t.sets = append(t.sets, s)
		}
	}
	for _, tag := range durationTags {
		t.durations = append(t.durations, t.publicSets(tag, parsedDurations[tag]))
	}
	for _, tag := range tags {
		l := t.publicSets(tag, parsed[tag])
		d := nearest(locale.MustParse(tag), func(tag string) bool {
			return parsedDurations[tag] != nil
		})
		l.duration = slices.Index(durationTags, d)
		t.locales = append(t.locales, l)
	}
	if t.aliases, err = resolve(aliases, tags); err != nil {
		return nil, err
	}
	return t, nil
}

// publicSets returns the public rule sets of f, the rules of tag.
func (t *tables) publicSets(tag string, f *formatter) localeSets {
	l := localeSets{
		tag:   tag,
		names: []string{f.def.name[1:]},
		sets:  []int{t.classes[f.def]},
	}
	for _, s := range f.sets {
		if s.public() && s != f.def {
			l.names = append(l.names, s.name[1:])
			l.sets = append(l.sets, t.classes[s])
		}
	}
	return l
}

// resolve maps each alias and alias target missing from tags to the index in tags
// of the locale whose rules ICU uses. Targets inherit by truncation, not by the
// parents of CLDR: zh-Hant-MO takes the rules of zh-Hant, not of zh-Hant-HK,
// which is yue.
func resolve(aliases map[string]string, tags []string) (map[string]int, error) {
	canonical := make(map[string]string, len(aliases))
	for k, v := range aliases {
		from, err := locale.Parse(k)
		if err != nil {
			return nil, err
		}
		to, err := locale.Parse(v)
		if err != nil {
			return nil, err
		}
		canonical[from.String()] = to.String()
	}
	resolved := make(map[string]int, 2*len(aliases))
	for _, tag := range slices.Concat(slices.Collect(maps.Keys(canonical)),
		slices.Collect(maps.Values(canonical))) {
		if slices.Contains(tags, tag) {
			continue
		}
		to := tag
		for n := 0; !slices.Contains(tags, to); n++ {
			switch {
			case n > len(canonical)+8:
				return nil, fmt.Errorf("aliases of %s loop", tag)
			case canonical[to] != "":
				to = canonical[to]
			case strings.Contains(to, "-"):
				to = to[:strings.LastIndexByte(to, '-')]
			default:
				to = "und"
			}
		}
		resolved[tag] = slices.Index(tags, to)
	}
	return resolved, nil
}

// parseLocales parses the rules of each locale by its canonical tag.
// The tags must be distinct, and include the root locale und.
func parseLocales(rules map[string]string) (map[string]*formatter, error) {
	parsed := make(map[string]*formatter, len(rules))
	keys := make(map[string]string, len(rules))
	for _, k := range slices.Sorted(maps.Keys(rules)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return nil, err
		}
		if l, ok := keys[tag.String()]; ok {
			return nil, fmt.Errorf("locales %q and %q have the same tag", l, k)
		}
		keys[tag.String()] = k
		if parsed[tag.String()], err = parseFormatter(rules[k]); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	if parsed["und"] == nil {
		return nil, errors.New("no rules of the root locale und")
	}
	return parsed, nil
}

// nearest returns tag or its nearest parent for which has reports true, as it must
// for und.
func nearest(tag locale.Tag, has func(string) bool) string {
	for !has(tag.String()) {
		tag = tag.Parent()
	}
	return tag.String()
}

// refine numbers the classes of rule sets that format alike, in the order they
// first appear in sets. By partition refinement, it starts from classes of equal
// rules and splits them until the rule sets of each class refer to the same
// classes.
func refine(sets []*ruleSet) map[*ruleSet]int {
	sigs := make(map[*ruleSet]string, len(sets))
	refs := make(map[*ruleSet][]*ruleSet, len(sets))
	for _, s := range sets {
		sigs[s], refs[s] = signature(s)
	}
	classes, n := number(sets, func(s *ruleSet) string { return sigs[s] })
	for {
		next, m := number(sets, func(s *ruleSet) string {
			var b strings.Builder
			fmt.Fprint(&b, classes[s])
			for _, r := range refs[s] {
				fmt.Fprint(&b, " ", classes[r])
			}
			return b.String()
		})
		if m == n {
			return next
		}
		classes, n = next, m
	}
}

// number numbers the sets by key, in the order the keys first appear, and returns
// how many keys there are.
func number(sets []*ruleSet, key func(*ruleSet) string) (map[*ruleSet]int, int) {
	ids := make(map[string]int)
	classes := make(map[*ruleSet]int, len(sets))
	for _, s := range sets {
		k := key(s)
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		classes[s] = id
	}
	return classes, len(ids)
}

// signature returns all that s formats with, except the other rule sets, which it
// returns in the order of their references.
func signature(s *ruleSet) (string, []*ruleSet) {
	var b strings.Builder
	var refs []*ruleSet
	fmt.Fprintf(&b, "fraction=%t\n", s.fraction)
	for _, r := range s.all() {
		fmt.Fprintf(&b, "%d/%d %q %q", r.base, r.divisor(), r.point, r.text)
		if r.plural != nil {
			fmt.Fprintf(&b, " plural %d-%d %+v", r.pluralStart, r.pluralEnd, *r.plural)
		}
		for _, sub := range r.subs {
			fmt.Fprintf(&b, " sub %d@%d %q %t %t %t", sub.kind, sub.pos, sub.pattern,
				sub.byDigits, sub.spaces, sub.zeros)
			if sub.pred != nil {
				fmt.Fprintf(&b, " pred %d", slices.Index(s.rules, sub.pred))
			}
			switch sub.set {
			case nil:
			case s:
				b.WriteString(" self")
			default:
				b.WriteString(" ref")
				refs = append(refs, sub.set)
			}
		}
		b.WriteByte('\n')
	}
	return b.String(), refs
}

// all returns the rules of s: the normal rules, the special rules in the order
// of ruleSet.special, and the extra fraction rules.
func (s *ruleSet) all() []*rule {
	rules := slices.Clone(s.rules)
	for _, r := range s.special {
		if r != nil {
			rules = append(rules, r)
		}
	}
	return append(rules, s.extra...)
}

// The flags of substitutions in package spellout.
const (
	flagSelf    = 1 << iota // It formats with the rule set of its rule.
	flagPattern             // It formats with the pattern ref.
	flagDigits              // It formats fractions digit by digit.
	flagSpaces              // It separates the digits by spaces.
	flagZeros               // It writes the leading zeros of numerators.
	flagPred                // It formats with the rule ref rules back, for >>>.
)

// The flags of rule sets in package spellout.
const (
	setFraction = 1 << iota // A fraction rule set: base values are denominators.
	setComma                // It has rules for the decimal separator ,.
)

// outRule is a rule of package spellout.
type outRule struct {
	text         string // Without the plural pattern.
	base, plural int
	subs         [2]int
	pos          [3]int // Of subs, then of plural.
	info         int    // Index in divisors | the number of subs before plural << 6.
}

type outSet struct {
	first, n int
	special  [6]int // 1 + the index of each special rule in the rules, or 0.
	flags    int
}

type commaRule struct{ set, special, rule int }

// out holds the tables of package spellout.
type out struct {
	rules    []outRule
	sets     []outSet
	commas   []commaRule
	texts    []string // To pack.
	bases    []int64
	divisors []int64
	subs     []string // Go literals, an empty one first.
	patterns []pattern
	plurals  []plural // An empty one first.
}

func write(b *bytes.Buffer, pkgName, cldrVersion, icuVersion string, t *tables) error {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	o := &out{subs: []string{""}, plurals: []plural{{}}, patterns: []pattern{{}}}
	for si, s := range t.sets {
		set := outSet{first: len(o.rules), n: len(s.rules)}
		if s.fraction {
			set.flags |= setFraction
		}
		for _, r := range s.rules {
			if err := o.addRule(r, s, t.classes); err != nil {
				return err
			}
		}
		for i, r := range s.special {
			if r != nil {
				if err := o.addRule(r, s, t.classes); err != nil {
					return err
				}
				set.special[i] = len(o.rules)
			}
		}
		for _, r := range s.extra {
			if err := o.addRule(r, s, t.classes); err != nil {
				return err
			}
			set.flags |= setComma
			c := commaRule{si, specialIndex(r.base), len(o.rules) - 1}
			o.commas = append(o.commas, c)
		}
		o.sets = append(o.sets, set)
	}
	names := 0
	for _, l := range slices.Concat(t.locales, t.durations) {
		o.texts = append(o.texts, l.names...)
		names += len(l.names)
	}
	switch {
	case len(o.sets) > 1<<16, len(o.rules) > 1<<16, len(o.subs) > 1<<16,
		len(o.bases) > 1<<16, len(o.plurals) > 1<<16, len(o.patterns) > 1<<16,
		names >= 1<<16:
		return errors.New("tables too long")
	case len(o.divisors) > 1<<6:
		return fmt.Errorf("%d divisors", len(o.divisors))
	}
	packed, offsets, err := gen.Pack(o.texts)
	if err != nil {
		return err
	}
	if len(packed) >= 1<<24 {
		return fmt.Errorf("texts of %d bytes", len(packed))
	}
	// ref returns s as text in package spellout takes it.
	ref := func(s string) string {
		if s == "" {
			return "0"
		}
		return fmt.Sprintf("%d<<8 | %d", offsets[s], len(s))
	}

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genspellout. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n", cldrVersion)
	writef("// ICU Version of the durations: %s\n\n", icuVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	writef("var texts = %s\n\n", gen.LongString(packed))

	writef("var rules = [...]rule{\n")
	for _, r := range o.rules {
		writef("{text: %s", ref(r.text))
		if r.base != 0 {
			writef(", base: %d", r.base)
		}
		if r.plural != 0 {
			writef(", plural: %d", r.plural)
		}
		if r.subs != [2]int{} {
			writef(", subs: [2]uint16{%d, %d}", r.subs[0], r.subs[1])
		}
		if r.pos != [3]int{} {
			writef(", pos: [3]uint8{%d, %d, %d}", r.pos[0], r.pos[1], r.pos[2])
		}
		if r.info != 0 {
			writef(", info: %d", r.info)
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var ruleSets = [...]ruleSet{\n")
	for _, s := range o.sets {
		writef("{first: %d, n: %d", s.first, s.n)
		if s.special != [6]int{} {
			writef(", special: [6]uint16{%d, %d, %d, %d, %d, %d}", s.special[0],
				s.special[1], s.special[2], s.special[3], s.special[4], s.special[5])
		}
		if s.flags != 0 {
			writef(", flags: %d", s.flags)
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var commaRules = [...]commaRule{\n")
	for _, c := range o.commas {
		writef("{set: %d, special: %d, rule: %d},\n", c.set, c.special, c.rule)
	}
	writef("}\n\n")

	writef("var bases = [...]int64{\n")
	for _, x := range o.bases {
		writef("%d,\n", x)
	}
	writef("}\n\n")

	writef("var divisors = [...]int64{\n")
	for _, x := range o.divisors {
		writef("%d,\n", x)
	}
	writef("}\n\n")

	writef("var subs = [...]sub{\n")
	for _, s := range o.subs {
		writef("{%s},\n", s)
	}
	writef("}\n\n")

	writef("var patterns = [...]pattern{\n")
	for _, p := range o.patterns {
		writef("{minInt: %d, minFrac: %d, maxFrac: %d, primary: %d, secondary: %d",
			p.minInt, p.minFrac, p.maxFrac, p.primary, p.secondary)
		if p.point {
			writef(", point: true")
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var plurals = [...]pluralTexts{\n")
	for _, p := range o.plurals {
		if p == (plural{}) {
			writef("{},\n")
			continue
		}
		writef("{texts: [6]uint32{")
		for _, s := range p.texts {
			writef("%s, ", ref(s))
		}
		writef("}")
		if p.ordinal {
			writef(", ordinal: true")
		}
		writef("},\n")
	}
	writef("}\n\n")

	writef("var setNames = [...]setName{\n")
	for _, l := range slices.Concat(t.locales, t.durations) {
		for i, name := range l.names {
			writef("{%s, %d},", ref(name), l.sets[i])
		}
		writef("\n")
	}
	writef("}\n\n")

	writef("var locales = [...]localeData{\n")
	first := 0
	for _, l := range t.locales {
		writef("{first: %d, n: %d, duration: %d", first, len(l.names), l.duration)
		if l.casing != 0 {
			writef(", casing: %#x", l.casing)
		}
		writef("}, // %s\n", l.tag)
		first += len(l.names)
	}
	writef("}\n\n")

	writef("var durations = [...]durationData{\n")
	for _, l := range t.durations {
		writef("{first: %d, n: %d}, // %s\n", first, len(l.names), l.tag)
		first += len(l.names)
	}
	writef("}\n\n")

	return writeLocaleIDs(writef, t)
}

// addRule adds r of the rule set s to o, with what it refers to.
func (o *out) addRule(r *rule, s *ruleSet, classes map[*ruleSet]int) error {
	or := outRule{text: r.text, info: index(&o.divisors, r.divisor())}
	if r.base > 0 {
		or.base = index(&o.bases, r.base)
	} else {
		or.base = index(&o.bases, 0)
	}
	after := len(r.subs)
	for i, sub := range r.subs {
		or.pos[i] = sub.pos
		if r.plural != nil && sub.pos > r.pluralStart {
			or.pos[i] -= r.pluralEnd - r.pluralStart
			after = min(after, i)
		}
	}
	if r.plural != nil {
		or.text = r.text[:r.pluralStart] + r.text[r.pluralEnd:]
		or.pos[2] = r.pluralStart
		or.info |= after << 6
		or.plural = slices.Index(o.plurals, *r.plural)
		if or.plural < 0 {
			or.plural = len(o.plurals)
			o.plurals = append(o.plurals, *r.plural)
			o.texts = append(o.texts, r.plural.texts[:]...)
		}
	}
	if len(or.text) > 255 {
		return fmt.Errorf("%w: rule text %q of %d bytes",
			errUnsupported, or.text, len(or.text))
	}
	o.texts = append(o.texts, or.text)
	for i, sub := range r.subs {
		lit, err := o.sub(sub, r, s, classes)
		if err != nil {
			return fmt.Errorf("rule set %s: %w", s.name, err)
		}
		or.subs[i] = slices.Index(o.subs, lit)
		if or.subs[i] < 0 {
			or.subs[i] = len(o.subs)
			o.subs = append(o.subs, lit)
		}
	}
	o.rules = append(o.rules, or)
	return nil
}

// sub returns the Go literal of the substitution sub of r in s.
func (o *out) sub(
	sub *sub, r *rule, s *ruleSet, classes map[*ruleSet]int,
) (string, error) {
	flags, ref := 0, 0
	switch {
	case sub.set == s:
		flags |= flagSelf
	case sub.set != nil:
		ref = classes[sub.set]
	default:
		p, err := parsePattern(sub.pattern)
		if err != nil {
			return "", err
		}
		flags |= flagPattern
		ref = slices.Index(o.patterns, p)
		if ref < 0 {
			ref = len(o.patterns)
			o.patterns = append(o.patterns, p)
		}
	}
	if sub.pred != nil {
		ref = slices.Index(s.rules, r) - slices.Index(s.rules, sub.pred)
		if ref <= 0 {
			return "", fmt.Errorf("%w: >>> in %q", errUnsupported, r.text)
		}
		flags |= flagPred
	}
	for _, f := range [...]struct {
		set  bool
		flag int
	}{{sub.byDigits, flagDigits}, {sub.spaces, flagSpaces}, {sub.zeros, flagZeros}} {
		if f.set {
			flags |= f.flag
		}
	}
	lit := fmt.Sprintf("kind: %s, flags: %d, ref: %d", kindNames[sub.kind], flags, ref)
	return lit, nil
}

// index returns the index of x in *table, adding it if missing.
func index(table *[]int64, x int64) int {
	if i := slices.Index(*table, x); i >= 0 {
		return i
	}
	*table = append(*table, x)
	return len(*table) - 1
}

// setCasing sets the casing of each locale of t to the bits of number-spellout
// in transforms, those of the locales whose transforms differ from those
// of their parents. As package spellout keeps them with the rules, it fails
// where a tag, such as an alias, would take other transforms than its rules.
func (t *tables) setCasing(transforms map[string]gen.ModelTransforms) error {
	bitsOf := func(tag string) (int, error) {
		k := nearest(locale.MustParse(tag), func(s string) bool {
			_, ok := transforms[s]
			return ok || s == "und"
		})
		return transforms[k].Bits("number-spellout")
	}
	for i := range t.locales {
		bits, err := bitsOf(t.locales[i].tag)
		if err != nil {
			return fmt.Errorf("%s: %w", t.locales[i].tag, err)
		}
		t.locales[i].casing = bits
	}
	ids := t.ids()
	tags := slices.Concat(
		slices.Collect(maps.Keys(ids)), slices.Collect(maps.Keys(transforms)))
	for _, tag := range tags {
		bits, err := bitsOf(tag)
		if err != nil {
			return fmt.Errorf("%s: %w", tag, err)
		}
		l := &t.locales[ids[nearest(locale.MustParse(tag), func(s string) bool {
			_, ok := ids[s]
			return ok
		})]]
		if bits != l.casing {
			return fmt.Errorf("%w: context transforms of %s, which takes the rules of %s",
				errUnsupported, tag, l.tag)
		}
	}
	return nil
}

// ids returns the index in t.locales of each locale and alias.
func (t *tables) ids() map[string]int {
	ids := make(map[string]int, len(t.locales)+len(t.aliases))
	for i, l := range t.locales {
		ids[l.tag] = i
	}
	maps.Copy(ids, t.aliases)
	return ids
}

// writeLocaleIDs writes the hash table of the locales and aliases.
// So that common tags take one lookup, it adds the locales with their likely region,
// such as en-US for en.
func writeLocaleIDs(writef func(string, ...any), t *tables) error {
	ids := make(map[string]int, len(t.locales))
	for i, l := range t.locales {
		ids[l.tag] = i
	}
	byID := maps.Clone(ids)
	maps.Copy(byID, t.aliases)
	for _, l := range t.locales {
		if tag, ok := gen.LikelyRegion(locale.MustParse(l.tag)); ok {
			if _, ok := byID[tag.String()]; !ok {
				byID[tag.String()] = ids[nearest(tag, func(s string) bool {
					_, ok := ids[s]
					return ok
				})]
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
