package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/bits"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/zonehook"
	"github.com/romshark/cldr/locale"
)

// ModelZoneNames holds the [zone names] of a locale that differ from those
// of its [parent locale], and the names of the regions of zones.
//
// [zone names]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Names
// [parent locale]: https://www.unicode.org/reports/tr35/#Parent_Locales
type ModelZoneNames struct {
	// RegionFormat is the generic location format, such as {0} Time.
	RegionFormat string `json:"regionFormat"`
	// FallbackFormat is the partial location format, such as {1} ({0}),
	// where {0} is the location and {1} the name of the metazone.
	FallbackFormat string                      `json:"fallbackFormat"`
	Metazones      map[string]ModelNameSet     `json:"metazones"`
	Zones          map[string]ModelZoneNameSet `json:"zones"`
	Regions        map[string]string           `json:"regions"`
}

// ModelNameSet holds the long and short names of a metazone or zone.
type ModelNameSet struct {
	Long  ModelNameTypes `json:"long"`
	Short ModelNameTypes `json:"short"`
}

// ModelNameTypes holds the generic, standard and daylight names, such as
// Pacific Time, Pacific Standard Time and Pacific Daylight Time.
type ModelNameTypes struct {
	Generic  string `json:"generic"`
	Standard string `json:"standard"`
	Daylight string `json:"daylight"`
}

// ModelZoneNameSet holds the names and the exemplar city of a zone.
type ModelZoneNameSet struct {
	ModelNameSet
	ExemplarCity string `json:"exemplarCity"`
}

// ModelMetaZones holds the [metazones] of zones over time, and the golden zone
// of each metazone, for the world and for some regions.
//
// [metazones]: https://www.unicode.org/reports/tr35/tr35-dates.html#Metazones
type ModelMetaZones struct {
	Supplemental struct {
		MetaZones struct {
			MetazoneInfo struct {
				Timezone ModelUsages `json:"timezone"`
			} `json:"metazoneInfo"`
			Metazones []struct {
				MapZone struct {
					Metazone  string `json:"_other"`
					Zone      string `json:"_type"`
					Territory string `json:"_territory"`
				} `json:"mapZone"`
			} `json:"metazones"`
		} `json:"metaZones"`
	} `json:"supplemental"`
}

// ModelUsages maps zones to the metazones that they use, which cldr-json
// nests by the parts of the zone IDs, such as America then Los_Angeles.
type ModelUsages map[string][]ModelUsage

// ModelUsage is a metazone that a zone uses from one UTC time to another,
// such as 1971-10-31 02:00. As in ICU, a missing From is 1970 and a missing
// To 9999. The standard and daylight offsets, such as +00 and +01 for
// Europe/Dublin, tell daylight time where tz data has negative DST.
type ModelUsage struct {
	Metazone  string `json:"_mzone"`
	From      string `json:"_from"`
	To        string `json:"_to"`
	StdOffset string `json:"_stdOffset"`
	DstOffset string `json:"_dstOffset"`
}

func (u *ModelUsages) UnmarshalJSON(data []byte) error {
	*u = make(ModelUsages)
	return u.add("", data)
}

// add adds the usages of data, whose zone IDs start with prefix.
func (u ModelUsages) add(prefix string, data []byte) error {
	if data = bytes.TrimSpace(data); len(data) > 0 && data[0] == '[' {
		var list []struct {
			Usage ModelUsage `json:"usesMetazone"`
		}
		if err := json.Unmarshal(data, &list); err != nil {
			return err
		}
		for _, x := range list {
			u[prefix] = append(u[prefix], x.Usage)
		}
		return nil
	}
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(data, &parts); err != nil {
		return err
	}
	for k, v := range parts {
		if err := u.add(path.Join(prefix, k), v); err != nil {
			return err
		}
	}
	return nil
}

// ModelPrimaryZones maps regions with several zones to the one
// that the generic location format names by the region, such as DE
// to Europe/Berlin.
type ModelPrimaryZones struct {
	Supplemental struct {
		PrimaryZones map[string]string `json:"primaryZones"`
	} `json:"supplemental"`
}

