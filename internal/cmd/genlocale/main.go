package main

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/binary"
	"encoding/json"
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
)

// cldrFS holds the files of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/aliases.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/likelySubtags.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/parentLocales.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/languageMatching.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/territoryContainment.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/scriptMetadata.json
// https://github.com/unicode-org/cldr-json/tree/main/cldr-json/cldr-bcp47/bcp47
// https://github.com/unicode-org/cldr/tree/main/common/validity
//
//go:embed aliases.json likelySubtags.json parentLocales.json
//go:embed languageMatching.json territoryContainment.json scriptMetadata.json
//go:embed bcp47/*.json validity/*.xml
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current:
// it is 16.0.0 in CLDR 49, which is for Unicode 18.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelAliases struct {
	Supplemental struct {
		Version  ModelVersion `json:"version"`
		Metadata struct {
			Alias ModelAliasData `json:"alias"`
		} `json:"metadata"`
	} `json:"supplemental"`
}

// ModelAliasData holds the alias elements of supplementalMetadata.xml
// that the canonicalization of Unicode locale identifiers uses.
// It omits zoneAlias, whose types are time zone names such as America/Montreal.
type ModelAliasData struct {
	LanguageAlias    map[string]ModelAlias `json:"languageAlias"`
	ScriptAlias      map[string]ModelAlias `json:"scriptAlias"`
	TerritoryAlias   map[string]ModelAlias `json:"territoryAlias"`
	SubdivisionAlias map[string]ModelAlias `json:"subdivisionAlias"`
	VariantAlias     map[string]ModelAlias `json:"variantAlias"`
}

// ModelAlias holds the replacement of an alias type. A territory alias
// or a subdivision alias can have more than one, separated by spaces.
type ModelAlias struct {
	Replacement string `json:"_replacement"`
}

type ModelLikelySubtags struct {
	Supplemental struct {
		Version       ModelVersion      `json:"version"`
		LikelySubtags map[string]string `json:"likelySubtags"`
	} `json:"supplemental"`
}

type ModelParentLocales struct {
	Supplemental struct {
		Version       ModelVersion           `json:"version"`
		ParentLocales ModelParentLocalesData `json:"parentLocales"`
	} `json:"supplemental"`
}

// ModelParentLocalesData holds the parent locales of the main locale data,
// without those of components, such as collations.
type ModelParentLocalesData struct {
	// ParentLocale maps locales to their parents, such as en-IN to en-001.
	ParentLocale map[string]string `json:"parentLocale"`
	LocaleRules  struct {
		// ParentLocale maps rules to parents, such as nonlikelyScript to root.
		ParentLocale map[string]string `json:"parentLocale"`
	} `json:"_localeRules"`
}

// ModelScriptMetadata maps scripts, such as Latn, to their metadata.
// It has no version.
type ModelScriptMetadata struct {
	ScriptMetadata map[string]ModelScript `json:"scriptMetadata"`
}

// ModelScript holds the metadata of a script that genlocale uses.
type ModelScript struct {
	// RTL is YES for a script written from right to left, NO or UNKNOWN.
	RTL string `json:"rtl"`
}

// ModelBCP47 holds a file of cldr-bcp47, which maps the singleton of an extension,
// u or t, to its keys. The object of a key holds its attributes, such as _alias,
// and its values, such as buddhist.
type ModelBCP47 struct {
	Keyword map[string]map[string]json.RawMessage `json:"keyword"`
}

// ModelKey holds the attributes of a key that genlocale uses.
// The names of the attributes start with "_", and those of the values don't.
type ModelKey struct {
	// Alias holds names of the key in the old syntax, such as calendar for ca.
	Alias     string `json:"_alias"`
	Preferred string `json:"_preferred"`
	ValueType string `json:"_valueType"`
}

// ModelValue holds the attributes of a value of a key that genlocale uses.
type ModelValue struct {
	// Alias holds names of the value in the old syntax, separated by spaces,
	// such as imperial for uksystem.
	Alias string `json:"_alias"`
	// Preferred is the value that replaces a deprecated value.
	Preferred string `json:"_preferred"`
}

