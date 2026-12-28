// Package zonenames adds the [zone names] of CLDR to package datetime,
// such as Pacific Standard Time for America/Los_Angeles in English.
// Import it for its side effect:
//
//	import _ "github.com/romshark/cldr/datetime/zonenames"
//
// The fields z, v and V then write zones as ICU 79 does:
//
//	la, _ := time.LoadLocation("America/Los_Angeles")
//	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, la)
//	en := locale.MustParse("en")
//	datetime.Time(en, datetime.Full).Format(t) // 3:04:05 PM Pacific Standard Time
//	datetime.Time(en, datetime.Long).Format(t) // 3:04:05 PM PST
//
// z writes the specific name, such as Pacific Standard Time or PST, and v the
// generic one, such as Pacific Time or PT. Without a name, z writes the
// [localized GMT format], such as GMT+1 for Europe/Berlin in en, and v the
// [generic location format], such as Germany Time. V writes the [BCP 47 ID]
// of a zone, such as uslax, VVV its exemplar city, such as Los Angeles,
// and VVVV its generic location format.
//
// A zone is found by the name of its [time.Location], a CLDR ID or alias such
// as Asia/Kolkata. Some abbreviations are IDs too, such as EST and CET.
// They name a [time.FixedZone] only at their standard offset, which is UTC-5 for EST.
// Other zones have no names, and the fields write them as package datetime does
// without zonenames. For [time.Local], whose name is Local unless the TZ
// environment variable names a zone, zonenames takes the zone that /etc/localtime
// links to. As in ICU, the summer time of Europe/Dublin is daylight time,
// though Go's tz data has negative DST in winter.
//
// The names add about 3 MB to a binary.
//
// [zone names]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Names
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [generic location format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [BCP 47 ID]: https://www.unicode.org/reports/tr35/#Time_Zone_Identifiers
package zonenames

import (
	"math/bits"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/zonehook"
)

func init() { zonehook.Name = name }

// localeData holds the names of a locale that differ from those it inherits.
// A dense locale marks their keys in a bitmap, with the number of keys before
// each word in [ranks].
type localeData struct {
	first  uint32 // Index of its first name in [entries].
	keys   uint32 // Index in [keys], or in [bitmaps] if dense.
	n      uint16 // Number of names.
	parent uint16 // Index in [locales]. The root locale is at 0.
	dense  bool
}

// An entry holds the offset of a name in [names] and its length,
// as offset<<entryLengthBits | length.
const entryLengthBits = 10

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

func metazoneKey(m uint8, typ int) uint16 { return uint16(m)*exemplarCity + uint16(typ) }

func zoneKey(z uint16, typ int) uint16 {
	return firstZoneKey + z*(exemplarCity+1) + uint16(typ)
}

// zone is a CLDR zone, such as America/Los_Angeles.
type zone struct {
	// Indexes in [zoneIDs]. CLDR keeps old IDs, such as Asia/Calcutta
	// for Asia/Kolkata.
	id, iana   uint16
	short      uint16 // Offset of its BCP 47 ID in [shortIDs], up to that of the next.
	region     uint16 // As [zonehook.Region] codes it, or 0 for none.
	regionName uint16 // Key of the name of its region, after [firstRegionKey].
	usages     uint16 // Index of its first usage in [usages].
	n          uint8  // Number of usages.
	primary    bool   // The generic location format names its region, not a city.
}

// usage is a metazone that a zone uses from one time to another,
// in minutes since 1970 UTC.
type usage struct {
	from, to uint32
	std, dst int16 // If hinted, the offsets in minutes.
	metazone uint8
	hinted   bool
}

// golden is the zone that a metazone stands for in a region, such as
// America/Los_Angeles for America_Pacific in 001.
type golden struct {
	zone   uint16
	region uint16 // As [zonehook.Region] codes it, or 0 for 001.
}

// name is [zonehook.Name].
func name(id, region uint16, t time.Time, c byte, n int) (pattern, a0, a1 string) {
	z, ok := zoneOf(t)
	if !ok {
		return "", "", ""
	}
	l := locale(localesByID[id])
	if region == 0 {
		region = regionsByID[id]
	}
	switch {
	case c == 'z':
		return l.specific(z, t, n < 4), "", ""
	case c == 'V' && n == 1:
		return shortID(z), "", ""
	case c == 'V' && n == 3:
		return l.city(z), "", ""
	case c == 'V':
		return l.genericLocation(z)
	}
	long := n == 4
	if pattern, a0, a1 = l.genericNonLocation(z, t, long, region); pattern != "" {
		return pattern, a0, a1
	}
	return l.genericLocation(z)
}

// zoneOf returns the index in [zones] of the zone of t.
func zoneOf(t time.Time) (uint16, bool) {
	id := zonehook.ID(t.Location())
	i, ok := phash.Find(&zoneIDs, id)
	if !ok || isAbbreviation(id, t) {
		return 0, false
	}
	return zonesByID[i], true
}

// isAbbreviation reports whether t is in a fixed zone whose name id is the
// abbreviation of another zone than the one with that ID, such as EST
// for Eastern Standard Time in Australia.
func isAbbreviation(id string, t time.Time) bool {
	var hours int // The standard offset of the zone with the ID.
	switch id {
	case "GMT", "UCT", "UTC", "WET":
	case "CET", "MET":
		hours = 1
	case "EET":
		hours = 2
	case "EST":
		hours = -5
	case "MST":
		hours = -7
	case "HST":
		hours = -10
	default:
		return false
	}
	if _, offset := t.Zone(); offset == hours*3600 {
		return false
	}
	// Zones of the tz database with other offsets have transitions.
	start, end := t.ZoneBounds()
	return start.IsZero() && end.IsZero()
}

// shortID returns the BCP 47 ID of zone z, such as uslax.
func shortID(z uint16) string {
	end := uint16(len(shortIDs))
	if int(z)+1 < len(zones) {
		end = zones[z+1].short
	}
	return shortIDs[zones[z].short:end]
}

// locale is an index in [locales].
type locale uint16

// get returns the name of key in l, inherited if l lacks it, or "" if none.
func (l locale) get(key uint16) string {
	for i := uint16(l); ; {
		d := &locales[i]
		if j, ok := d.find(key); ok {
			e := entries[d.first+j]
			offset := e >> entryLengthBits
			return names[offset : offset+e&(1<<entryLengthBits-1)]
		}
		if i == 0 {
			return ""
		}
		i = d.parent
	}
}

// find returns the index of the name of key among those of l,
// and reports whether l has one.
func (l *localeData) find(key uint16) (uint32, bool) {
	if !l.dense {
		j, ok := slices.BinarySearch(keys[l.keys:l.keys+uint32(l.n)], key)
		return uint32(j), ok
	}
	w := l.keys + uint32(key/64)
	word, bit := bitmaps[w], uint64(1)<<(key%64)
	return uint32(ranks[w]) + uint32(bits.OnesCount64(word&(bit-1))), word&bit != 0
}

// specific returns the specific name of zone z at t, such as Pacific Standard
// Time, or PST if short, as ICU's TimeZoneFormat::formatSpecific does.
func (l locale) specific(z uint16, t time.Time, short bool) string {
	typ := longStandard
	if daylight(z, t) {
		typ = longDaylight
	}
	if short {
		typ += shortGeneric
	}
	if s := l.get(zoneKey(z, typ)); s != "" {
		return s
	}
	if u, ok := usageAt(z, t); ok {
		return l.get(metazoneKey(usages[u].metazone, typ))
	}
	return ""
}

// genericNonLocation returns the generic name of zone z at t, such as Pacific
// Time, as ICU's TZGNCore::formatGenericNonLocationName does. Without daylight
// time within [dstRange], that's the standard name, such as India Standard Time.
// If the golden zone of the metazone for region differs at the same wall time,
// it's the [partial location format], such as Central Time (Knox, Indiana).
//
// [partial location format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
func (l locale) genericNonLocation(
	z uint16, t time.Time, long bool, region uint16,
) (pattern, a0, a1 string) {
	generic := shortGeneric
	if long {
		generic = longGeneric
	}
	if s := l.get(zoneKey(z, generic)); s != "" {
		return s, "", ""
	}
	u, ok := usageAt(z, t)
	if !ok {
		return "", "", ""
	}
	m := usages[u].metazone
	mzName := l.get(metazoneKey(m, generic))
	if !daylight(z, t) && !daylightNear(z, t) {
		std := l.get(zoneKey(z, generic+1))
		if std == "" {
			std = l.get(metazoneKey(m, generic+1))
		}
		// ICU goes on with the generic name if the standard one equals it,
		// ignoring case.
		if std != "" && !strings.EqualFold(std, mzName) {
			return std, "", ""
		}
	}
	if mzName == "" {
		return "", "", ""
	}
	if g := goldenZone(m, region); g != z && offsetsDiffer(z, g, t) {
		return l.get(fallbackFormatKey), l.partialLocation(z, m), mzName
	}
	return mzName, "", ""
}

// partialLocation returns the location of zone z in the partial location format
// for metazone m: the name of its region if z is the golden zone of m there,
// else its exemplar city, else its ID.
func (l locale) partialLocation(z uint16, m uint8) string {
	d := &zones[z]
	if d.region != 0 && goldenZone(m, d.region) == z {
		return l.region(z)
	}
	if s := l.city(z); s != "" {
		return s
	}
	return zoneIDs.Key(int(d.id))
}

// genericLocation returns the [generic location format] of zone z, such as
// Germany Time, or "" for a zone without a region.
//
// [generic location format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
func (l locale) genericLocation(z uint16) (pattern, a0, a1 string) {
	d := &zones[z]
	if d.region == 0 {
		return "", "", ""
	}
	location := l.city(z)
	if d.primary {
		location = l.region(z)
	}
	return l.get(regionFormatKey), location, ""
}

// region returns the name of the region of zone z, or its code if none,
// as ICU does.
func (l locale) region(z uint16) string {
	if s := l.get(firstRegionKey + zones[z].regionName); s != "" {
		return s
	}
	r := zones[z].region - 1
	return string([]byte{'A' + byte(r/26), 'A' + byte(r%26)})
}

// city returns the exemplar city of zone z. As in ICU, a zone with a region
// but without a city takes the last part of its ID, such as Los Angeles
// for America/Los_Angeles.
func (l locale) city(z uint16) string {
	if s := l.get(zoneKey(z, exemplarCity)); s != "" {
		return s
	}
	if zones[z].region == 0 {
		return ""
	}
	id := zoneIDs.Key(int(zones[z].id))
	return strings.ReplaceAll(id[strings.LastIndexByte(id, '/')+1:], "_", " ")
}

// usageAt returns the index in [usages] of the metazone of zone z at t,
// and reports whether z has one. As in ICU, zones have none before 1970.
func usageAt(z uint16, t time.Time) (uint16, bool) {
	s := t.Unix()
	if s < 0 {
		return 0, false
	}
	m := s / 60
	d := &zones[z]
	for u := d.usages; u < d.usages+uint16(d.n); u++ {
		if int64(usages[u].from) <= m && m < int64(usages[u].to) {
			return u, true
		}
	}
	return 0, false
}

// daylight reports whether t is in daylight time in zone z. ICU's tz data
// has no negative DST, so where Go's has it, such as in Europe/Dublin
// in winter, the offsets that CLDR gives tell daylight time instead.
func daylight(z uint16, t time.Time) bool {
	if u, ok := usageAt(z, t); ok && usages[u].hinted {
		_, offset := t.Zone()
		return offset == int(usages[u].dst)*60
	}
	return t.IsDST()
}

// dstRange is how far ICU looks for daylight time before it takes
// the standard name of a zone as its generic name.
const dstRange = 184 * 24 * time.Hour

// daylightNear reports whether zone z leaves daylight time within [dstRange]
// before t, or enters it within dstRange after t. Bounds of
// [time.Time.ZoneBounds] that change only the abbreviation aren't transitions
// for ICU.
func daylightNear(z uint16, t time.Time) bool {
	_, offset := t.Zone()
	dst := daylight(z, t)
	start, end := t.ZoneBounds()
	for !start.IsZero() && t.Sub(start) < dstRange {
		before := start.Add(-1)
		if _, o := before.Zone(); o != offset || daylight(z, before) != dst {
			if daylight(z, before) {
				return true
			}
			break
		}
		start, _ = before.ZoneBounds()
	}
	for !end.IsZero() && end.Sub(t) < dstRange {
		if _, o := end.Zone(); o != offset || daylight(z, end) != dst {
			return daylight(z, end)
		}
		_, end = end.ZoneBounds()
	}
	return false
}

// goldenZone returns the golden zone of metazone m for region,
// or else for 001.
func goldenZone(m uint8, region uint16) uint16 {
	gs := goldens[metazoneGoldens[m]:metazoneGoldens[m+1]]
	for _, g := range gs[1:] {
		if g.region == region {
			return g.zone
		}
	}
	return gs[0].zone
}

// offsetsDiffer reports whether zone z at t and golden zone g at the same
// wall time differ in offset or daylight time. It reports false if g can't
// be loaded.
func offsetsDiffer(z, g uint16, t time.Time) bool {
	loc := location(g)
	if loc == nil {
		return false
	}
	_, offset := t.Zone()
	gt := atWallTime(loc, t.Unix()+int64(offset))
	_, gOffset := gt.Zone()
	return offset != gOffset || daylight(z, t) != daylight(g, gt)
}

// atWallTime returns a time in loc with the offset that ICU takes for wall
// time w, in seconds since 1970-01-01 00:00 local time. Unlike [time.Date],
// ICU takes the later of two times for a repeated wall time, and the offset
// before the transition for a skipped one.
func atWallTime(loc *time.Location, w int64) time.Time {
	t := time.Unix(w, 0).In(loc)
	for {
		_, offset := t.Zone()
		start, end := t.ZoneBounds()
		if !start.IsZero() && w < start.Unix()+int64(offset) {
			t = start.Add(-time.Second)
			continue
		}
		if end.IsZero() {
			return t
		}
		if _, next := end.Zone(); w >= end.Unix()+int64(next) {
			t = end
			continue
		}
		return time.Unix(min(w-int64(offset), end.Unix()-1), 0).In(loc)
	}
}

// locations caches the locations of golden zones, nil for those
// that [time.LoadLocation] fails on.
var locations sync.Map

// location returns the location of zone z, or nil if it can't be loaded.
func location(z uint16) *time.Location {
	if loc, ok := locations.Load(z); ok {
		return loc.(*time.Location)
	}
	loc, err := time.LoadLocation(zoneIDs.Key(int(zones[z].iana)))
	if err != nil {
		loc = nil
	}
	locations.Store(z, loc)
	return loc
}
