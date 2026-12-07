package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math/bits"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds the data files of CLDR, which the package doc tells how to extract.
//
//go:embed units.json currencies.json lists.json units.xml region.xml measurementData.json
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelUnits struct {
	Version ModelVersion           `json:"version"`
	Locales map[string]ModelLocale `json:"locales"`
}

// ModelLocale maps width, unit and field, such as long, length-kilometer and one,
// to the texts that differ from those of the truncation parent, such as de for de-CH.
// The pseudo-unit per holds the compound pattern. null removes an inherited text.
type ModelLocale map[string]map[string]map[string]string

func main() {
	fOut := flag.String("out", "unit_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "unit", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the units in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	data, err := gen.ReadJSON[ModelUnits](fsys, "units.json")
	if err != nil {
		return err
	}
	t, err := build(data.Locales)
	if err != nil {
		return err
	}
	measurement, err := gen.ReadJSON[ModelMeasurementData](fsys, "measurementData.json")
	if err != nil {
		return err
	}
	if v := measurement.Supplemental.Version; v != data.Version {
		return fmt.Errorf("measurementData.json is of CLDR %s, units.json of %s",
			v.CLDRVersion, data.Version.CLDRVersion)
	}
	if t.measures, err = buildMeasures(measurement.Supplemental.Data); err != nil {
		return err
	}
	currencies, err := gen.ReadJSON[ModelCurrencies](fsys, "currencies.json")
	if err != nil {
		return err
	}
	if currencies.Version != data.Version {
		return fmt.Errorf("currencies.json is of CLDR %s, units.json of %s",
			currencies.Version.CLDRVersion, data.Version.CLDRVersion)
	}
	if err := buildCurrencies(t, currencies.Locales); err != nil {
		return err
	}
	lists, err := gen.ReadJSON[ModelLists](fsys, "lists.json")
	if err != nil {
		return err
	}
	if lists.Version != data.Version {
		return fmt.Errorf("lists.json is of CLDR %s, units.json of %s",
			lists.Version.CLDRVersion, data.Version.CLDRVersion)
	}
	if err := buildLists(t, lists.Locales); err != nil {
		return err
	}
	supplemental, err := gen.ReadXML[ModelSupplemental](fsys, "units.xml")
	if err != nil {
		return err
	}
	if err := buildConversions(t, &supplemental); err != nil {
		return err
	}
	regions, err := gen.ReadXML[gen.ModelValidity](fsys, "region.xml")
	if err != nil {
		return err
	}
	if t.regions, err = gen.RegularRegions(regions); err != nil {
		return err
	}
	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, data.Version.CLDRVersion, t); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

// widths holds the widths in the order of package unit.
var widths = [...]string{"long", "short", "narrow"}

// fieldNames holds the fields of a record in the order of package unit.
// The pseudo-unit per keeps its compound pattern as perUnitPattern.
var fieldNames = [...]string{
	"displayName", "perUnitPattern", "zero", "one", "two", "few", "many", "other",
}

// record holds the texts of a unit in a locale and width.
type record [len(fieldNames)]string

// aliases holds the unit aliases of root.xml in CLDR, which cldr-json drops.
// A locale takes the fields that it lacks from the target, as in CLDR.
var aliases = map[string]string{
	"duration-day-person":         "duration-day",
	"duration-month-person":       "duration-month",
	"duration-week-person":        "duration-week",
	"duration-year-person":        "duration-year",
	"energy-foodcalorie":          "energy-kilocalorie",
	"graphics-dot":                "graphics-pixel",
	"graphics-dot-per-centimeter": "graphics-pixel-per-centimeter",
	"graphics-dot-per-inch":       "graphics-pixel-per-inch",
}

// tables holds the data of unit_gen.go.
type tables struct {
	// units holds the units, such as length-kilometer, in the order
	// of their identifiers, such as kilometer, in ids.
	units   []string
	ids     phash.Table
	records []record        // Each distinct record once.
	locales []localeRecords // The root locale first.

	currencyCodes []string // The codes of the currencies with names, sorted.
	// currencyPatterns holds each distinct set of the unit patterns of currencies
	// by plural category, and currencyPatternsOf the index of that of each locale.
	currencyPatterns   [][len(categories)]string
	currencyPatternsOf []int
	// currencyNames holds the names by which each locale differs, sorted by key.
	currencyNames [][]currencyName

	// listPatterns holds each distinct set of the list patterns of two units
	// by width, and listsOf the index of that of each locale.
	listPatterns [][len(widths)]string
	listsOf      []int

	// bases holds the base units of the conversions, such as meter, and dimensions
	// each distinct set of their powers.
	bases       []string
	dimensions  [][]int
	conversions []conversion // By unit, as units.
	offsets     [][2]float64 // Each distinct offset, as a numerator and a denominator.

	quantities      []quantity // Sorted by name.
	preferences     []preference
	preferenceLists []preferenceList // Sorted by quantity, usage and region.
	// regions holds a bit for each regular region of two letters AA to ZZ.
	regions  [(26*26 + 63) / 64]uint64
	measures []measure
}

// localeRecords holds the records by which a locale differs from its
// [locale.Tag.Parent]. The key of a record is width*(len(units)+1) + unit index,
// where index 0 is the pseudo-unit per.
type localeRecords struct {
	tag     string
	parent  int // Index in the locales.
	keys    []int
	records []int // Indexes in the records.
}

var errUnsupported = errors.New("unsupported")

// build returns the tables of own, which holds the units of each locale
// that differ from those of its truncation parent.
func build(own map[string]ModelLocale) (*tables, error) {
	resolved, err := resolve(own)
	if err != nil {
		return nil, err
	}
	t := new(tables)
	root := resolved["und"]
	for _, w := range widths {
		for _, u := range slices.Sorted(maps.Keys(root[w])) {
			if u != "per" && !slices.Contains(t.units, u) {
				t.units = append(t.units, u)
			}
		}
	}
	// A unit identifier, such as kilometer, is the unit without its category.
	ids := make([]string, len(t.units))
	byID := make(map[string]string, len(t.units))
	for i, u := range t.units {
		category, id, ok := strings.Cut(u, "-")
		if !ok || category == "" || !isID(id) {
			return nil, fmt.Errorf("invalid unit %q", u)
		}
		if v, ok := byID[id]; ok {
			return nil, fmt.Errorf("units %q and %q have the same identifier", v, u)
		}
		ids[i], byID[id] = id, u
	}
	if len(ids) == 0 {
		return nil, errors.New("no units in the root locale und")
	}
	if t.ids, err = phash.New(ids); err != nil {
		return nil, err
	}
	t.units = make([]string, len(ids))
	for i := range t.ids.Len() {
		t.units[i] = byID[t.ids.Key(i)]
	}
	units := append([]string{"per"}, t.units...)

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
	}
	// The root locale comes first, at index 0.
	sorted := slices.Sorted(maps.Keys(tags))
	i := slices.Index(sorted, "und")
	sorted = slices.Insert(slices.Delete(sorted, i, i+1), 0, "und")
	indexes := make(map[string]int, len(sorted))
	for i, tag := range sorted {
		indexes[tag] = i
	}

	// keyed holds the record index of each key of each locale.
	keyed := make([][]int, len(sorted))
	index := make(map[record]int)
	for i, tag := range sorted {
		k := tags[tag]
		keyed[i] = make([]int, len(widths)*len(units))
		for wi, w := range widths {
			for ui, u := range units {
				fields, ok := resolved[k][w][u]
				if !ok {
					return nil, fmt.Errorf("%s: no %s unit %s", k, w, u)
				}
				r, err := recordOf(u, fields)
				if err != nil {
					return nil, fmt.Errorf("%s: %s unit %s: %w", k, w, u, err)
				}
				j, ok := index[r]
				if !ok {
					j = len(t.records)
					index[r] = j
					t.records = append(t.records, r)
				}
				keyed[i][wi*len(units)+ui] = j
			}
		}
		for w, units := range resolved[k] {
			for u := range units {
				if u != "per" && !slices.Contains(t.units, u) {
					return nil, fmt.Errorf("%s: %s unit %s, which und lacks", k, w, u)
				}
			}
		}
	}

	t.locales = make([]localeRecords, len(sorted))
	for i, tag := range sorted {
		l := localeRecords{tag: tag}
		var inherited []int
		if tag != "und" {
			l.parent = nearest(locale.MustParse(tag).Parent(), indexes)
			inherited = keyed[l.parent]
		}
		for key, r := range keyed[i] {
			if inherited == nil || inherited[key] != r {
				l.keys = append(l.keys, key)
				l.records = append(l.records, r)
			}
		}
		t.locales[i] = l
	}
	return t, nil
}