// ModelTimeZoneKeys maps the [BCP 47 keys] of zones, such as uslax,
// to their IDs. Its strings describe the key tz itself.
//
// [BCP 47 keys]: https://www.unicode.org/reports/tr35/#Time_Zone_Identifiers
type ModelTimeZoneKeys struct {
	Keyword struct {
		U struct {
			TZ map[string]json.RawMessage `json:"tz"`
		} `json:"u"`
	} `json:"keyword"`
}

// ModelTimeZoneKey holds the IDs of a zone, the CLDR ID first, such as
// Asia/Calcutta Asia/Kolkata. IANA is set where the IANA ID isn't the first,
// and Region where the region may differ from the first two letters of the key.
type ModelTimeZoneKey struct {
	Alias      string `json:"_alias"`
	IANA       string `json:"_iana"`
	Region     string `json:"_region"`
	Deprecated bool   `json:"_deprecated"`
}

// unknownZone is the zone that ICU names zones it doesn't know by.
const unknownZone = "Etc/Unknown"

// The types of names of a metazone or zone, in the order of their keys.
const (
	longGeneric = iota
	longStandard
	longDaylight
	shortGeneric
	shortStandard
	shortDaylight
	exemplarCity // Of zones only.
)

// zoneData mirrors the zone of package zonenames.
type zoneData struct {
	key         string // The BCP 47 ID, such as uslax.
	id, iana    string
	ids         []string // The CLDR ID and its aliases.
	region      string   // "" for none.
	regionName  int      // Index of region in zoneTables.regions, or -1.
	usages      []usageData
	primary     bool
	derivedCity string // The exemplar city that ICU derives from the ID.
}

// usageData mirrors the usage of package zonenames.
type usageData struct {
	from, to uint32
	std, dst int16
	metazone int
	hinted   bool
}

// zoneTables holds the zones, metazones and regions, sorted, with the keys
// of their names.
type zoneTables struct {
	zones     []zoneData
	zoneIndex map[string]int // Index in zones by CLDR ID or alias.
	aliases   []string
	metazones []string
	mzIndex   map[string]int
	regions   []string // The regions with zones.
	// goldens holds the golden zones of each metazone, that of 001 first,
	// with their regions.
	goldens [][]golden
}

type golden struct {
	zone   int
	region string
}

// The keys of names start with those of the metazones, then come
// those of the zones, the regions and the two patterns.
func (z *zoneTables) metazoneKey(m, typ int) int { return m*exemplarCity + typ }

func (z *zoneTables) firstZoneKey() int {
	return len(z.metazones) * exemplarCity
}

func (z *zoneTables) zoneKey(i, typ int) int {
	return z.firstZoneKey() + i*(exemplarCity+1) + typ
}
func (z *zoneTables) firstRegionKey() int { return z.zoneKey(len(z.zones), 0) }
func (z *zoneTables) regionFormatKey() int {
	return z.firstRegionKey() + len(z.regions)
}
func (z *zoneTables) fallbackFormatKey() int { return z.regionFormatKey() + 1 }
func (z *zoneTables) keys() int              { return z.fallbackFormatKey() + 1 }

