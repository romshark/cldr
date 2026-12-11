package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ModelLanguageMatching holds languageMatching.json.
type ModelLanguageMatching struct {
	Supplemental struct {
		Version          ModelVersion `json:"version"`
		LanguageMatching struct {
			// Written holds the matching of written languages,
			// written_new in the XML of CLDR.
			Written ModelLanguageMatches `json:"written-new"`
		} `json:"languageMatching"`
	} `json:"supplemental"`
}

// ModelLanguageMatches holds the paradigm locales, variables and rules
// of the language matching.
type ModelLanguageMatches struct {
	ParadigmLocales struct {
		Locales []string `json:"_locales"`
	} `json:"paradigmLocales"`
	// MatchVariables maps variables, such as $enUS, to their regions.
	MatchVariables map[string]ModelMatchVariable `json:"matchVariables"`
	LanguageMatch  []ModelLanguageMatch          `json:"languageMatch"`
}

// ModelMatchVariable holds the regions of a match variable, such as AS+CA+GU.
type ModelMatchVariable struct {
	Value string `json:"_value"`
}

// ModelLanguageMatch is a matching rule,
// such as the distance from en_*_$!enUS to en_*_GB.
type ModelLanguageMatch struct {
	Desired   string `json:"_desired"`
	Supported string `json:"_supported"`
	Distance  int    `json:"_distance"`
	Oneway    bool   `json:"_oneway"`
}

// ModelTerritoryContainment holds territoryContainment.json.
type ModelTerritoryContainment struct {
	Supplemental struct {
		Version ModelVersion `json:"version"`
		// TerritoryContainment maps regions, some with a status such as
		// 001-status-grouping, to the regions they contain.
		TerritoryContainment map[string]ModelGroup `json:"territoryContainment"`
	} `json:"supplemental"`
}

// ModelGroup holds the regions that a region contains.
type ModelGroup struct {
	Contains []string `json:"_contains"`
}

// world is the region that contains the others.
const world = "001"

// buildContainment maps each region of groups to the sorted leaf regions
// it contains, and a leaf region to itself. A group with a status,
// such as 001-status-grouping, counts for its region.
// It fails on an ill-formed region, a cycle and a region outside 001.
func buildContainment(groups map[string]ModelGroup) (map[string][]string, error) {
	contains := make(map[string][]string)
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		region, _, _ := strings.Cut(k, "-")
		for _, r := range append([]string{region}, groups[k].Contains...) {
			if !isRegion(r) {
				return nil, fmt.Errorf("territory containment %q with region %q", k, r)
			}
		}
		contains[region] = append(contains[region], groups[k].Contains...)
	}
	leaves := make(map[string][]string)
	var visit func(region string, path []string) error
	visit = func(region string, path []string) error {
		if _, ok := leaves[region]; ok {
			return nil
		}
		if slices.Contains(path, region) {
			return fmt.Errorf("territory containment of %s in a cycle", region)
		}
		if len(contains[region]) == 0 {
			leaves[region] = []string{region}
			return nil
		}
		var l []string
		for _, r := range contains[region] {
			if err := visit(r, append(path, region)); err != nil {
				return err
			}
			l = append(l, leaves[r]...)
		}
		slices.Sort(l)
		leaves[region] = slices.Compact(l)
		return nil
	}
	if err := visit(world, nil); err != nil {
		return nil, err
	}
	for _, region := range slices.Sorted(maps.Keys(contains)) {
		if _, ok := leaves[region]; !ok {
			return nil, fmt.Errorf("region %s outside %s", region, world)
		}
	}
	return leaves, nil
}

// isRegion reports whether s is a region subtag in canonical case, such as US or 419.
func isRegion(s string) bool {
	if len(s) == 3 {
		return isDigit(s)
	}
	return len(s) == 2 && s == strings.ToUpper(s) && isAlpha(strings.ToLower(s))
}