// recordOf returns the record of the fields of unit u if package unit can format it.
func recordOf(u string, fields map[string]string) (record, error) {
	var r record
	for f, text := range fields {
		i := slices.Index(fieldNames[:], f)
		if u == "per" {
			// The pseudo-unit holds the compound pattern as its per unit pattern.
			if f != "compoundUnitPattern" {
				return r, fmt.Errorf("field %q", f)
			}
			i = 1
		}
		if i < 0 {
			return r, fmt.Errorf("field %q", f)
		}
		r[i] = text
	}
	for i, text := range r {
		switch {
		case u == "per":
			if i == 1 && !isPattern(text, true, true) {
				return r, fmt.Errorf("invalid compound pattern %q", text)
			}
		case i == 0:
			if strings.ContainsAny(text, "{}") {
				return r, fmt.Errorf("%w: display name %q", errUnsupported, text)
			}
		case i == 1:
			if text != "" && !isPattern(text, true, false) {
				return r, fmt.Errorf("invalid per unit pattern %q", text)
			}
		default:
			if text != "" && !isPattern(text, false, false) {
				return r, fmt.Errorf("invalid pattern %q", text)
			}
		}
	}
	if u != "per" && r[len(r)-1] == "" {
		return r, errors.New("no pattern other")
	}
	return r, nil
}