// newZoneTables returns the zones of keys, with the metazones and primary
// zones of meta and primary.
func newZoneTables(
	keys *ModelTimeZoneKeys, meta *ModelMetaZones, primary *ModelPrimaryZones,
) (*zoneTables, error) {
	z := &zoneTables{zoneIndex: make(map[string]int), mzIndex: make(map[string]int)}
	for _, k := range slices.Sorted(maps.Keys(keys.Keyword.U.TZ)) {
		raw := keys.Keyword.U.TZ[k]
		if bytes.HasPrefix(bytes.TrimSpace(raw), []byte(`"`)) {
			continue // A description of the key tz.
		}
		var key ModelTimeZoneKey
		if err := json.Unmarshal(raw, &key); err != nil {
			return nil, fmt.Errorf("zone key %s: %w", k, err)
		}
		if key.Deprecated {
			continue
		}
		ids := strings.Fields(key.Alias)
		if len(ids) == 0 {
			return nil, fmt.Errorf("zone key %s without IDs", k)
		}
		d := zoneData{key: k, id: ids[0], iana: cmp.Or(key.IANA, ids[0]), ids: ids}
		// As in ICU, zones without a region have IDs of one part, or start with Etc/.
		if strings.Contains(d.id, "/") && !strings.HasPrefix(d.id, "Etc/") {
			d.region = cmp.Or(key.Region, strings.ToUpper(k[:min(2, len(k))]))
			if zonehook.Region(d.region) == 0 {
				return nil, fmt.Errorf("zone %s: invalid region %q", d.id, d.region)
			}
			d.derivedCity = strings.ReplaceAll(d.id[strings.LastIndexByte(d.id, '/')+1:],
				"_", " ")
		}
		z.zones = append(z.zones, d)
		z.aliases = append(z.aliases, ids...)
	}
	slices.SortFunc(z.zones, func(a, b zoneData) int {
		return strings.Compare(a.id, b.id)
	})
	for i, d := range z.zones {
		for _, id := range d.ids {
			if _, ok := z.zoneIndex[id]; ok {
				return nil, fmt.Errorf("zone ID %s twice", id)
			}
			z.zoneIndex[id] = i
		}
	}
	slices.Sort(z.aliases)
	for _, x := range meta.Supplemental.MetaZones.Metazones {
		if _, ok := z.mzIndex[x.MapZone.Metazone]; !ok {
			z.mzIndex[x.MapZone.Metazone] = -1
		}
	}
	z.metazones = slices.Sorted(maps.Keys(z.mzIndex))
	for i, m := range z.metazones {
		z.mzIndex[m] = i
	}
	if len(z.metazones) > 1<<8 || len(z.aliases) > 1<<16 {
		return nil, errors.New("too many metazones or zone IDs")
	}
	z.goldens = make([][]golden, len(z.metazones))
	for _, x := range meta.Supplemental.MetaZones.Metazones {
		m, g := x.MapZone, golden{region: x.MapZone.Territory}
		i, ok := z.zoneIndex[m.Zone]
		if !ok || z.zones[i].id != m.Zone {
			return nil, fmt.Errorf("golden zone %s of %s isn't a CLDR ID",
				m.Zone, m.Metazone)
		}
		g.zone = i
		goldens := &z.goldens[z.mzIndex[m.Metazone]]
		switch {
		case g.region == "001":
			g.region = ""
			*goldens = slices.Insert(*goldens, 0, g)
		case zonehook.Region(g.region) == 0:
			return nil, fmt.Errorf("golden zone %s of %s: invalid region %q",
				m.Zone, m.Metazone, g.region)
		default:
			*goldens = append(*goldens, g)
		}
	}
	isWorld := func(g golden) bool { return g.region == "" }
	for i, goldens := range z.goldens {
		if len(goldens) == 0 || !isWorld(goldens[0]) ||
			slices.ContainsFunc(goldens[1:], isWorld) {
			return nil, fmt.Errorf("metazone %s without one golden zone for 001",
				z.metazones[i])
		}
		slices.SortFunc(goldens[1:], func(a, b golden) int {
			return strings.Compare(a.region, b.region)
		})
	}
	usages := meta.Supplemental.MetaZones.MetazoneInfo.Timezone
	for _, id := range slices.Sorted(maps.Keys(usages)) {
		i, ok := z.zoneIndex[id]
		if !ok || z.zones[i].id != id {
			return nil, fmt.Errorf("metazones of %s, which isn't a CLDR ID", id)
		}
		for _, u := range usages[id] {
			d, err := z.usage(u)
			if err != nil {
				return nil, fmt.Errorf("metazones of %s: %w", id, err)
			}
			z.zones[i].usages = append(z.zones[i].usages, d)
		}
		if len(z.zones[i].usages) > 1<<8 {
			return nil, fmt.Errorf("too many metazones of %s", id)
		}
	}
	// As in ICU, the generic location format names a region for its only zone,
	// or for its primary zone.
	zonesOf := make(map[string]int)
	for _, d := range z.zones {
		if d.region != "" {
			zonesOf[d.region]++
		}
	}
	regions := make(map[string]bool)
	for i := range z.zones {
		d := &z.zones[i]
		if d.region != "" {
			d.primary = zonesOf[d.region] == 1
			regions[d.region] = true
		}
	}
	for region, id := range primary.Supplemental.PrimaryZones {
		i, ok := z.zoneIndex[id]
		if !ok || z.zones[i].region != region {
			return nil, fmt.Errorf("primary zone %s of %s isn't in the region",
				id, region)
		}
		z.zones[i].primary = true
	}
	z.regions = slices.Sorted(maps.Keys(regions))
	for i := range z.zones {
		z.zones[i].regionName = -1
		if r, ok := slices.BinarySearch(z.regions, z.zones[i].region); ok {
			z.zones[i].regionName = r
		}
	}
	if z.keys() > 1<<16 {
		return nil, errors.New("too many keys of zone names")
	}
	return z, nil
}

