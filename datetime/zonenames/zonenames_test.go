package zonenames_test

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // For the CLDR IDs that tz data on Linux may lack, such as Asia/Calcutta.

	"github.com/romshark/cldr/datetime"
	_ "github.com/romshark/cldr/datetime/zonenames"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

var skeletons = [...]string{"z", "zzzz", "v", "vvvv", "V", "VV", "VVV", "VVVV"}

// TestZones ensures that the zone fields write zones as ICU does
// in testdata/zones.txt.
func TestZones(t *testing.T) {
	file, err := os.Open("testdata/zones.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	type key struct {
		tag      string
		skeleton int
	}
	formats := make(map[key]datetime.Format)
	locations := make(map[string]*time.Location)
	lines := 0
	s := bufio.NewScanner(file)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A time and a zone, the zone in each of skeletons, and the tags.
		fields := strings.Split(line, " | ")
		at, zone, ok := strings.Cut(fields[0], " ")
		if !ok || len(fields) != 2+len(skeletons) {
			t.Fatalf("line %q", line)
		}
		tm, err := time.Parse(time.RFC3339, at)
		test.RequireNoErr(t, err)
		loc, ok := locations[zone]
		if !ok {
			// Etc/Unknown isn't in tz data.
			loc, _ = time.LoadLocation(zone)
			locations[zone] = loc
		}
		if loc == nil {
			continue
		}
		tm = tm.In(loc)
		lines++
		for tag := range strings.FieldsSeq(fields[len(fields)-1]) {
			for i, sk := range skeletons {
				f, ok := formats[key{tag, i}]
				if !ok {
					f, err = datetime.Skeleton(locale.MustParse(tag), sk)
					test.RequireNoErr(t, err)
					formats[key{tag, i}] = f
				}
				test.RequireEqual(t,
					fields[1+i],
					f.Format(tm),
					"%s %s %s %s", tag, zone, at, sk)
			}
		}
	}
	test.RequireNoErr(t, s.Err())
	if lines < 5000 {
		t.Fatalf("%d lines with zones", lines)
	}
}

// TestFormats ensures that the full and long time formats write zone names.
func TestFormats(t *testing.T) {
	f := func(t *testing.T, tag string, length datetime.Length, zone, expect string) {
		t.Helper()
		loc, err := time.LoadLocation(zone)
		test.RequireNoErr(t, err)
		tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
		test.RequireEqual(t,
			expect,
			datetime.Time(locale.MustParse(tag), length).Format(tm))
	}

	f(t, "en", datetime.Full, "America/Los_Angeles", "3:04:05 PM Pacific Standard Time")
	f(t, "en", datetime.Long, "America/Los_Angeles", "3:04:05 PM PST")
	f(t, "en", datetime.Medium, "America/Los_Angeles", "3:04:05 PM")
	// Aliases have the names of their zones.
	f(t, "en", datetime.Full, "US/Pacific", "3:04:05 PM Pacific Standard Time")
	f(t, "en-IN", datetime.Long, "Asia/Kolkata", "3:04:05 PM IST")
	f(t, "de", datetime.Full, "Europe/Berlin", "15:04:05 Mitteleuropäische Normalzeit")
	f(t, "de", datetime.Long, "Europe/Berlin", "15:04:05 MEZ")
	f(t, "de", datetime.Long, "America/New_York", "15:04:05 GMT-5")
	f(t, "ja", datetime.Full, "Asia/Tokyo", "15時04分05秒 日本標準時")
	f(t, "en", datetime.Full, "UTC", "3:04:05 PM Coordinated Universal Time")
	f(t, "en", datetime.Full, "Etc/GMT+5", "3:04:05 PM GMT-05:00")
}

// TestUnknownZones ensures that zones whose names aren't CLDR IDs, such as
// fixed zones, have no names, and that V writes them as ICU writes zones
// it doesn't know.
func TestUnknownZones(t *testing.T) {
	en := locale.MustParse("en")
	f, err := datetime.Skeleton(en, "vvvv")
	test.RequireNoErr(t, err)
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("PST", -8*3600))
	test.RequireEqual(t, "GMT-08:00", f.Format(tm))
	test.RequireEqual(t,
		"3:04:05 PM GMT-08:00",
		datetime.Time(en, datetime.Full).Format(tm))
	v, err := datetime.Pattern(en, "V VV VVV VVVV")
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "unk PST Unknown Location GMT-08:00", v.Format(tm))
	tm = time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 0))
	test.RequireEqual(t, "GMT+00:00", f.Format(tm))
	test.RequireEqual(t, "unk GMT Unknown Location GMT+00:00", v.Format(tm))
}