// matchTables holds the tables of the language matching.
type matchTables struct {
	// languages maps desired and supported languages to their distance.
	languages map[[2]string]int
	// scripts maps desired and supported languages and scripts to their distance.
	scripts map[[4]string]int
	// regionRules holds the rules for regions in order, without the default.
	regionRules []regionRule
	// partitions maps regions to the partitions they intersect, as bits.
	// Partition 0 holds unknown regions.
	partitions map[string]uint64
	// partitionCount is the number of partitions.
	partitionCount int
	// defaults holds the distances of the rules *, *_* and *_*_*.
	defaults [3]int
	// paradigms holds the paradigm locales.
	paradigms []languageID
}

// regionRule is a matching rule for regions.
type regionRule struct {
	desired, supported regionSubtags
	distance           int
	oneway             bool
}

// regionSubtags is one side of a regionRule. Its language and script may be "*".
type regionSubtags struct {
	language, script string
	partitions       uint64
}

// buildMatching returns the tables of data, given the leaf regions of buildContainment.
// It fails on data that package locale can't handle,
// such as rules out of the order that TR35 expects, misplaced wildcards,
// rules that compare a subtag with itself and unknown regions or variables.
func buildMatching(
	data *ModelLanguageMatches, leaves map[string][]string,
) (*matchTables, error) {
	t := &matchTables{
		languages:  make(map[[2]string]int),
		scripts:    make(map[[4]string]int),
		partitions: make(map[string]uint64),
	}
	// sets maps the region fields of rules, such as $enUS, $!enUS and GB,
	// to leaf regions.
	sets, err := buildRegionSets(data, leaves)
	if err != nil {
		return nil, err
	}
	partitions, err := t.buildPartitions(sets, leaves)
	if err != nil {
		return nil, err
	}
	size := 1
	for _, m := range data.LanguageMatch {
		desired, supported := splitRule(m.Desired), splitRule(m.Supported)
		isDefault := !slices.ContainsFunc(append(desired, supported...),
			func(s string) bool { return s != "*" })
		if err := checkRule(desired, supported, m.Distance); err != nil {
			return nil, fmt.Errorf("language match %q, %q: %w",
				m.Desired, m.Supported, err)
		}
		switch {
		case len(desired) < size:
			return nil, fmt.Errorf("language match %q, %q after the default rule %s",
				m.Desired, m.Supported, defaultRule(size-1))
		case len(desired) > size:
			return nil, fmt.Errorf("language match %q, %q without the default rule %s",
				m.Desired, m.Supported, defaultRule(size))
		case isDefault:
			t.defaults[size-1] = m.Distance
			size++
			continue
		}
		if size == 3 {
			t.regionRules = append(t.regionRules, regionRule{
				desired: regionSubtags{
					desired[0], desired[1], partitions[desired[2]],
				},
				supported: regionSubtags{
					supported[0], supported[1], partitions[supported[2]],
				},
				distance: m.Distance,
				oneway:   m.Oneway,
			})
			continue
		}
		keys := [][]string{slices.Concat(desired, supported)}
		if !m.Oneway {
			keys = append(keys, slices.Concat(supported, desired))
		}
		for _, k := range keys {
			// The first rule that matches wins.
			if size == 1 {
				if _, ok := t.languages[[2]string(k)]; !ok {
					t.languages[[2]string(k)] = m.Distance
				}
			} else if _, ok := t.scripts[[4]string(k)]; !ok {
				t.scripts[[4]string(k)] = m.Distance
			}
		}
	}
	if size <= 3 {
		return nil, fmt.Errorf("language matches without the default rule %s",
			defaultRule(size))
	}
	for _, p := range data.ParadigmLocales.Locales {
		id, ok := parseLanguageID(p)
		if !ok || len(id.variants) > 0 {
			return nil, fmt.Errorf("paradigm locale %q", p)
		}
		t.paradigms = append(t.paradigms, id)
	}
	return t, nil
}

// defaultRule returns the default rule of n subtags, such as *_* for 2.
func defaultRule(n int) string {
	return "*" + strings.Repeat("_*", n-1)
}