// usage converts u for package zonenames.
func (z *zoneTables) usage(u ModelUsage) (usageData, error) {
	m, ok := z.mzIndex[u.Metazone]
	if !ok {
		return usageData{}, fmt.Errorf("unknown metazone %q", u.Metazone)
	}
	d := usageData{metazone: m, from: 0, to: math.MaxUint32}
	var err error
	if u.From != "" {
		if d.from, err = minutes(u.From); err != nil {
			return usageData{}, err
		}
	}
	if u.To != "" {
		if d.to, err = minutes(u.To); err != nil {
			return usageData{}, err
		}
	}
	if d.from >= d.to {
		return usageData{}, fmt.Errorf("%s from %s to %s", u.Metazone, u.From, u.To)
	}
	if u.StdOffset != "" || u.DstOffset != "" {
		d.hinted = true
		if d.std, err = offsetMinutes(u.StdOffset); err != nil {
			return usageData{}, err
		}
		if d.dst, err = offsetMinutes(u.DstOffset); err != nil {
			return usageData{}, err
		}
	}
	return d, nil
}

// minutes returns the minutes since 1970 of s, a UTC time such as
// 1971-10-31 02:00. As ICU does, it rounds seconds up to a minute.
func minutes(s string) (uint32, error) {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04:05", s)
	}
	m := (t.Unix() + 59) / 60
	if err != nil || t.Unix() < 0 || m >= math.MaxUint32 {
		return 0, fmt.Errorf("invalid time %q", s)
	}
	return uint32(m), nil
}

// offsetMinutes returns the minutes of s, an offset such as +01 or -03:30.
func offsetMinutes(s string) (int16, error) {
	t, err := time.Parse("-07", s)
	if err != nil {
		t, err = time.Parse("-07:00", s)
	}
	if err != nil {
		return 0, fmt.Errorf("invalid offset %q", s)
	}
	_, offset := t.Zone()
	return int16(offset / 60), nil
}

// icuAbsentNames holds, by locale, the metazones whose short names
// the CLDR XML marks as absent with ∅∅∅, so that they aren't inherited.
// cldr-json leaves them out instead, as if they were inherited.
var icuAbsentNames = map[string][]string{
	"en-001": northAmerican, "en-AE": northAmerican, "en-JP": northAmerican,
	"en-MH": northAmerican, "en-MP": northAmerican,
	"es-419": {"Europe_Central", "Europe_Eastern", "Europe_Western", "GMT"},
	"nl-AW":  european, "nl-BQ": european, "nl-CW": european, "nl-SR": european,
	"nl-SX": european,
	"pt-AO": portuguese, "pt-CV": portuguese, "pt-GQ": portuguese, "pt-GW": portuguese,
	"pt-MO": portuguese, "pt-MZ": portuguese, "pt-ST": portuguese, "pt-TL": portuguese,
	"pt-PT": {"Acre", "Amazon", "Brasilia"},
	"qu-BO": {"Peru"}, "qu-EC": {"Peru"},
	"ta-MY": {"India"}, "ta-SG": {"India"},
}

var (
	northAmerican = []string{
		"Alaska", "America_Central", "America_Eastern", "America_Mountain",
		"America_Pacific", "Atlantic", "Hawaii", "Hawaii_Aleutian",
	}
	european   = []string{"Europe_Central", "Europe_Eastern", "Europe_Western"}
	portuguese = append([]string{"Azores"}, european...)
)

// icuMissingStandard holds the metazones whose long standard names ICU lacks.
// cldr-json resolves an alias of the CLDR XML to that of GMT, such as
// Greenwich Mean Time.
var icuMissingStandard = []string{"British", "Irish"}

// zoneLocale holds the names of a locale that differ from those it inherits,
// sorted by key. An empty name hides the one it would inherit.
type zoneLocale struct {
	key    string
	parent int // Index in the locales, which start with the root locale.
	keys   []int
	names  []string
}