// isPattern reports whether package unit can format s, with {0} if arg0
// and {1} if arg1. Package unit doesn't unquote, so an apostrophe before
// a brace or another apostrophe, which ICU would take as quoting, fails.
func isPattern(s string, arg0, arg1 bool) bool {
	n0, n1 := strings.Count(s, "{0}"), strings.Count(s, "{1}")
	if n0 > 1 || arg0 && n0 == 0 || n1 > 1 || arg1 != (n1 == 1) {
		return false
	}
	rest := strings.NewReplacer("{0}", "", "{1}", "").Replace(s)
	return !strings.ContainsAny(rest, "{}") && !strings.Contains(s, "''") &&
		!strings.Contains(s, "'{") && !strings.Contains(s, "'}")
}

// isID reports whether s is a unit identifier, such as liter-per-100-kilometer.
func isID(s string) bool {
	for part := range strings.SplitSeq(s, "-") {
		if part == "" {
			return false
		}
		for i := range len(part) {
			if c := part[i]; (c < 'a' || 'z' < c) && (c < '0' || '9' < c) {
				return false
			}
		}
	}
	return true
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

// resolve gives each locale the texts that it inherits by truncation, as cldr-json
// does, drops empty texts and fills in [aliases].
func resolve(own map[string]ModelLocale) (map[string]ModelLocale, error) {
	if _, ok := own["und"]; !ok {
		return nil, errors.New("no units of the root locale und")
	}
	resolved := make(map[string]ModelLocale, len(own))
	var unitsOf func(l string) ModelLocale
	unitsOf = func(l string) ModelLocale {
		if r, ok := resolved[l]; ok {
			return r
		}
		var parent ModelLocale
		if l != "und" {
			parent = unitsOf(truncate(l, own))
		}
		r := merge(parent, own[l])
		resolved[l] = r
		return r
	}
	for l := range own {
		unitsOf(l)
	}
	for _, l := range resolved {
		for w, units := range l {
			for u, fields := range units {
				maps.DeleteFunc(fields, func(_, text string) bool { return text == "" })
				if len(fields) == 0 {
					delete(units, u)
				}
			}
			for u, target := range aliases {
				for f, text := range units[target] {
					if units[u] == nil {
						units[u] = make(map[string]string)
					}
					if _, ok := units[u][f]; !ok {
						units[u][f] = text
					}
				}
			}
			if len(units) == 0 {
				delete(l, w)
			}
		}
	}
	return resolved, nil
}

// merge returns a new locale with the units of l and those of parent that l lacks.
func merge(parent, l ModelLocale) ModelLocale {
	merged := make(ModelLocale)
	for _, m := range [...]ModelLocale{parent, l} {
		for w, units := range m {
			if merged[w] == nil {
				merged[w] = make(map[string]map[string]string)
			}
			for u, fields := range units {
				if merged[w][u] == nil {
					merged[w][u] = make(map[string]string)
				}
				maps.Copy(merged[w][u], fields)
			}
		}
	}
	return merged
}

// truncate returns the nearest parent of l by truncation in own, or und,
// as the extraction of units.json does.
func truncate[V any](l string, own map[string]V) string {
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

// A text of package unit packs an offset in texts and a length into 32 bits.
const (
	textOffsetBits = 22
	textLengthBits = 32 - textOffsetBits
)

func write(b *bytes.Buffer, pkgName, cldrVersion string, t *tables) error {
	if len(t.records) > 1<<16 || len(t.locales) > 1<<16 {
		return errors.New("too many records or locales")
	}
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genunit. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", cldrVersion)
	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	writeUnits(writef, t)

	// Many records share texts, and many texts are inside others,
	// such as km in {0} km.
	var all []string
	for _, r := range t.records {
		all = append(all, r[:]...)
	}
	for _, p := range t.listPatterns {
		all = append(all, p[:]...)
	}
	texts, offsets, err := gen.Pack(all)
	if err != nil {
		return err
	}
	if len(texts) > 1<<textOffsetBits {
		return errors.New("texts too long for the offsets of fields")
	}
	writef("const texts = %s\n\n", gen.LongString(texts))

	// A record is the index of its first field << 8 | a mask of its fields.
	writef("var fields = [...]text{\n")
	var firsts []int
	n := 0
	for _, r := range t.records {
		firsts = append(firsts, n)
		for _, s := range r {
			if s == "" {
				continue
			}
			if len(s) >= 1<<textLengthBits {
				return fmt.Errorf("text %q too long", s)
			}
			writef("%d,", offsets[s]<<textLengthBits|len(s))
			n++
		}
		writef("\n")
	}
	writef("}\n\n")
	if n >= 1<<24 {
		return errors.New("too many fields")
	}
	writef("var records = [...]uint32{")
	for i, r := range t.records {
		mask := 0
		for j, s := range r {
			if s != "" {
				mask |= 1 << j
			}
		}
		if i%8 == 0 {
			writef("\n")
		}
		writef("%#x,", firsts[i]<<8|mask)
	}
	writef("\n}\n\n")

	writeLocales(writef, t)
	if err := writeLocaleIDs(writef, t); err != nil {
		return err
	}
	if err := writeCurrencies(writef, t); err != nil {
		return err
	}
	if err := writeLists(writef, t, offsets); err != nil {
		return err
	}
	if err := writeConversions(writef, t); err != nil {
		return err
	}
	writeMeasures(writef, t.measures)
	return nil
}

// writeUnits writes the unit identifiers, and a variable per unit by category.
func writeUnits(writef func(string, ...any), t *tables) {
	writef("var ids = %#v\n\n", t.ids)
	order := make([]int, len(t.units))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		return strings.Compare(t.units[i], t.units[j])
	})
	writef("var (\n")
	category := ""
	for _, i := range order {
		c, id, _ := strings.Cut(t.units[i], "-")
		if c != category {
			if category != "" {
				writef("\n")
			}
			writef("\t// %s\n", c)
			category = c
		}
		writef("%s = Unit{u: %d} // %s\n", goName(id), i+1, id)
	}
	writef(")\n\n")
}