// splitRule splits one side of a rule, such as en_*_$!enUS, into subtags.
func splitRule(s string) []string {
	return strings.Split(strings.ReplaceAll(s, "_", "-"), "-")
}

// checkRule returns an error for a rule that buildMatching can't handle,
// but doesn't check regions.
func checkRule(desired, supported []string, distance int) error {
	if len(desired) != len(supported) || len(desired) > 3 {
		return errors.New("subtags of different or too many fields")
	}
	if distance < 0 || distance > 100 {
		return fmt.Errorf("distance %d", distance)
	}
	wildcard := desired[0] == "*"
	for i := range desired {
		d, s := desired[i], supported[i]
		switch {
		case (d == "*") != (s == "*"):
			return errors.New("wildcard on one side")
		case wildcard && d != "*":
			return fmt.Errorf("subtag %q after a wildcard language", d)
		case !wildcard && d == "*" && len(desired) < 3:
			return fmt.Errorf("wildcard in a rule of %d subtags", len(desired))
		case !wildcard && i == len(desired)-1 && len(desired) < 3 && d == s:
			return fmt.Errorf("same subtag %q on both sides", d)
		}
		for _, x := range [...]string{d, s} {
			ok := x == "*"
			switch i {
			case 0:
				// Package locale packs languages of up to 3 letters.
				ok = ok || isAlpha(x) && len(x) >= 2 && len(x) <= 3
			case 1:
				ok = ok || len(x) == 4 && isAlpha(strings.ToLower(x)) &&
					x == strings.ToUpper(x[:1])+strings.ToLower(x[1:])
			case 2:
				// buildRegionSets checks regions and variables.
				ok = true
			}
			if !ok {
				return fmt.Errorf("ill-formed subtag %q", x)
			}
		}
	}
	return nil
}

// buildRegionSets returns the leaf regions of the region fields of the rules
// of data, such as $enUS, its negation $!enUS and GB. It fails on an ill-formed
// variable, an unknown region or variable and a macroregion in a rule.
func buildRegionSets(
	data *ModelLanguageMatches, leaves map[string][]string,
) (map[string][]string, error) {
	sets := make(map[string][]string)
	for _, id := range slices.Sorted(maps.Keys(data.MatchVariables)) {
		name, ok := strings.CutPrefix(id, "$")
		if !ok || name == "" || !isAlphanum(strings.ToLower(name)) {
			return nil, fmt.Errorf("match variable %q", id)
		}
		value := data.MatchVariables[id].Value
		set := make(map[string]bool)
		add := true
		for value != "" {
			i := strings.IndexAny(value, "+-")
			if i < 0 {
				i = len(value)
			}
			region := value[:i]
			if _, ok := leaves[region]; !ok {
				return nil, fmt.Errorf("match variable %q with region %q", id, region)
			}
			for _, r := range leaves[region] {
				set[r] = add
			}
			if i < len(value) {
				add = value[i] == '+'
				i++
			}
			value = value[i:]
		}
		for _, r := range leaves[world] {
			if set[r] {
				sets["$"+name] = append(sets["$"+name], r)
			} else {
				sets["$!"+name] = append(sets["$!"+name], r)
			}
		}
	}
	for _, m := range data.LanguageMatch {
		for _, s := range [...]string{m.Desired, m.Supported} {
			subtags := splitRule(s)
			if len(subtags) < 3 || subtags[2] == "*" {
				continue
			}
			r := subtags[2]
			if strings.HasPrefix(r, "$") {
				if _, ok := sets[r]; !ok {
					return nil, fmt.Errorf("language match %q with unknown variable %q",
						s, r)
				}
				continue
			}
			if l, ok := leaves[r]; !ok || len(l) != 1 || l[0] != r {
				return nil, fmt.Errorf("language match %q with region %q", s, r)
			}
			sets[r] = []string{r}
		}
	}
	return sets, nil
}