// flatten returns the names of n by key, without those that ICU lacks,
// and with empty names for those that ICU hides in the locale k.
func (n *ModelZoneNames) flatten(k string, z *zoneTables) (map[int]string, error) {
	m := make(map[int]string)
	set := func(key int, s string) error {
		if strings.ContainsAny(s, "{}") {
			return fmt.Errorf("name %q has braces", s)
		}
		if s != "" {
			m[key] = s
		}
		return nil
	}
	setAll := func(base int, s *ModelNameSet) error {
		for i, name := range [...]string{
			s.Long.Generic, s.Long.Standard, s.Long.Daylight,
			s.Short.Generic, s.Short.Standard, s.Short.Daylight,
		} {
			if err := set(base+i, name); err != nil {
				return err
			}
		}
		return nil
	}
	for id, s := range n.Metazones {
		i, ok := z.mzIndex[id]
		if !ok {
			return nil, fmt.Errorf("names of unknown metazone %s", id)
		}
		if err := setAll(z.metazoneKey(i, 0), &s); err != nil {
			return nil, err
		}
	}
	for id, s := range n.Zones {
		// Package datetime holds the exemplar city of Etc/Unknown, its only name,
		// which VVV writes for zones without one.
		if id == unknownZone {
			continue
		}
		i, ok := z.zoneIndex[id]
		if !ok || z.zones[i].id != id {
			return nil, fmt.Errorf("names of %s, which isn't a CLDR ID", id)
		}
		if err := setAll(z.zoneKey(i, 0), &s.ModelNameSet); err != nil {
			return nil, err
		}
		if err := set(z.zoneKey(i, exemplarCity), s.ExemplarCity); err != nil {
			return nil, err
		}
	}
	for region, name := range n.Regions {
		i, ok := slices.BinarySearch(z.regions, region)
		if !ok {
			return nil, fmt.Errorf("name of region %s without zones", region)
		}
		if err := set(z.firstRegionKey()+i, name); err != nil {
			return nil, err
		}
	}
	for _, f := range [...]struct {
		pattern string
		key     int
		args    string
	}{
		{n.RegionFormat, z.regionFormatKey(), "{0}"},
		{n.FallbackFormat, z.fallbackFormatKey(), "{0}{1}"},
	} {
		if f.pattern == "" {
			continue
		}
		rest, ok := f.pattern, true
		for i := 0; ok && i < len(f.args); i += 3 {
			var before, after string
			before, after, ok = strings.Cut(rest, f.args[i:i+3])
			rest = before + after
		}
		if !ok || strings.ContainsAny(rest, "{}") {
			return nil, fmt.Errorf("pattern %q lacks %s or has other braces",
				f.pattern, f.args)
		}
		m[f.key] = f.pattern
	}
	for _, id := range icuMissingStandard {
		if i, ok := z.mzIndex[id]; ok {
			delete(m, z.metazoneKey(i, longStandard))
		}
	}
	for _, id := range icuAbsentNames[k] {
		i, ok := z.mzIndex[id]
		if !ok {
			return nil, fmt.Errorf("absent names of unknown metazone %s", id)
		}
		for typ := shortGeneric; typ <= shortDaylight; typ++ {
			m[z.metazoneKey(i, typ)] = ""
		}
	}
	return m, nil
}