// goName returns the Go name of a unit identifier, such as KilometerPerHour
// for kilometer-per-hour and CupJP for cup-jp.
func goName(id string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(id, "-") {
		switch part {
		case "it", "jp", "us":
			b.WriteString(strings.ToUpper(part))
		default:
			b.WriteString(strings.ToUpper(part[:1]))
			b.WriteString(part[1:])
		}
	}
	return b.String()
}

// writeLocales writes the records of each locale and their keys.
func writeLocales(writef func(string, ...any), t *tables) {
	writef("var entries = [...]uint16{\n")
	for _, l := range t.locales {
		for _, r := range l.records {
			writef("%d,", r)
		}
		if len(l.records) > 0 {
			writef("\n")
		}
	}
	writef("}\n\n")

	// A locale marks its keys in a bitmap, with the count of keys before each word,
	// where that takes less than listing them, 10 bytes a word against 2 a key.
	keys := len(widths) * (len(t.units) + 1)
	words := (keys + 63) / 64
	dense := func(l *localeRecords) bool { return 2*len(l.keys) > words*(8+2) }

	writef("var keys = [...]uint16{\n")
	for _, l := range t.locales {
		if len(l.keys) == 0 || dense(&l) {
			continue
		}
		for _, k := range l.keys {
			writef("%d,", k)
		}
		writef("\n")
	}
	writef("}\n\n")

	var bitmaps []uint64
	var ranks []int
	for _, l := range t.locales {
		if !dense(&l) {
			continue
		}
		bitmap := make([]uint64, words)
		for _, k := range l.keys {
			bitmap[k/64] |= 1 << (k % 64)
		}
		rank := 0
		for _, w := range bitmap {
			ranks = append(ranks, rank)
			rank += bits.OnesCount64(w)
		}
		bitmaps = append(bitmaps, bitmap...)
	}
	writef("var bitmaps = [...]uint64{\n")
	for i, w := range bitmaps {
		if w == 0 {
			writef("0,")
		} else {
			writef("%#x,", w)
		}
		if (i+1)%words == 0 {
			writef("\n")
		}
	}
	writef("}\n\n")
	writef("var ranks = [...]uint16{\n")
	for i, r := range ranks {
		writef("%d,", r)
		if (i+1)%words == 0 {
			writef("\n")
		}
	}
	writef("}\n\n")

	writef("var locales = [...]localeData{\n")
	first, key, word := 0, 0, 0
	for _, l := range t.locales {
		if dense(&l) {
			writef("{first: %d, keys: %d, dense: true, ", first, word)
			word += words
		} else {
			writef("{first: %d, keys: %d, n: %d, ", first, key, len(l.keys))
			key += len(l.keys)
		}
		writef("parent: %d}, // %s\n", l.parent, l.tag)
		first += len(l.keys)
	}
	writef("}\n\n")
}

// writeLocaleIDs writes the table of the tags of the locales. So that common tags
// take one lookup, it also holds the likely region of each locale without one,
// such as en-US for en, with the records it inherits.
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