// buildPartitions sets the partitions of t and returns those of each of sets and of *.
// Like ICU, it puts the leaf regions that the same sets hold in one partition, and
// unknown regions in partition 0. It fails on more partitions than a uint64 has bits.
func (t *matchTables) buildPartitions(
	sets, leaves map[string][]string,
) (map[string]uint64, error) {
	ids := make(map[string]int)
	partition := make(map[string]int)
	for _, r := range leaves[world] {
		var names []string
		for _, name := range slices.Sorted(maps.Keys(sets)) {
			if slices.Contains(sets[name], r) {
				names = append(names, name)
			}
		}
		key := strings.Join(names, " ")
		if _, ok := ids[key]; !ok {
			ids[key] = len(ids) + 1
		}
		partition[r] = ids[key]
	}
	t.partitionCount = len(ids) + 1
	if t.partitionCount > 64 {
		return nil, fmt.Errorf("%d region partitions", t.partitionCount)
	}
	bits := func(regions []string) uint64 {
		var b uint64
		for _, r := range regions {
			b |= 1 << partition[r]
		}
		return b
	}
	for region, l := range leaves {
		t.partitions[region] = bits(l)
	}
	setBits := map[string]uint64{"*": 1<<t.partitionCount - 1}
	for name, regions := range sets {
		setBits[name] = bits(regions)
	}
	return setBits, nil
}

// writeLikely writes the likely subtags of languages and the others as two tables.
func writeLikely(b *bytes.Buffer, likely []likelySubtags) {
	width := 0
	for _, l := range likely {
		width = max(width, len(l.from.language), len(l.to.language))
	}
	record := func(id languageID) string {
		return fmt.Sprintf("%-*s%-4s%-3s", width, id.language, id.script, id.region)
	}
	var languages []languageID
	var others []string
	// more holds the languages of others.
	more := make(map[string]bool)
	for _, l := range likely {
		if l.from.language != "" && l.from.size() == 1 {
			languages = append(languages, l.to)
		} else {
			others = append(others, record(l.from)+record(l.to))
			if l.from.language != "" {
				more[l.from.language] = true
			}
		}
	}
	for language := range more {
		if !slices.ContainsFunc(languages,
			func(id languageID) bool { return id.language == language }) {
			panic(fmt.Sprintf("likely subtags of %q only with a script or region",
				language))
		}
	}
	slices.SortFunc(languages, func(a, b languageID) int {
		return strings.Compare(a.language, b.language)
	})
	slices.Sort(others)
	writeLikelyLanguages(b, languages, more)
	writeTable(b, "likelySubtags",
		"// likelySubtags holds the other likely subtags, such as zh-Hant-TW\n"+
			"// for und-TW, as records of two identifiers padded with spaces.",
		width+7, 2*(width+7), others)
	var pairs [][2]languageID
	for _, l := range likely {
		if l.from.language == "" || l.from.size() > 1 {
			pairs = append(pairs, [2]languageID{l.from, l.to})
		}
	}
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	writePairs(writef, "likelyTable",
		"// likelyTable holds the keys and values of likelySubtags packed,\n"+
			"// sorted by key.",
		pairs)
}