// zoneLocales returns the locales that have names of their own, and the index
// of the locale of each key of names. tags maps the tags of the locales
// to their keys.
func zoneLocales(
	names map[string]ModelZoneNames, tags map[string]string, z *zoneTables,
) ([]zoneLocale, map[string]int, error) {
	if _, ok := names["und"]; !ok {
		return nil, nil, errors.New("no zone names of the root locale und")
	}
	own := make(map[string]map[int]string, len(names))
	for k, n := range names {
		m, err := n.flatten(k, z)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", k, err)
		}
		own[k] = m
	}
	for k := range icuAbsentNames {
		if _, ok := own[k]; !ok {
			return nil, nil, fmt.Errorf("absent names of unknown locale %s", k)
		}
	}
	resolved := make(map[string]map[int]string, len(own))
	var resolve func(k string) map[int]string
	resolve = func(k string) map[int]string {
		if r, ok := resolved[k]; ok {
			return r
		}
		r := make(map[int]string)
		if k != "und" {
			maps.Copy(r, resolve(parents(k, tags)[1]))
		}
		maps.Copy(r, own[k])
		resolved[k] = r
		return r
	}
	// inherited returns the name of key that a locale inherits from names r.
	// An exemplar city defaults to the one that ICU derives from the ID.
	inherited := func(r map[int]string, key int) string {
		if s, ok := r[key]; ok {
			return s
		}
		if i := key - z.firstZoneKey(); i >= 0 && key < z.firstRegionKey() &&
			i%(exemplarCity+1) == exemplarCity {
			return z.zones[i/(exemplarCity+1)].derivedCity
		}
		return ""
	}
	locales := []zoneLocale{{key: "und"}}
	index := map[string]int{"und": 0}
	// The root locale comes first, and each locale after its parents.
	sorted := slices.SortedFunc(maps.Keys(names), func(a, b string) int {
		return cmp.Or(cmp.Compare(len(parents(a, tags)), len(parents(b, tags))),
			strings.Compare(a, b))
	})
	for _, k := range sorted {
		var parent map[int]string
		p := -1
		if k != "und" {
			pk := parents(k, tags)[1]
			parent, p = resolve(pk), index[pk]
		}
		l := zoneLocale{key: k, parent: max(p, 0)}
		r := resolve(k)
		for _, key := range slices.Sorted(maps.Keys(r)) {
			if s := r[key]; s != inherited(parent, key) {
				l.keys = append(l.keys, key)
				l.names = append(l.names, s)
			}
		}
		if k == "und" {
			locales[0] = l
			continue
		}
		if len(l.keys) == 0 {
			index[k] = l.parent
			continue
		}
		index[k] = len(locales)
		locales = append(locales, l)
	}
	if len(locales) > 1<<16 {
		return nil, nil, errors.New("too many locales of zone names")
	}
	return locales, index, nil
}

// An entry of package zonenames holds the offset of a name in names
// and its length, in these numbers of bits.
const (
	zoneEntryOffsetBits = 22
	zoneEntryLengthBits = 32 - zoneEntryOffsetBits
)