func main() {
	fOut := flag.String("out", "locale_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "locale", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the data in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	d, err := read(fsys)
	if err != nil {
		return err
	}
	t, err := build(d)
	if err != nil {
		return err
	}

	var buffer bytes.Buffer
	write(&buffer, pkgName, t)
	return gen.WriteSource(path, buffer.Bytes())
}

// data holds the files of CLDR that genlocale reads.
type data struct {
	aliases     ModelAliases
	likely      ModelLikelySubtags
	parents     ModelParentLocales
	matching    ModelLanguageMatching
	containment ModelTerritoryContainment
	scripts     ModelScriptMetadata
	bcp47       []ModelBCP47
	validity    []gen.ModelValidity
}

// read returns the files of CLDR in fsys.
// It fails if the JSON files come from different versions of CLDR.
func read(fsys fs.FS) (*data, error) {
	d := new(data)
	var err error
	if d.aliases, err = gen.ReadJSON[ModelAliases](fsys, "aliases.json"); err != nil {
		return nil, err
	}
	d.likely, err = gen.ReadJSON[ModelLikelySubtags](fsys, "likelySubtags.json")
	if err != nil {
		return nil, err
	}
	d.parents, err = gen.ReadJSON[ModelParentLocales](fsys, "parentLocales.json")
	if err != nil {
		return nil, err
	}
	d.matching, err = gen.ReadJSON[ModelLanguageMatching](fsys, "languageMatching.json")
	if err != nil {
		return nil, err
	}
	d.containment, err = gen.ReadJSON[ModelTerritoryContainment](
		fsys, "territoryContainment.json")
	if err != nil {
		return nil, err
	}
	d.scripts, err = gen.ReadJSON[ModelScriptMetadata](fsys, "scriptMetadata.json")
	if err != nil {
		return nil, err
	}
	if d.bcp47, err = readBCP47(fsys); err != nil {
		return nil, err
	}
	if d.validity, err = readValidity(fsys); err != nil {
		return nil, err
	}
	v := d.aliases.Supplemental.Version.CLDRVersion
	for _, f := range [...]struct{ name, version string }{
		{"likelySubtags.json", d.likely.Supplemental.Version.CLDRVersion},
		{"parentLocales.json", d.parents.Supplemental.Version.CLDRVersion},
		{"languageMatching.json", d.matching.Supplemental.Version.CLDRVersion},
		{"territoryContainment.json", d.containment.Supplemental.Version.CLDRVersion},
	} {
		if f.version != v {
			return nil, fmt.Errorf("aliases.json of CLDR %s, %s of CLDR %s",
				v, f.name, f.version)
		}
	}
	return d, nil
}

// readBCP47 returns the files of cldr-bcp47 in fsys, in the order of their names.
func readBCP47(fsys fs.FS) ([]ModelBCP47, error) {
	// The pattern is well-formed, so Glob doesn't fail.
	names, _ := fs.Glob(fsys, "bcp47/*.json")
	files := make([]ModelBCP47, len(names))
	for i, name := range names {
		file, err := gen.ReadJSON[ModelBCP47](fsys, name)
		if err != nil {
			return nil, err
		}
		files[i] = file
	}
	return files, nil
}

// readValidity returns the files of the folder validity in fsys,
// in the order of their names.
func readValidity(fsys fs.FS) ([]gen.ModelValidity, error) {
	// The pattern is well-formed, so Glob doesn't fail.
	names, _ := fs.Glob(fsys, "validity/*.xml")
	files := make([]gen.ModelValidity, len(names))
	for i, name := range names {
		var err error
		if files[i], err = gen.ReadXML[gen.ModelValidity](fsys, name); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// tables holds the data of locale_gen.go.
type tables struct {
	cldrVersion string
	// legacyAliases maps BCP 47 language tags, which aren't Unicode language
	// identifiers, to their replacements, such as i-klingon to tlh.
	legacyAliases map[string]string
	// rules holds the alias rules in the order of Annex C of TR35.
	rules []rule
	// likely holds the likely subtags.
	likely []likelySubtags
	// uValueAliases and tValueAliases map a key and an alias or a deprecated value,
	// joined by "-", such as ms-imperial, to the canonical value, such as uksystem.
	uValueAliases, tValueAliases map[string]string
	// subdivisionAliases maps a subdivision alias to the canonical value
	// of the keys rg and sd, such as fi01 to axzzzz.
	subdivisionAliases map[string]string
	codes              *validCodes
	// keys maps each key of the u and t extensions to its values.
	keys map[string]keyValues
	// parentLocales holds the locales with a parent, sorted.
	parentLocales []parentLocale
	// matching holds the tables of the language matching.
	matching *matchTables
	// containment holds the tables of RegionContains and Subregions.
	containment *territoryContainment
	// rightToLeft holds the scripts written from right to left, sorted.
	rightToLeft []string
}

func build(d *data) (*tables, error) {
	t := &tables{cldrVersion: d.aliases.Supplemental.Version.CLDRVersion}
	var err error
	aliases := &d.aliases.Supplemental.Metadata.Alias
	if t.legacyAliases, t.rules, err = buildRules(aliases); err != nil {
		return nil, err
	}
	t.likely, err = buildLikelySubtags(
		d.likely.Supplemental.LikelySubtags, aliases.LanguageAlias)
	if err != nil {
		return nil, err
	}
	t.parentLocales, err = buildParentLocales(
		&d.parents.Supplemental.ParentLocales, likelyScripts(t.likely))
	if err != nil {
		return nil, err
	}
	keys, err := decodeKeys(d.bcp47)
	if err != nil {
		return nil, err
	}
	if t.uValueAliases, t.tValueAliases, err = buildValueAliases(keys); err != nil {
		return nil, err
	}
	t.subdivisionAliases, err = buildSubdivisionAliases(aliases.SubdivisionAlias)
	if err != nil {
		return nil, err
	}
	if t.codes, err = buildValidity(d.validity); err != nil {
		return nil, err
	}
	if t.keys, err = buildKeys(keys); err != nil {
		return nil, err
	}
	groups := d.containment.Supplemental.TerritoryContainment
	containment, err := buildContainment(groups)
	if err != nil {
		return nil, err
	}
	if t.containment, err = buildTerritoryContainment(groups); err != nil {
		return nil, err
	}
	t.matching, err = buildMatching(
		&d.matching.Supplemental.LanguageMatching.Written, containment)
	if err != nil {
		return nil, err
	}
	t.rightToLeft, err = buildRightToLeft(
		d.scripts.ScriptMetadata, t.codes.regularScripts)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// languageID holds the subtags of a Unicode language identifier in canonical case,
// as in package locale. Its language is "" for und. Its variants are sorted.
type languageID struct {
	language, script, region string
	variants                 []string
}

// parseLanguageID parses s, a Unicode language identifier that starts with
// a language subtag, with "-" or "_" between subtags, and reports whether
// it is well-formed. Annex C of TR35 calls a well-formed identifier valid.
func parseLanguageID(s string) (languageID, bool) {
	var id languageID
	subtags := strings.Split(strings.ToLower(strings.ReplaceAll(s, "_", "-")), "-")
	language := subtags[0]
	if n := len(language); !isAlpha(language) || n < 2 || n == 4 || n > 8 {
		return id, false
	}
	if language != "und" {
		id.language = language
	}
	subtags = subtags[1:]
	if len(subtags) > 0 && len(subtags[0]) == 4 && isAlpha(subtags[0]) {
		id.script = strings.ToUpper(subtags[0][:1]) + subtags[0][1:]
		subtags = subtags[1:]
	}
	if len(subtags) > 0 && (len(subtags[0]) == 2 && isAlpha(subtags[0]) ||
		len(subtags[0]) == 3 && isDigit(subtags[0])) {
		id.region = strings.ToUpper(subtags[0])
		subtags = subtags[1:]
	}
	for _, v := range subtags {
		if !isAlphanum(v) || len(v) < 4 || len(v) > 8 || len(v) == 4 && !isDigit(v[:1]) ||
			slices.Contains(id.variants, v) {
			return id, false
		}
		id.variants = append(id.variants, v)
	}
	slices.Sort(id.variants)
	return id, true
}

// size returns the number of subtags of id, without und.
func (id languageID) size() int {
	n := len(id.variants)
	for _, s := range [...]string{id.language, id.script, id.region} {
		if s != "" {
			n++
		}
	}
	return n
}

// fields returns the subtags of id in the order language, script, region and variants,
// with nil for an empty field.
func (id languageID) fields() [4][]string {
	var f [4][]string
	for i, s := range [...]string{id.language, id.script, id.region} {
		if s != "" {
			f[i] = []string{s}
		}
	}
	f[3] = id.variants
	return f
}

// literal returns the Go literal of id for package locale.
func (id languageID) literal() string {
	var fields []string
	for _, f := range [...]struct{ name, value string }{
		{"language", id.language},
		{"script", id.script},
		{"region", id.region},
		{"variants", strings.Join(id.variants, "-")},
	} {
		if f.value != "" {
			fields = append(fields, fmt.Sprintf("%s: %q", f.name, f.value))
		}
	}
	return "languageID{" + strings.Join(fields, ", ") + "}"
}

// String returns id as a tag, such as sr-Latn-RS or und.
func (id languageID) String() string {
	subtags := []string{cmp.Or(id.language, "und")}
	for _, s := range [...]string{id.script, id.region} {
		if s != "" {
			subtags = append(subtags, s)
		}
	}
	return strings.Join(append(subtags, id.variants...), "-")
}

// rule is an alias rule of Annex C of TR35.
type rule struct {
	from, to languageID
	// regions holds the replacement regions of a territory alias that has more than one.
	regions []string
}

// compareRules orders the rules according to the section Preprocessing of Annex C:
// first the rules whose types have more subtags, then those with subtags
// in earlier fields, in the order language, script, region and variants,
// and then by the subtags of the fields in this order.
func compareRules(a, b rule) int {
	if c := cmp.Compare(b.from.size(), a.from.size()); c != 0 {
		return c
	}
	fa, fb := a.from.fields(), b.from.fields()
	for i := range fa {
		if ea, eb := len(fa[i]) == 0, len(fb[i]) == 0; ea != eb {
			if eb {
				return -1
			}
			return 1
		}
	}
	for i := range fa {
		if c := slices.Compare(fa[i], fb[i]); c != 0 {
			return c
		}
	}
	return 0
}

// buildRules returns the legacy aliases and the alias rules of data
// according to the section Preprocessing of Annex C of TR35.
// It fails on data that Annex C doesn't specify.
func buildRules(data *ModelAliasData) (map[string]string, []rule, error) {
	legacy := make(map[string]string)
	var rules []rule
	add := func(element, prefix string, aliases map[string]ModelAlias) error {
		for _, k := range slices.Sorted(maps.Keys(aliases)) {
			replacements := strings.Fields(aliases[k].Replacement)
			if len(replacements) == 0 {
				return fmt.Errorf("%s %q without replacement", element, k)
			}
			from, ok := parseLanguageID(prefix + k)
			if !ok {
				if element != "languageAlias" {
					// Annex C discards rules whose types are invalid,
					// such as the territory alias AAA, overlong for AA.
					continue
				}
				if len(replacements) > 1 {
					return fmt.Errorf("legacy %s %q with replacements %q",
						element, k, aliases[k].Replacement)
				}
				if !isLocaleID(replacements[0]) {
					return fmt.Errorf("legacy %s %q with ill-formed replacement %q",
						element, k, replacements[0])
				}
				alias := strings.ToLower(strings.ReplaceAll(k, "_", "-"))
				legacy[alias] = strings.ReplaceAll(replacements[0], "_", "-")
				continue
			}
			if from.size() == 0 {
				return fmt.Errorf("%s %q without subtags", element, k)
			}
			r := rule{from: from}
			for i, replacement := range replacements {
				to, ok := parseLanguageID(prefix + replacement)
				if !ok {
					return fmt.Errorf("%s %q with ill-formed replacement %q",
						element, k, replacement)
				}
				if i == 0 {
					r.to = to
				}
				if len(replacements) > 1 {
					if element != "territoryAlias" || to.size() != 1 || to.region == "" {
						return fmt.Errorf("%s %q with replacements %q",
							element, k, aliases[k].Replacement)
					}
					r.regions = append(r.regions, to.region)
				}
			}
			rules = append(rules, r)
		}
		return nil
	}
	for _, e := range [...]struct {
		element, prefix string
		aliases         map[string]ModelAlias
	}{
		{"languageAlias", "", data.LanguageAlias},
		{"scriptAlias", "und-", data.ScriptAlias},
		{"territoryAlias", "und-", data.TerritoryAlias},
		{"variantAlias", "und-", data.VariantAlias},
	} {
		if err := add(e.element, e.prefix, e.aliases); err != nil {
			return nil, nil, err
		}
	}
	slices.SortStableFunc(rules, compareRules)
	for i := 1; i < len(rules); i++ {
		if compareRules(rules[i-1], rules[i]) == 0 {
			return nil, nil, fmt.Errorf("rules of type %s and %s",
				rules[i-1].from.literal(), rules[i].from.literal())
		}
	}
	return legacy, rules, nil
}

// legacyShapes returns the bits that the shape of package locale returns
// for the subtags of the aliases: one for their number and the length
// of the second, each up to 7.
func legacyShapes(aliases map[string]string) uint64 {
	var shapes uint64
	for alias := range aliases {
		subtags := strings.Split(alias, "-")
		second := 0
		if len(subtags) > 1 {
			second = min(len(subtags[1]), 7)
		}
		shapes |= 1 << (min(len(subtags), 7)<<3 | second)
	}
	return shapes
}

// isLocaleID reports whether s is a well-formed Unicode language identifier,
// optionally followed by private use subtags, such as en-x-i-default.
func isLocaleID(s string) bool {
	s = strings.ReplaceAll(s, "_", "-")
	id, private, hasPrivate := strings.Cut(s, "-x-")
	if _, ok := parseLanguageID(id); !ok {
		return false
	}
	if hasPrivate {
		for p := range strings.SplitSeq(private, "-") {
			if !isAlphanum(p) || len(p) > 8 {
				return false
			}
		}
	}
	return true
}

// likelySubtags is a language identifier without variants and its likely subtags,
// such as und-TW (an undetermined language in Taiwan)
// and zh-Hant-TW (Traditional Chinese in Taiwan).
type likelySubtags struct{ from, to languageID }

// buildLikelySubtags returns the likely subtags of data, without those of languages
// that languageAliases replaces, such as iw. It fails on an ill-formed identifier,
// variants, likely subtags without a script or region and likely subtags
// with another language.
func buildLikelySubtags(
	data map[string]string, languageAliases map[string]ModelAlias,
) ([]likelySubtags, error) {
	var likely []likelySubtags
	for _, k := range slices.Sorted(maps.Keys(data)) {
		from, ok := parseLanguageID(k)
		if !ok || len(from.variants) > 0 {
			return nil, fmt.Errorf("likely subtags of %q", k)
		}
		if _, ok := languageAliases[from.language]; ok {
			continue
		}
		// The language of a few, such as
		// und-Cpmn-CY (undeciphered Cypro-Minoan in Cyprus), is und.
		to, ok := parseLanguageID(data[k])
		if !ok || len(to.variants) > 0 || to.script == "" || to.region == "" ||
			from.language != "" && to.language != from.language {
			return nil, fmt.Errorf("likely subtags %q of %q", data[k], k)
		}
		likely = append(likely, likelySubtags{from, to})
	}
	return likely, nil
}

// likelyScripts returns the likely scripts of the languages in likely.
func likelyScripts(likely []likelySubtags) map[string]string {
	scripts := make(map[string]string)
	for _, l := range likely {
		if l.from.language != "" && l.from.size() == 1 {
			scripts[l.from.language] = l.to.script
		}
	}
	return scripts
}

// parentLocale is a locale and its parent, such as en-IN and en-001.
type parentLocale struct{ locale, parent languageID }

// buildParentLocales returns the locales with a parent in data, sorted.
// It fails on an ill-formed or repeated locale, an ill-formed parent,
// a parent of the root locale, rules other than nonlikelyScript
// and parents in a cycle. The rule needs scripts, the likely scripts.
func buildParentLocales(
	data *ModelParentLocalesData, scripts map[string]string,
) ([]parentLocale, error) {
	rules := data.LocaleRules.ParentLocale
	if !maps.Equal(rules, map[string]string{"nonlikelyScript": "root"}) {
		return nil, fmt.Errorf("parent locale rules %v", rules)
	}
	var locales []parentLocale
	parents := make(map[string]languageID)
	for _, k := range slices.Sorted(maps.Keys(data.ParentLocale)) {
		id, ok := parseLanguageID(k)
		if !ok || id.size() == 0 {
			return nil, fmt.Errorf("parent locale of %q", k)
		}
		if _, ok := packID(id); !ok {
			return nil, fmt.Errorf("parent locale of %s, which doesn't pack", id)
		}
		if _, ok := parents[id.String()]; ok {
			return nil, fmt.Errorf("two parent locales of %s", id)
		}
		v := data.ParentLocale[k]
		// cldr-json writes the root locale as und.
		parent, ok := parseLanguageID(v)
		if !ok {
			return nil, fmt.Errorf("parent locale %q of %q", v, k)
		}
		parents[id.String()] = parent
		locales = append(locales, parentLocale{id, parent})
	}
	for _, l := range locales {
		seen := make(map[string]bool)
		for id := l.locale; id.size() > 0; id = parentOf(id, parents, scripts) {
			if seen[id.String()] {
				return nil, fmt.Errorf("parent locales of %s in a cycle", l.locale)
			}
			seen[id.String()] = true
		}
	}
	slices.SortFunc(locales, func(a, b parentLocale) int {
		return strings.Compare(a.locale.String(), b.locale.String())
	})
	return locales, nil
}

// writeRuleIndex writes rulesBySubtag, the positions of the rules
// by the subtag of their first nonempty field, in the order language, script,
// region and variants. A rule can match only identifiers with that subtag.
func writeRuleIndex(writef func(string, ...any), rules []rule) error {
	var fields [4]map[string][]int
	for i, r := range rules {
		f, subtag := 0, r.from.language
		switch {
		case r.from.language != "":
		case r.from.script != "":
			f, subtag = 1, r.from.script
		case r.from.region != "":
			f, subtag = 2, r.from.region
		default:
			f, subtag = 3, r.from.variants[0]
		}
		if fields[f] == nil {
			fields[f] = make(map[string][]int)
		}
		fields[f][subtag] = append(fields[f][subtag], i)
	}
	if len(rules) > 1<<16 {
		return errors.New("too many alias rules")
	}
	writef("\n// rulesBySubtag holds the positions in aliasRules of the rules " +
		"by the subtag\n// of their first nonempty field.\n")
	writef("var rulesBySubtag = ruleIndex{\n")
	var tables [4]phash.Table
	for f, name := range [...]string{"language", "script", "region", "variant"} {
		table, err := phash.New(slices.Collect(maps.Keys(fields[f])))
		if err != nil {
			return fmt.Errorf("%s rules: %w", name, err)
		}
		tables[f] = table
		var starts, positions []string
		var pairs [26*26/64 + 1]uint64
		for i := range table.Len() {
			starts = append(starts, strconv.Itoa(len(positions)))
			for _, p := range fields[f][table.Key(i)] {
				positions = append(positions, strconv.Itoa(p))
			}
			if word, bit, ok := pairBit(table.Key(i)); ok {
				pairs[word] |= bit
			}
		}
		starts = append(starts, strconv.Itoa(len(positions)))
		writef("%s: subtagIndex{\nsubtags: %#v,\n", name, table)
		writef("starts: []uint16{%s},\n", strings.Join(starts, ", "))
		writef("positions: []uint16{%s},\n", strings.Join(positions, ", "))
		writef("pairs: [...]uint64{")
		for _, w := range pairs {
			writef("%#x, ", w)
		}
		writef("},\n},\n")
	}
	writef("}\n")

	for f, name := range [...]string{0: "rulesByLanguage", 2: "rulesByRegion"} {
		if name == "" {
			continue
		}
		var subtags []string
		for i := range tables[f].Len() {
			subtags = append(subtags, tables[f].Key(i))
		}
		keys := codeSlots(subtags, 3)
		byRank := make([]int, len(keys))
		for i, k := range keys {
			byRank[rank(keys, k)] = i
		}
		if f == 0 {
			writef("\n// rulesByLanguage and rulesByRegion find the languages " +
				"and the regions\n// of rulesBySubtag by their slots.\n")
		}
		writef("var %s = slotRules{\nkeys: %s,\nindexes: []uint16{",
			name, slotIndex(keys))
		for i, index := range byRank {
			if i%16 == 0 {
				writef("\n")
			}
			writef("%d, ", index)
		}
		writef("\n},\n}\n")
	}
	writef("\n// rulesByScript holds the scripts of rulesBySubtag " +
		"at their indexes, packed.\n")
	writef("var rulesByScript = [...]lsr{")
	for i := range tables[1].Len() {
		writef("%#x, ", packLSR("", tables[1].Key(i), ""))
	}
	writef("}\n")
	return nil
}

// pairBit returns the word and the bit of subtag in a bitmap of the subtags
// of two letters, ignoring case, as package locale does, and reports whether
// subtag has two letters.
func pairBit(subtag string) (int, uint64, bool) {
	if len(subtag) != 2 {
		return 0, 0, false
	}
	a, b := (subtag[0]|0x20)-'a', (subtag[1]|0x20)-'a'
	if a >= 26 || b >= 26 {
		return 0, 0, false
	}
	i := int(a)*26 + int(b)
	return i / 64, 1 << (i % 64), true
}

// packID returns the subtags of id as package locale packs them,
// and reports whether they pack: in 5 bits per character, if id has no variants
// and a language of at most 3 letters.
func packID(id languageID) (uint64, bool) {
	if len(id.language) > 3 || len(id.variants) > 0 {
		return 0, false
	}
	return packLSR(id.language, id.script, id.region), true
}

// packSlots appends s to k in n slots of 5 bits, as package locale does.
func packSlots(k uint64, s string, n int) uint64 {
	for i := range n {
		k <<= 5
		if i < len(s) {
			k |= uint64(s[i] & 31)
		}
	}
	return k
}

// parentOf returns the parent of id, which isn't the root locale, as Tag.Parent does.
// parents is keyed by the strings of locales.
func parentOf(
	id languageID, parents map[string]languageID, scripts map[string]string,
) languageID {
	if p, ok := parents[id.String()]; ok {
		return p
	}
	switch {
	case len(id.variants) > 0:
		id.variants = id.variants[:len(id.variants)-1]
	case id.region != "":
		id.region = ""
	case id.script != "" && scripts[id.language] != id.script:
		return languageID{}
	case id.script != "":
		id.script = ""
	default:
		id.language = ""
	}
	return id
}

// bcp47Key holds a key of the u or t extension in the bcp47 data,
// with the attributes of ModelKey. TR35 calls the names of its values type names.
type bcp47Key struct {
	singleton, name string
	ModelKey
	// types maps the type names of the key, as in the data, to their attributes.
	types map[string]ModelValue
}

// decodeKeys returns the keys of the u and t extensions in files, in the order of
// the files, the extensions and the keys. It fails on an extension other than u and t,
// on an ill-formed key, on a key in two files and on a key that decodeKey fails on.
func decodeKeys(files []ModelBCP47) ([]bcp47Key, error) {
	var keys []bcp47Key
	seen := make(map[string]bool)
	for _, file := range files {
		for _, singleton := range slices.Sorted(maps.Keys(file.Keyword)) {
			isKey := keySyntax(singleton)
			if isKey == nil {
				return nil, fmt.Errorf("extension %q", singleton)
			}
			fileKeys := file.Keyword[singleton]
			for _, name := range slices.Sorted(maps.Keys(fileKeys)) {
				if !isKey(name) {
					return nil, fmt.Errorf("%s extension key %q", singleton, name)
				}
				if seen[name] {
					return nil, fmt.Errorf("%s extension key %q in two files",
						singleton, name)
				}
				seen[name] = true
				k, err := decodeKey(fileKeys[name])
				if err != nil {
					return nil, fmt.Errorf("%s extension key %q: %w",
						singleton, name, err)
				}
				k.singleton, k.name = singleton, name
				keys = append(keys, k)
			}
		}
	}
	return keys, nil
}

// decodeKey decodes data, the object of a key, which holds the attributes of the key,
// whose names start with "_", and its type names. It fails on an object
// with an attribute or a type name of the wrong type.
func decodeKey(data json.RawMessage) (bcp47Key, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return bcp47Key{}, err
	}
	k := bcp47Key{types: make(map[string]ModelValue)}
	if err := json.Unmarshal(data, &k.ModelKey); err != nil {
		return bcp47Key{}, err
	}
	for name, raw := range entries {
		if strings.HasPrefix(name, "_") {
			continue
		}
		var v ModelValue
		if err := json.Unmarshal(raw, &v); err != nil {
			return bcp47Key{}, fmt.Errorf("value %q: %w", name, err)
		}
		k.types[name] = v
	}
	return k, nil
}

// buildValueAliases returns the replacements of the values of keys
// of the u and t extensions. It maps a key and an alias of a value, joined by "-",
// to the value, and a key and a deprecated value to its preferred value,
// which TR35 calls its new canonical form, following chains of replacements.
// buildValueAliases ignores aliases that aren't well-formed values,
// such as gregorian, which has more than 8 letters. It fails on a key
// with an alias that is a well-formed key, or with a preferred key:
// Annex C of TR35 replaces such a key, but package locale replaces only values.
func buildValueAliases(keys []bcp47Key) (u, t map[string]string, err error) {
	u, t = make(map[string]string), make(map[string]string)
	for _, k := range keys {
		aliases := u
		if k.singleton == "t" {
			aliases = t
		}
		if err := addValueAliases(aliases, k); err != nil {
			return nil, nil, fmt.Errorf("%s extension key %q: %w",
				k.singleton, k.name, err)
		}
	}
	for _, aliases := range [...]map[string]string{u, t} {
		for k, v := range aliases {
			key, _, _ := strings.Cut(k, "-")
			// The value that replaces an alias or a deprecated value
			// may be deprecated in turn.
			for range len(aliases) {
				next, ok := aliases[key+"-"+v]
				if !ok {
					break
				}
				v = next
			}
			if _, ok := aliases[key+"-"+v]; ok {
				return nil, nil, fmt.Errorf("replacements of %q in a cycle", k)
			}
			aliases[k] = v
		}
	}
	return u, t, nil
}

// keySyntax returns the function that reports whether a string is a well-formed key
// of the extension singleton, u or t, or nil for another singleton.
func keySyntax(singleton string) func(string) bool {
	switch singleton {
	case "u":
		return func(s string) bool {
			return len(s) == 2 && isAlphanum(s[:1]) && isAlpha(s[1:])
		}
	case "t":
		return func(s string) bool {
			return len(s) == 2 && isAlpha(s[:1]) && isDigit(s[1:])
		}
	}
	return nil
}

// addValueAliases adds the replacements of the values of k to aliases:
// each alias of a value maps to the value, and each deprecated value
// with a preferred value maps to that.
func addValueAliases(aliases map[string]string, k bcp47Key) error {
	if k.Preferred != "" {
		return fmt.Errorf("preferred key %q", k.Preferred)
	}
	isKey := keySyntax(k.singleton)
	for a := range strings.FieldsSeq(k.Alias) {
		if isKey(strings.ToLower(a)) {
			return fmt.Errorf("key alias %q", a)
		}
	}
	values := make(map[string]ModelValue, len(k.types))
	for name, v := range k.types {
		values[strings.ToLower(name)] = v
	}
	for _, name := range slices.Sorted(maps.Keys(values)) {
		v := values[name]
		if v.Preferred == "" && v.Alias == "" {
			continue
		}
		if k.ValueType == "multiple" {
			// The value is a list of values, which Annex C doesn't specify.
			return fmt.Errorf("alias of value %q of multiple values", name)
		}
		if v.Preferred != "" {
			p := strings.ToLower(v.Preferred)
			if _, ok := values[p]; !ok {
				return fmt.Errorf("value %q with preferred value %q of no value", name, p)
			}
			aliases[k.name+"-"+name] = p
		}
		for a := range strings.FieldsSeq(strings.ToLower(v.Alias)) {
			if !isValue(a) {
				continue
			}
			if _, ok := values[a]; ok {
				// A value that is an alias of another, such as islamic-civil
				// of the deprecated islamicc, remains.
				continue
			}
			if r, ok := aliases[k.name+"-"+a]; ok && r != name {
				return fmt.Errorf("alias %q of values %q and %q", a, r, name)
			}
			aliases[k.name+"-"+a] = name
		}
	}
	return nil
}

// isValue reports whether s is a well-formed value of a key:
// subtags of 3 to 8 letters or digits, separated by "-".
func isValue(s string) bool {
	for subtag := range strings.SplitSeq(s, "-") {
		if !isAlphanum(subtag) || len(subtag) < 3 || len(subtag) > 8 {
			return false
		}
	}
	return true
}

// buildSubdivisionAliases returns the canonical values of the keys rg and sd
// for the subdivision aliases. A subdivision with more than one replacement
// gets the first, as in ICU, because TR35 doesn't specify which one.
// A region gets the suffix zzzz according to Annex C of TR35, as in fi01 to axzzzz.
func buildSubdivisionAliases(aliases map[string]ModelAlias) (map[string]string, error) {
	values := make(map[string]string)
	for _, k := range slices.Sorted(maps.Keys(aliases)) {
		replacements := strings.Fields(aliases[k].Replacement)
		if !isSubdivision(strings.ToLower(k)) || len(replacements) == 0 {
			return nil, fmt.Errorf("subdivision alias %q with replacement %q",
				k, aliases[k].Replacement)
		}
		r := strings.ToLower(replacements[0])
		switch {
		case len(r) == 2 && isAlpha(r):
			r += "zzzz"
		case !isSubdivision(r):
			return nil, fmt.Errorf("subdivision alias %q with replacement %q",
				k, aliases[k].Replacement)
		}
		values[strings.ToLower(k)] = r
	}
	return values, nil
}

// isSubdivision reports whether s, in lowercase, is a well-formed
// unicode_subdivision_id of a region of 2 letters, such as fi01:
// the region and a unicode_subdivision_suffix of 1 to 4 letters or digits.
func isSubdivision(s string) bool {
	return len(s) >= 3 && len(s) <= 6 && isAlpha(s[:2]) && isAlphanum(s[2:])
}

// validCodes holds the codes of the validity data in lowercase, sorted.
type validCodes struct {
	// languages, scripts, regions and variants hold the codes of every status,
	// which TR35 counts as valid subtags of a Unicode language identifier.
	languages, scripts, regions, variants []string
	// regularScripts holds the scripts with the status regular.
	regularScripts []string
	// subdivisions holds the regular subdivisions, unknownSubdivisions those
	// with the status unknown, such as uszzzz, and otherSubdivisions those
	// with another status, such as deprecated. TR35 counts the regular and unknown
	// subdivisions as values of the key rg, and those that aren't unknown
	// as values of the key sd.
	subdivisions, unknownSubdivisions, otherSubdivisions []string
}

// statuses holds the values of idStatus that TR35 defines.
var statuses = []string{
	"regular", "special", "unknown", "macroregion",
	"deprecated", "private_use", "reserved",
}

// buildValidity returns the codes of files. It fails on a type other than
// language, script, region, variant and subdivision, on a status that TR35
// doesn't define, on an ill-formed code, on a code with two statuses
// and on a type without codes.
func buildValidity(files []gen.ModelValidity) (*validCodes, error) {
	v := new(validCodes)
	types := map[string]struct {
		wellFormed func(string) bool
		codes      *[]string
	}{
		"language": {func(s string) bool {
			n := len(s)
			return isAlpha(s) && (n >= 2 && n <= 3 || n >= 5 && n <= 8)
		}, &v.languages},
		"script": {func(s string) bool { return isAlpha(s) && len(s) == 4 }, &v.scripts},
		"region": {func(s string) bool {
			return isAlpha(s) && len(s) == 2 || isDigit(s) && len(s) == 3
		}, &v.regions},
		"variant": {func(s string) bool {
			n := len(s)
			return isAlphanum(s) && (n >= 5 && n <= 8 || n == 4 && isDigit(s[:1]))
		}, &v.variants},
		"subdivision": {isSubdivision, &v.subdivisions},
	}
	seen := make(map[string]bool)
	for _, file := range files {
		for _, id := range file.IDs {
			t, ok := types[id.Type]
			if !ok {
				return nil, fmt.Errorf("validity of type %q", id.Type)
			}
			if !slices.Contains(statuses, id.IDStatus) {
				return nil, fmt.Errorf("%s codes with status %q", id.Type, id.IDStatus)
			}
			codes := t.codes
			if id.Type == "subdivision" {
				switch id.IDStatus {
				case "regular":
				case "unknown":
					codes = &v.unknownSubdivisions
				default:
					codes = &v.otherSubdivisions
				}
			}
			for r := range strings.FieldsSeq(id.Codes) {
				expanded, err := gen.ExpandRange(r)
				if err != nil {
					return nil, fmt.Errorf("%s codes: %w", id.Type, err)
				}
				for _, c := range expanded {
					c = strings.ToLower(c)
					if !t.wellFormed(c) {
						return nil, fmt.Errorf("ill-formed %s %q", id.Type, c)
					}
					if seen[id.Type+"-"+c] {
						return nil, fmt.Errorf("%s %q with two statuses", id.Type, c)
					}
					seen[id.Type+"-"+c] = true
					*codes = append(*codes, c)
					if id.Type == "script" && id.IDStatus == "regular" {
						v.regularScripts = append(v.regularScripts, c)
					}
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(types)) {
		if len(*types[name].codes) == 0 {
			return nil, fmt.Errorf("no %s codes", name)
		}
	}
	for _, codes := range [...][]string{
		v.languages, v.scripts, v.regions, v.variants, v.regularScripts,
		v.subdivisions, v.unknownSubdivisions, v.otherSubdivisions,
	} {
		slices.Sort(codes)
	}
	return v, nil
}

// scriptVariants maps the regular scripts that scriptMetadata.json lacks to scripts
// written in the same direction, such as Aran (Arabic in Nastaliq style) to Arab.
// ICU 79 counts Aran and the Syriac variants Syre, Syrj and Syrn as left-to-right.
var scriptVariants = map[string]string{
	"Aran": "Arab", "Cyrs": "Cyrl", "Hntl": "Hant", "Hrkt": "Kana", "Latf": "Latn",
	"Latg": "Latn", "Syre": "Syrc", "Syrj": "Syrc", "Syrn": "Syrc",
}

// buildRightToLeft returns the scripts that metadata marks as right-to-left
// and their variants in scriptVariants, sorted. regular holds the regular scripts
// in lowercase. It fails on an ill-formed script, a direction other than YES, NO
// and UNKNOWN, and a regular script that neither metadata nor scriptVariants holds.
func buildRightToLeft(
	metadata map[string]ModelScript, regular []string,
) ([]string, error) {
	rtl := func(script string) (bool, error) {
		m, ok := metadata[script]
		switch {
		case !ok:
			return false, fmt.Errorf("script %s without metadata", script)
		case len(script) != 4 || !isAlpha(strings.ToLower(script)):
			return false, fmt.Errorf("ill-formed script %q", script)
		case m.RTL == "YES":
			return true, nil
		case m.RTL == "NO", m.RTL == "UNKNOWN":
			return false, nil
		}
		return false, fmt.Errorf("script %s with rtl %q", script, m.RTL)
	}
	var scripts []string
	for _, s := range slices.Sorted(maps.Keys(metadata)) {
		ok, err := rtl(s)
		if err != nil {
			return nil, err
		}
		if ok {
			scripts = append(scripts, s)
		}
	}
	for _, s := range regular {
		s = strings.ToUpper(s[:1]) + s[1:]
		if _, ok := metadata[s]; ok {
			continue
		}
		ok, err := rtl(cmp.Or(scriptVariants[s], s))
		if err != nil {
			return nil, err
		}
		if ok {
			scripts = append(scripts, s)
		}
	}
	slices.Sort(scripts)
	return scripts, nil
}

// keyValues holds the values of a key of the u or t extension.
type keyValues struct {
	// valueType is single, incremental, multiple or any.
	valueType string
	// values holds the literal type names, sorted, such as buddhist and islamic-civil.
	values []string
	// indirect holds the indirect type names, sorted, such as REORDER_CODE.
	indirect []string
}

// valueTypes maps the value types of TR35 to the constants of package locale.
var valueTypes = map[string]string{
	"single":      "valueSingle",
	"incremental": "valueIncremental",
	"multiple":    "valueMultiple",
	"any":         "valueAny",
}

// indirectTypes maps the indirect type names of TR35 to the constants
// of package locale, which validates the values that they stand for.
var indirectTypes = map[string]string{
	"CODEPOINTS":       "codepoints",
	"PRIVATE_USE":      "privateUse",
	"REORDER_CODE":     "reorderCode",
	"RG_KEY_VALUE":     "rgKeyValue",
	"SCRIPT_CODE":      "scriptCode",
	"SUBDIVISION_CODE": "subdivisionCode",
}

// buildKeys returns the values of keys. It fails on a key that buildKey fails on.
func buildKeys(keys []bcp47Key) (map[string]keyValues, error) {
	values := make(map[string]keyValues, len(keys))
	for _, k := range keys {
		v, err := buildKey(k)
		if err != nil {
			return nil, fmt.Errorf("%s extension key %q: %w", k.singleton, k.name, err)
		}
		values[k.name] = v
	}
	return values, nil
}

// buildKey returns the values of k. It fails on a value type or indirect type name
// that TR35 doesn't define, on an ill-formed literal type name
// and on a key without type names.
func buildKey(k bcp47Key) (keyValues, error) {
	// TR35 makes single the default.
	v := keyValues{valueType: cmp.Or(k.ValueType, "single")}
	if _, ok := valueTypes[v.valueType]; !ok {
		return keyValues{}, fmt.Errorf("value type %q", v.valueType)
	}
	for name := range k.types {
		if strings.ToUpper(name) == name {
			if _, ok := indirectTypes[name]; !ok {
				return keyValues{}, fmt.Errorf("indirect type name %q", name)
			}
			v.indirect = append(v.indirect, name)
			continue
		}
		name = strings.ToLower(name)
		if !isValue(name) {
			return keyValues{}, fmt.Errorf("ill-formed type name %q", name)
		}
		v.values = append(v.values, name)
	}
	if len(v.values) == 0 && len(v.indirect) == 0 {
		return keyValues{}, errors.New("no type names")
	}
	slices.Sort(v.values)
	v.values = slices.Compact(v.values)
	slices.Sort(v.indirect)
	return v, nil
}

func isAlpha(s string) bool {
	for i := range len(s) {
		if s[i] < 'a' || 'z' < s[i] {
			return false
		}
	}
	return s != ""
}

func isDigit(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || '9' < s[i] {
			return false
		}
	}
	return s != ""
}

func isAlphanum(s string) bool {
	for i := range len(s) {
		if (s[i] < 'a' || 'z' < s[i]) && (s[i] < '0' || '9' < s[i]) {
			return false
		}
	}
	return s != ""
}

func write(b *bytes.Buffer, pkgName string, t *tables) {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genlocale. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", t.cldrVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n")

	// The rules and the alias tables hold their subtags as substrings of one string,
	// as string headers would take most of their size.
	var aliasSubtags strings.Builder
	ref := func(s string) string {
		if s == "" {
			return "0"
		}
		i := strings.Index(aliasSubtags.String(), s)
		if i < 0 {
			i = aliasSubtags.Len()
			aliasSubtags.WriteString(s)
		}
		if i >= 1<<24 || len(s) >= 1<<8 {
			panic("alias subtags too long")
		}
		return fmt.Sprintf("%#x", i<<8|len(s))
	}
	refs := func(id languageID) string {
		return fmt.Sprintf("subtags{%s, %s, %s, %s}", ref(id.language), ref(id.script),
			ref(id.region), ref(strings.Join(id.variants, "-")))
	}
	writeAliases := func(name, doc string, m map[string]string) {
		table, err := phash.New(slices.Collect(maps.Keys(m)))
		if err != nil {
			panic(err)
		}
		writef("\n%s\nvar %s = aliasTable{\naliases: %#v,\nreplacements: []uint32{\n",
			doc, name, table)
		for i := range table.Len() {
			k := table.Key(i)
			writef("%s, // %s: %s\n", ref(m[k]), k, m[k])
		}
		writef("},\n}\n")
	}

	writeAliases("legacyAliases",
		"// legacyAliases maps the BCP 47 language tags that aren't Unicode language\n"+
			"// identifiers, in lowercase, to their replacements.",
		t.legacyAliases)
	writef("\n// legacyShapes has the bit that shape returns " +
		"for each of legacyAliases,\n" +
		"// so that legacyAlias looks up only the subtags that may be one.\n")
	writef("const legacyShapes uint64 = %#x\n", legacyShapes(t.legacyAliases))

	var rules, packedRules strings.Builder
	for _, r := range t.rules {
		// The region of a territory alias with more than one holds them all.
		to := r.to
		if r.regions != nil {
			to.region = strings.Join(r.regions, " ")
		}
		comment := fmt.Sprintf("%s: %s",
			r.from, strings.ReplaceAll(to.String(), " ", ", "))
		fmt.Fprintf(&rules, "{%s, %s}, // %s\n", refs(r.from), refs(to), comment)
		fmt.Fprintf(&packedRules, "%s, // %s\n", packedRule(r), comment)
	}
	writef("\n// aliasRules holds the alias rules in the order of Annex C of TR35.\n")
	writef("var aliasRules = [...]aliasRule{\n%s}\n", rules.String())
	writef("\n// packedRules holds the rules of aliasRules packed, at their indexes.\n")
	writef("var packedRules = [...]packedRule{\n%s}\n", packedRules.String())
	if err := writeRuleIndex(writef, t.rules); err != nil {
		panic(err)
	}

	writeAliases("uValueAliases",
		"// uValueAliases maps a key of the u extension and an alias\n"+
			"// or a deprecated value, joined by \"-\", to the canonical value.",
		t.uValueAliases)
	writeAliases("tValueAliases",
		"// tValueAliases maps a key of the t extension and an alias\n"+
			"// or a deprecated value, joined by \"-\", to the canonical value.",
		t.tValueAliases)
	writeAliases("subdivisionAliases",
		"// subdivisionAliases maps a subdivision alias to the canonical value\n"+
			"// of the keys rg and sd.",
		t.subdivisionAliases)
	writef("\n// aliasSubtags holds the subtags of aliasRules " +
		"and the replacements of the alias tables.\n")
	writef("const aliasSubtags = %q\n", aliasSubtags.String())

	// writeCodes writes codes, sorted, as a codeSet in canonical case:
	// in uppercase up to the index upper, in lowercase from there.
	// It returns them as the codeSet holds them, without padding.
	writeCodes := func(name, doc string, codes []string, upper int) []string {
		width := 0
		cased := make([]string, len(codes))
		for i, c := range codes {
			width = max(width, len(c))
			cased[i] = strings.ToUpper(c[:min(upper, len(c))]) +
				strings.ToLower(c[min(upper, len(c)):])
		}
		codes = cased
		slices.Sort(codes)
		writef("\n%s\nvar %s = codeSet{width: %d", doc, name, width)
		if upper > 0 {
			writef(", upper: %d", upper)
		}
		writef(", codes: \"\"")
		perLine := 80 / max(width, 1)
		for chunk := range slices.Chunk(codes, perLine) {
			var b strings.Builder
			for _, c := range chunk {
				b.WriteString(c)
				b.WriteString(strings.Repeat(" ", width-len(c)))
			}
			writef(" +\n%q", b.String())
		}
		writef("}\n")
		return codes
	}
	c := t.codes
	languages := writeCodes("languages",
		"// languages holds the language subtags of the validity data.",
		c.languages, 0)
	scripts := writeCodes("scripts",
		"// scripts holds the script subtags of the validity data, such as Latn.",
		c.scripts, 1)
	regions := writeCodes("regions",
		"// regions holds the region subtags of the validity data, such as US.",
		c.regions, 3)
	writeCodeIndexes(writef, languages, regions)
	writeCodes("variants",
		"// variants holds the variant subtags of the validity data.",
		c.variants, 0)
	writeCodes("subdivisions",
		"// subdivisions holds the regular subdivisions of the validity data.",
		c.subdivisions, 0)
	writeCodes("unknownSubdivisions",
		"// unknownSubdivisions holds the subdivisions of the validity data\n"+
			"// with the status unknown, such as uszzzz.",
		c.unknownSubdivisions, 0)
	writeCodes("otherSubdivisions",
		"// otherSubdivisions holds the subdivisions of the validity data\n"+
			"// with a status other than regular and unknown, such as deprecated.",
		c.otherSubdivisions, 0)
	writeCodes("keyCodes",
		"// keyCodes holds the keys of the u and t extensions, such as ca.",
		slices.Sorted(maps.Keys(t.keys)), 0)

	// The values of the keys are substrings of one string,
	// as string headers would take most of their size.
	var names strings.Builder
	var ends []int
	fields := make(map[string]*strings.Builder)
	for _, key := range slices.Sorted(maps.Keys(t.keys)) {
		k := t.keys[key]
		fields[key] = new(strings.Builder)
		fmt.Fprintf(fields[key], "{valueType: %s", valueTypes[k.valueType])
		if len(k.indirect) > 0 {
			types := make([]string, len(k.indirect))
			for i, n := range k.indirect {
				types[i] = indirectTypes[n]
			}
			fmt.Fprintf(fields[key], ", indirect: %s", strings.Join(types, " | "))
		}
		if len(k.values) > 0 {
			fmt.Fprintf(fields[key], ", first: %d, n: %d", len(ends), len(k.values))
			for _, v := range k.values {
				names.WriteString(v)
				ends = append(ends, names.Len())
			}
		}
		fmt.Fprintf(fields[key], "}, // %s\n", key)
	}
	if names.Len() >= 1<<16 || len(ends) >= 1<<16 {
		panic("too many values of keys")
	}
	writef("\n// keyValueNames holds the literal type names of keys, by key.\n")
	writef("const keyValueNames = \"\"")
	line := 80
	for i, end := range ends {
		start := 0
		if i > 0 {
			start = ends[i-1]
		}
		// Each name takes its quotes and " + ".
		v := names.String()[start:end]
		if line += len(v) + 5; line > 80 {
			writef(" +\n")
			line = len(v) + 5
		} else {
			writef(" + ")
		}
		writef("%q", v)
	}
	writef("\n\n// keyValueEnds holds the offset in keyValueNames " +
		"where each name ends.\n")
	writef("var keyValueEnds = [...]uint16{")
	for i, end := range ends {
		if i%16 == 0 {
			writef("\n")
		}
		writef("%d,", end)
	}
	writef("\n}\n")
	keyTable, err := phash.New(slices.Collect(maps.Keys(t.keys)))
	if err != nil {
		panic(err)
	}
	writef("\n// keyIDs holds the keys of the u and t extensions.\n")
	writef("var keyIDs = %#v\n", keyTable)
	writef("\n// keys holds the values of each key of keyIDs at its index.\n")
	writef("var keys = [...]keyValues{\n")
	for i := range keyTable.Len() {
		writef("%s", fields[keyTable.Key(i)])
	}
	writef("}\n")

	// Few locales are parents, so parents maps to their indexes in parentIDs.
	var ids []languageID
	index := make(map[string]int)
	for _, p := range t.parentLocales {
		if _, ok := index[p.parent.String()]; !ok {
			index[p.parent.String()] = -1
			ids = append(ids, p.parent)
		}
	}
	slices.SortFunc(ids, func(a, b languageID) int {
		return cmp.Or(cmp.Compare(a.size(), b.size()),
			strings.Compare(a.String(), b.String()))
	})
	if len(ids) > 1<<8 {
		panic("too many parent locales")
	}
	writef("\n// parentIDs holds the parent locales of parents. The root locale is {}.\n")
	writef("var parentIDs = [...]languageID{\n")
	for i, id := range ids {
		index[id.String()] = i
		writef("%s, // %s\n", strings.TrimPrefix(id.literal(), "languageID"), id)
	}
	writef("}\n")
	writef("\n// parentLSRs holds the parent locales of parentIDs packed, " +
		"at their indexes.\n")
	writef("var parentLSRs = [...]lsr{\n")
	for _, id := range ids {
		k, ok := packID(id)
		if !ok {
			panic(fmt.Sprintf("parent locale %s, which doesn't pack", id))
		}
		writef("%#x, // %s\n", k, id)
	}
	writef("}\n")
	// The keys of children are the locales packed by packID, in 8 bytes,
	// little-endian.
	byKey := make(map[string]parentLocale)
	for _, p := range t.parentLocales {
		k, _ := packID(p.locale)
		byKey[string(binary.LittleEndian.AppendUint64(nil, k))] = p
	}
	children, err := phash.New(slices.Collect(maps.Keys(byKey)))
	if err != nil {
		panic(err)
	}
	writef("\n// children holds the locales with a parent, packed by packID.\n")
	writef("var children = %#v\n", children)
	writef("\n// parents holds the index in parentIDs of the parent of each locale " +
		"of children\n// at its index, such as en-001 for en-IN.\n")
	writef("var parents = [...]uint8{\n")
	for i := range children.Len() {
		p := byKey[children.Key(i)]
		writef("%d, // %s: %s\n", index[p.parent.String()], p.locale, p.parent)
	}
	writef("}\n")

	writeLikely(b, t.likely)
	rightToLeft := writeCodes("rightToLeftScripts",
		"// rightToLeftScripts holds the scripts written from right to left.",
		t.rightToLeft, 1)
	writeScriptCodes(writef, scripts, rightToLeft)
	writeMatching(b, t.matching)
	writeTerritoryContainment(b, t.containment)
}