// writeLikelyLanguages writes the likely subtags of languages, sorted by language,
// as likelyLanguage values of package locale, marking those of more.
func writeLikelyLanguages(b *bytes.Buffer, languages []languageID, more map[string]bool) {
	index := func(field func(languageID) string, bits int) ([]string, map[string]int) {
		var codes []string
		for _, id := range languages {
			codes = append(codes, field(id))
		}
		slices.Sort(codes)
		codes = slices.Compact(codes)
		if len(codes) > 1<<bits {
			panic("too many likely scripts or regions")
		}
		indexes := make(map[string]int, len(codes))
		for i, c := range codes {
			indexes[c] = i
		}
		return codes, indexes
	}
	// The scripts leave a bit for more.
	scripts, scriptIndexes := index(func(id languageID) string { return id.script }, 7)
	regions, regionIndexes := index(func(id languageID) string { return id.region }, 8)
	padded := make([]string, len(regions))
	for i, r := range regions {
		padded[i] = fmt.Sprintf("%-3s", r)
	}
	fmt.Fprintf(b, "\n// likelyScripts holds the scripts of likelyLanguages.\n")
	fmt.Fprintf(b, "const likelyScripts = %q\n", strings.Join(scripts, ""))
	fmt.Fprintf(b, "\n// likelyRegions holds the regions of likelyLanguages, "+
		"padded with spaces.\n")
	fmt.Fprintf(b, "const likelyRegions = %q\n", strings.Join(padded, ""))
	fmt.Fprintf(b, "\n// likelyLanguages holds the likely subtags of languages, "+
		"such as en-Latn-US\n// for en, sorted by language.\n")
	fmt.Fprintf(b, "var likelyLanguages = [...]likelyLanguage{\n")
	for _, id := range languages {
		subtags := scriptIndexes[id.script]<<8 | regionIndexes[id.region]
		if more[id.language] {
			subtags |= 1 << 15
		}
		fmt.Fprintf(b, "{%#x, %#x}, // %s\n", packLanguage(id.language), subtags, id)
	}
	fmt.Fprintf(b, "}\n")
}

// packLanguage returns language, of 2 or 3 lowercase letters, in 3 slots
// of 5 bits, as package locale packs it.
func packLanguage(language string) int {
	if n := len(language); n < 2 || n > 3 || strings.ToLower(language) != language ||
		!isAlpha(language) {
		panic(fmt.Sprintf("likely language %q not of 2 or 3 letters", language))
	}
	return int(packSlots(0, language, 3))
}

// writeTable writes sorted records as a table.
func writeTable(
	b *bytes.Buffer, name, doc string, keyWidth, width int, records []string,
) {
	fmt.Fprintf(b, "\n%s\nvar %s = table{keyWidth: %d, width: %d, records: \"\"",
		doc, name, keyWidth, width)
	for chunk := range slices.Chunk(records, max(80/width, 1)) {
		fmt.Fprintf(b, " +\n%q", strings.Join(chunk, ""))
	}
	fmt.Fprintf(b, "}\n")
}