// TestFixedZones ensures that a fixed zone named by an abbreviation that is also
// a CLDR ID, such as EST, has the names of that ID only at its standard offset,
// and that zones of the tz database keep them at any offset.
func TestFixedZones(t *testing.T) {
	at := func(name string, hours int) time.Time {
		loc := time.FixedZone(name, hours*3600)
		return time.Date(2026, time.July, 5, 15, 4, 5, 0, loc)
	}
	p, err := datetime.Pattern(locale.MustParse("en"), "zzzz|z|v|V|VVV|VVVV")
	test.RequireNoErr(t, err)
	fixed := func(t *testing.T, name string, hours int, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, p.Format(at(name, hours)), "%s %d", name, hours)
	}
	fixed(t, "EST", 10, "GMT+10:00|GMT+10|GMT+10|unk|Unknown Location|GMT+10:00")
	fixed(t, "EST", 0, "GMT+00:00|GMT+0|GMT+0|unk|Unknown Location|GMT+00:00")
	fixed(t, "MST", 8, "GMT+08:00|GMT+8|GMT+8|unk|Unknown Location|GMT+08:00")
	fixed(t, "HST", 10, "GMT+10:00|GMT+10|GMT+10|unk|Unknown Location|GMT+10:00")
	fixed(t, "CET", 2, "GMT+02:00|GMT+2|GMT+2|unk|Unknown Location|GMT+02:00")
	fixed(t, "MET", 2, "GMT+02:00|GMT+2|GMT+2|unk|Unknown Location|GMT+02:00")
	fixed(t, "EET", 3, "GMT+03:00|GMT+3|GMT+3|unk|Unknown Location|GMT+03:00")
	fixed(t, "WET", 1, "GMT+01:00|GMT+1|GMT+1|unk|Unknown Location|GMT+01:00")
	fixed(t, "GMT", 1, "GMT+01:00|GMT+1|GMT+1|unk|Unknown Location|GMT+01:00")
	fixed(t, "UTC", 1, "GMT+01:00|GMT+1|GMT+1|unk|Unknown Location|GMT+01:00")

	names, err := datetime.Pattern(locale.MustParse("en"), "zzzz|VVVV")
	test.RequireNoErr(t, err)
	f := func(t *testing.T, tm time.Time, expect string) {
		t.Helper()
		test.RequireEqual(t, expect, names.Format(tm), "%s", tm)
	}
	f(t, at("EST", -5), "Eastern Standard Time|Panama Time")
	f(t, at("MST", -7), "Mountain Standard Time|Phoenix Time")
	f(t, at("HST", -10), "Hawaii Time|Honolulu Time")
	f(t, at("CET", 1), "Central European Standard Time|Belgium Time")
	f(t, at("MET", 1), "Central European Standard Time|Belgium Time")
	f(t, at("EET", 2), "Eastern European Standard Time|Greece Time")
	f(t, at("WET", 0), "Western European Standard Time|Portugal Time")
	f(t, at("GMT", 0), "Greenwich Mean Time|GMT+00:00")
	f(t, at("UTC", 0), "Coordinated Universal Time|GMT+00:00")

	load := func(name string, year int) time.Time {
		loc, err := time.LoadLocation(name)
		test.RequireNoErr(t, err)
		return time.Date(year, time.July, 5, 15, 4, 5, 0, loc)
	}
	f(t, load("CET", 2026), "Central European Summer Time|Belgium Time")
	// Honolulu was at UTC-10:30. ICU has no names of metazones before 1970.
	f(t, load("HST", 1946), "GMT-10:30|Honolulu Time")
}

// TestPaths ensures that zones named by the paths of their tz files,
// as with TZ=/usr/share/zoneinfo/Europe/Berlin, have the names of their IDs.
func TestPaths(t *testing.T) {
	loc := time.FixedZone("/usr/share/zoneinfo/Europe/Berlin", 3600)
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
	test.RequireEqual(t,
		"15:04:05 MEZ",
		datetime.Time(locale.MustParse("de"), datetime.Long).Format(tm))
}

// TestLocal ensures that times in [time.Local] have the names of the zone
// that /etc/localtime links to.
func TestLocal(t *testing.T) {
	file, err := os.Readlink("/etc/localtime")
	if err != nil || time.Local.String() != "Local" {
		t.Skip("time.Local doesn't come from a link /etc/localtime")
	}
	id := file[strings.LastIndex(file, "zoneinfo/")+len("zoneinfo/"):]
	loc, err := time.LoadLocation(id)
	if err != nil {
		t.Skip(err)
	}
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
	for _, sk := range skeletons {
		f, err := datetime.Skeleton(locale.MustParse("en"), sk)
		test.RequireNoErr(t, err)
		test.RequireEqual(t, f.Format(tm), f.Format(tm.In(time.Local)), "%s %s", loc, sk)
	}
}

// TestAllocs ensures that names don't allocate if dst has room.
func TestAllocs(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	test.RequireNoErr(t, err)
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
	f, err := datetime.Skeleton(locale.MustParse("en"), "jmvvvv")
	test.RequireNoErr(t, err)
	full := datetime.Time(locale.MustParse("en"), datetime.Full)
	v, err := datetime.Pattern(locale.MustParse("en"), "V VV VVV VVVV")
	test.RequireNoErr(t, err)
	var buf [128]byte
	test.RequireEqual(t,
		"deber Europe/Berlin Berlin Germany Time",
		string(v.Append(buf[:0], tm)))
	test.RequireEqual(t, "3:04 PM Central European Time", string(f.Append(buf[:0], tm)))
	allocs := testing.AllocsPerRun(100, func() {
		_ = f.Append(buf[:0], tm)
		_ = full.Append(buf[:0], tm)
		_ = v.Append(buf[:0], tm)
	})
	test.RequireEqual(t, 0.0, allocs)
}

// BenchmarkAppend measures formats with zone names.
func BenchmarkAppend(b *testing.B) {
	loc, err := time.LoadLocation("Europe/Berlin")
	test.RequireNoErr(b, err)
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, loc)
	for _, sk := range skeletons {
		f, err := datetime.Skeleton(locale.MustParse("de"), sk)
		test.RequireNoErr(b, err)
		b.Run(sk, func(b *testing.B) {
			var buf [64]byte
			for b.Loop() {
				_ = f.Append(buf[:0], tm)
			}
		})
	}
}