// writeZones writes the source of package zonenames. ids holds the tags
// of localeIDs of package datetime in order, and tags maps the tags
// of the locales to their keys.
func writeZones(
	b *bytes.Buffer, version string, names map[string]ModelZoneNames, z *zoneTables,
	ids []string, tags map[string]string,
) error {
	locales, index, err := zoneLocales(names, tags, z)
	if err != nil {
		return err
	}
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/gendatetime. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", version)
	writef("package zonenames\n\n")
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	var all []string
	for _, l := range locales {
		all = append(all, l.names...)
	}
	packed, offsets, err := gen.Pack(all)
	if err != nil {
		return err
	}
	if len(packed) > 1<<zoneEntryOffsetBits {
		return errors.New("zone names too long for the offsets of entries")
	}
	writef("const names = %s\n\n", gen.LongString(packed))

	writef("var entries = [...]uint32{\n")
	for _, l := range locales {
		for _, s := range l.names {
			if len(s) >= 1<<zoneEntryLengthBits {
				return fmt.Errorf("%s: zone name %q too long", l.key, s)
			}
			writef("%d,", offsets[s]<<zoneEntryLengthBits|len(s))
		}
		if len(l.names) > 0 {
			writef("\n")
		}
	}
	writef("}\n\n")

	// A locale marks its keys in a bitmap, with the number of keys before
	// each word, where that takes fewer bytes than listing them.
	words := (z.keys() + 63) / 64
	dense := func(l *zoneLocale) bool { return 2*len(l.keys) > words*(8+2) }

	writef("var keys = [...]uint16{\n")
	for _, l := range locales {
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
	for _, l := range locales {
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
		writef("%#x,", w)
		if i%words == words-1 {
			writef("\n")
		}
	}
	writef("}\n\n")
	writef("var ranks = [...]uint16{\n")
	for i, r := range ranks {
		if r >= 1<<16 {
			return errors.New("too many zone names for the ranks")
		}
		writef("%d,", r)
		if i%words == words-1 {
			writef("\n")
		}
	}
	writef("}\n\n")

	writef("var locales = [...]localeData{\n")
	first, sparse, denseWords := 0, 0, 0
	for _, l := range locales {
		keys := sparse
		if dense(&l) {
			keys = denseWords
			denseWords += words
		} else {
			sparse += len(l.keys)
		}
		writef("{first: %d, keys: %d, n: %d, parent: %d, dense: %t}, // %s\n",
			first, keys, len(l.keys), l.parent, dense(&l), l.key)
		first += len(l.keys)
	}
	writef("}\n\n")

	// The names and region of each tag of package datetime.
	writef("var localesByID = [...]uint16{\n")
	likely := gen.LikelyTags(maps.Keys(tags))
	for _, tag := range ids {
		t, ok := likely[tag]
		if !ok {
			t = locale.MustParse(tag)
		}
		k := tags[t.String()]
		for k == "" {
			t = t.Parent()
			k = tags[t.String()]
		}
		writef("%d, // %s\n", index[k], tag)
	}
	writef("}\n\n")
	writef("var regionsByID = [...]uint16{\n")
	for i, tag := range ids {
		t := locale.MustParse(tag)
		region := cmp.Or(t.Region(), t.Maximize().Region())
		writef("%d,", zonehook.Region(region))
		if i%16 == 15 {
			writef("\n")
		}
	}
	writef("\n}\n\n")

	writef("const (\n")
	writef("firstZoneKey = %d\n", z.firstZoneKey())
	writef("firstRegionKey = %d\n", z.firstRegionKey())
	writef("regionFormatKey = %d\n", z.regionFormatKey())
	writef("fallbackFormatKey = %d\n", z.fallbackFormatKey())
	writef(")\n\n")

	table, err := phash.New(z.aliases)
	if err != nil {
		return err
	}
	at := make(map[string]int, table.Len())
	for i := range table.Len() {
		at[table.Key(i)] = i
	}
	writef("var zoneIDs = %#v\n\n", table)
	writef("var zonesByID = [...]uint16{\n")
	for i := range table.Len() {
		writef("%d, // %s\n", z.zoneIndex[table.Key(i)], table.Key(i))
	}
	writef("}\n\n")

	var shortIDs strings.Builder
	for _, d := range z.zones {
		shortIDs.WriteString(d.key)
	}
	writef("const shortIDs = %s\n\n", gen.LongString(shortIDs.String()))

	writef("var zones = [...]zone{\n")
	first = 0
	short := 0
	for _, d := range z.zones {
		iana, ok := at[d.iana]
		if !ok {
			return fmt.Errorf("zone %s: IANA ID %s isn't an alias", d.id, d.iana)
		}
		writef("{id: %d, iana: %d, short: %d, region: %d, regionName: %d, "+
			"usages: %d, n: %d, primary: %t}, // %s %s\n",
			at[d.id], iana, short, zonehook.Region(d.region), max(d.regionName, 0),
			first, len(d.usages), d.primary, d.id, d.key)
		first += len(d.usages)
		short += len(d.key)
	}
	writef("}\n\n")

	writef("var usages = [...]usage{\n")
	for _, d := range z.zones {
		for _, u := range d.usages {
			writef("{from: %d, to: %d, metazone: %d", u.from, u.to, u.metazone)
			if u.hinted {
				writef(", std: %d, dst: %d, hinted: true", u.std, u.dst)
			}
			writef("}, // %s %s\n", d.id, z.metazones[u.metazone])
		}
	}
	writef("}\n\n")

	writef("var goldens = [...]golden{\n")
	first = 0
	var starts []int
	for m, goldens := range z.goldens {
		starts = append(starts, first)
		for _, g := range goldens {
			writef("{zone: %d, region: %d}, // %s %s\n", g.zone,
				zonehook.Region(g.region), z.metazones[m], cmp.Or(g.region, "001"))
		}
		first += len(goldens)
	}
	writef("}\n\n")
	writef("// metazoneGoldens holds the index of the first golden zone " +
		"of each metazone.\n")
	writef("var metazoneGoldens = [...]uint16{\n")
	for i, s := range append(starts, first) {
		writef("%d,", s)
		if i%16 == 15 {
			writef("\n")
		}
	}
	writef("\n}\n")
	return nil
}