// writeMatching writes the tables of the language matching.
func writeMatching(b *bytes.Buffer, t *matchTables) {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	writef("\n// The distances of the default matching rules *, *_* and *_*_*.\n")
	writef("const (\n")
	writef("defaultLanguageDistance = %d\n", t.defaults[0])
	writef("defaultScriptDistance = %d\n", t.defaults[1])
	writef("defaultRegionDistance = %d\n", t.defaults[2])
	writef(")\n")

	writef("\n// languageRules holds the sorted matching rules for languages,\n" +
		"// one for each direction.\n")
	writef("var languageRules = []languageRule{\n")
	for _, k := range slices.SortedFunc(maps.Keys(t.languages),
		func(a, b [2]string) int { return slices.Compare(a[:], b[:]) }) {
		writef("{%q, %q, %d},\n", k[0], k[1], t.languages[k])
	}
	writef("}\n")

	writef("\n// scriptRules holds the sorted matching rules for scripts,\n" +
		"// one for each direction.\n")
	writef("var scriptRules = []scriptRule{\n")
	for _, k := range slices.SortedFunc(maps.Keys(t.scripts),
		func(a, b [4]string) int { return slices.Compare(a[:], b[:]) }) {
		writef("{%q, %q, %q, %q, %d},\n", k[0], k[1], k[2], k[3], t.scripts[k])
	}
	writef("}\n")
	type scriptRule struct {
		desired, supported uint64
		key                [4]string
	}
	var scriptRules []scriptRule
	for k := range t.scripts {
		scriptRules = append(scriptRules, scriptRule{
			packLSR(k[0], k[1], ""), packLSR(k[2], k[3], ""), k,
		})
	}
	slices.SortFunc(scriptRules, func(a, b scriptRule) int {
		return cmp.Or(cmp.Compare(a.desired, b.desired),
			cmp.Compare(a.supported, b.supported))
	})
	writef("\n// packedScriptRules holds scriptRules packed, sorted by comparePairs.\n")
	writef("var packedScriptRules = [...]packedScriptRule{\n")
	for _, r := range scriptRules {
		writef("{%#x, %#x, %d}, // %s-%s: %s-%s\n", r.desired, r.supported,
			t.scripts[r.key], r.key[0], r.key[1], r.key[2], r.key[3])
	}
	writef("}\n")

	partitions := func(p uint64) string {
		return fmt.Sprintf("0b%0*b", t.partitionCount, p)
	}
	writef("\n// regionRules holds the matching rules for regions in order,\n" +
		"// without the default.\n")
	writef("var regionRules = []regionRule{\n")
	for _, r := range t.regionRules {
		writef("{\ndesired: regionSubtags{%q, %q, %s},\n",
			r.desired.language, r.desired.script, partitions(r.desired.partitions))
		writef("supported: regionSubtags{%q, %q, %s},\n",
			r.supported.language, r.supported.script, partitions(r.supported.partitions))
		writef("distance: %d,\n", r.distance)
		if r.oneway {
			writef("oneway: true,\n")
		}
		writef("},\n")
	}
	writef("}\n")
	packSide := func(r regionSubtags) string {
		language, script := r.language, r.script
		mask := lsrMask([3]bool{language != "*", script != "*"})
		if language != "*" {
			mask = strings.Replace(mask, "languageMask", "languageMask | longLanguage", 1)
		} else {
			language = ""
		}
		if script == "*" {
			script = ""
		}
		return fmt.Sprintf("packedRegionSubtags{%#x, %s, %s}",
			packLSR(language, script, ""), mask, partitions(r.partitions))
	}
	writef("\n// packedRegionRules holds regionRules packed, in their order.\n")
	writef("var packedRegionRules = [...]packedRegionRule{\n")
	for _, r := range t.regionRules {
		writef("{\ndesired: %s,\n", packSide(r.desired))
		writef("supported: %s,\n", packSide(r.supported))
		writef("distance: %d,\n", r.distance)
		if r.oneway {
			writef("oneway: true,\n")
		}
		writef("},\n")
	}
	writef("}\n")

	writef("\n// regionPartitions maps sorted regions to their partitions.\n" +
		"// A partition holds the regions that the same variables and rules hold,\n" +
		"// and partition 0 the unknown ones.\n")
	writef("var regionPartitions = []regionPartition{\n")
	regions := slices.Sorted(maps.Keys(t.partitions))
	for chunk := range slices.Chunk(regions, 3) {
		for _, r := range chunk {
			writef("{%q, %s}, ", r, partitions(t.partitions[r]))
		}
		writef("\n")
	}
	writef("}\n")
	keys := codeSlots(regions, 3)
	byRank := make([]string, len(keys))
	for i, k := range keys {
		byRank[rank(keys, k)] = regions[i]
	}
	writef("\n// partitionRegions ranks the slots of the regions of regionPartitions,\n" +
		"// and packedPartitions holds their partitions in the order of their ranks.\n")
	writef("var partitionRegions = %s\n", slotIndex(keys))
	writef("\nvar packedPartitions = [...]uint64{\n")
	for chunk := range slices.Chunk(byRank, 3) {
		for _, r := range chunk {
			writef("%s, ", partitions(t.partitions[r]))
		}
		writef("// %s\n", strings.Join(chunk, ", "))
	}
	writef("}\n")

	writef("\n// paradigmLocales holds the paradigm locales, which win ties.\n")
	writef("var paradigmLocales = []languageID{\n")
	for _, id := range t.paradigms {
		writef("%s,\n", strings.TrimPrefix(id.literal(), "languageID"))
	}
	writef("}\n")
}
