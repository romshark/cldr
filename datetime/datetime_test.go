package datetime

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// lengthNames name the lengths in test messages.
var lengthNames = [...]string{"full", "long", "medium", "short"}

// deviations replace the names in testdata/formats.txt that ICU writes differently
// from CLDR, by locale.
var deviations = map[string][2]string{
	// ICU 79 writes the Latin name of UTC.
	"sr-Cyrl-ME": {"Koordinisano univerzalno vreme", "Координисано универзално време"},
}

// TestFormats ensures that the formats of each locale that ICU has write times
// as ICU does in testdata/formats.txt.
func TestFormats(t *testing.T) {
	file, err := os.Open("testdata/formats.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// The time, the locale, then the 4 date and 4 time formats.
		fields := strings.Split(line, "\t")
		if len(fields) != 10 {
			t.Fatalf("line %q", line)
		}
		if d, ok := deviations[fields[1]]; ok {
			fields = strings.Split(strings.ReplaceAll(line, d[0], d[1]), "\t")
		}
		tm, err := time.Parse(time.RFC3339, fields[0])
		test.RequireNoErr(t, err, "%s", line)
		tag := locale.MustParse(fields[1])
		for l := Full; l <= Short; l++ {
			// Node writes U+202F NARROW NO-BREAK SPACE as a space.
			date := strings.ReplaceAll(Date(tag, l).Format(tm), "\u202f", " ")
			test.RequireEqual(t,
				fields[2+l],
				date,
				"%s %s date at %s", tag, lengthNames[l], fields[0])
			tim := strings.ReplaceAll(Time(tag, l).Format(tm), "\u202f", " ")
			test.RequireEqual(t,
				fields[6+l],
				tim,
				"%s %s time at %s", tag, lengthNames[l], fields[0])
		}
		lines++
	}
	test.RequireNoErr(t, s.Err())
	if lines < 1000 {
		t.Fatalf("only %d test lines", lines)
	}
}

// TestDate ensures that [Date] writes dates in the formats of the locale
// or of its nearest parent.
func TestDate(t *testing.T) {
	f := func(t *testing.T, tag string, length Length, tm time.Time, expect string) {
		t.Helper()
		actual := Date(locale.MustParse(tag), length).Format(tm)
		test.RequireEqual(t, expect, actual, "%s %s %v", tag, lengthNames[length], tm)
	}
	day := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 15, 4, 5, 0, time.UTC)
	}

	dec5 := day(2026, time.December, 5)
	f(t, "en", Full, dec5, "Saturday, December 5, 2026")
	f(t, "en", Long, dec5, "December 5, 2026")
	f(t, "en", Medium, dec5, "Dec 5, 2026")
	f(t, "en", Short, dec5, "12/5/26")
	f(t, "en-GB", Medium, day(2026, time.September, 5), "5 Sept 2026")
	f(t, "de", Full, dec5, "Samstag, 5. Dezember 2026")
	f(t, "de-AT", Full, day(2027, time.January, 4), "Montag, 4. Jänner 2027")
	f(t, "ar-EG", Full, dec5, "السبت، ٥ ديسمبر ٢٠٢٦")
	f(t, "fi", Full, dec5, "lauantai 5. joulukuuta 2026")
	f(t, "haw", Short, dec5, "5/xii/26")
	// th prefers the Buddhist calendar, and the keyword ca asks for it.
	f(t, "th", Long, dec5, "5 ธันวาคม ค.ศ. 2026")
	f(t, "th-u-ca-buddhist", Long, dec5, "5 ธันวาคม ค.ศ. 2026")
	// Locales that ICU lacks. The pattern of be-tarask has quoted text.
	f(t, "und", Full, dec5, "2026 M12 5, Sat")
	f(t, "und", Short, dec5, "2026-12-05")
	f(t, "ady", Full, dec5, "2026 тыгъэгъазэм 5, шэмбэт")
	f(t, "be-tarask", Full, dec5, "субота, 5 снежня 2026\u202fг.")
	// Tags without data inherit it, zh-TW from zh-Hant-TW and sr-ME from sr-Latn-ME.
	f(t, "de-CH-1996", Full, dec5, "Samstag, 5. Dezember 2026")
	f(t, "en-150-u-hc-h12", Short, dec5, "05/12/2026")
	f(t, "zh-TW", Full, dec5, "2026年12月5日 星期六")
	f(t, "zh-Hant-TW", Full, dec5, "2026年12月5日 星期六")
	f(t, "sr-ME", Full, dec5, "subota, 5. decembar 2026.")
	f(t, "sr-RS", Full, dec5, "субота, 5. децембар 2026.")
	// Year 0 is 1 BC.
	f(t, "en", Full, day(0, time.January, 2), "Sunday, January 2, 1")
	f(t, "en", Full, day(-1, time.January, 2), "Saturday, January 2, 2")
	f(t, "th", Long, day(0, time.January, 2), "2 มกราคม ก่อน ค.ศ. 1")
	f(t, "th", Long, day(1, time.January, 2), "2 มกราคม ค.ศ. 1")
	// yy pads or truncates the year to 2 digits.
	f(t, "en", Short, day(10000, time.January, 2), "1/2/00")
	f(t, "en", Long, day(10000, time.January, 2), "January 2, 10000")
	f(t, "en", Short, day(5, time.January, 2), "1/2/05")
	f(t, "de", Medium, day(5, time.January, 2), "02.01.5")
}

// TestWithoutSkeletons ensures that [Date] and [Time] work in all locales
// without the tables that [Skeleton] sets.
func TestWithoutSkeletons(t *testing.T) {
	saved := skeletonItems
	defer func() { skeletonItems = saved }()
	skeletonItems.names, skeletonItems.patterns = items{}, items{}
	skeletonItems.locales = nil
	// Year 0 is 1 BC, and noon and UTC have names of their own.
	tm := time.Date(0, time.December, 5, 12, 0, 0, 0, time.UTC)
	for i := range locales {
		l := &locales[i]
		for _, patterns := range [...][4]uint16{l.date, l.time} {
			for _, p := range patterns {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Fatalf("locale %d, pattern %d: %v", i, p, r)
						}
					}()
					Format{pattern: pattern(p), l: l}.Format(tm)
				}()
			}
		}
	}
}

// TestNames ensures that [Date] writes the names of each month and weekday.
func TestNames(t *testing.T) {
	en, fi := locale.MustParse("en"), locale.MustParse("fi")
	for i, expect := range [...]string{
		"Thursday, January 1 Jan", "Sunday, February 1 Feb", "Sunday, March 1 Mar",
		"Wednesday, April 1 Apr", "Friday, May 1 May", "Monday, June 1 Jun",
		"Wednesday, July 1 Jul", "Saturday, August 1 Aug", "Tuesday, September 1 Sep",
		"Thursday, October 1 Oct", "Sunday, November 1 Nov", "Tuesday, December 1 Dec",
	} {
		tm := time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
		full := Date(en, Full).Format(tm)
		medium := Date(en, Medium).Format(tm)
		full, _ = strings.CutSuffix(full, ", 2026")
		medium, _, _ = strings.Cut(medium, " ")
		test.RequireEqual(t, expect, full+" "+medium)
	}
	// The full date format of fi has stand-alone weekdays.
	for i, expect := range [...]string{
		"sunnuntai", "maanantai", "tiistai", "keskiviikko",
		"torstai", "perjantai", "lauantai",
	} {
		tm := time.Date(2026, time.March, 1+i, 0, 0, 0, 0, time.UTC)
		test.RequireEqual(t,
			fmt.Sprintf("%s %d. maaliskuuta 2026", expect, 1+i),
			Date(fi, Full).Format(tm))
	}
}

// TestTime ensures that [Time] writes times as ICU does, with zones as offsets
// from GMT.
func TestTime(t *testing.T) {
	f := func(t *testing.T, tag string, length Length, tm time.Time, expect string) {
		t.Helper()
		actual := Time(locale.MustParse(tag), length).Format(tm)
		test.RequireEqual(t, expect, actual, "%s %s %v", tag, lengthNames[length], tm)
	}
	at := func(hour, minute, offset int) time.Time {
		return time.Date(2026, time.December, 5, hour, minute, 5, 0,
			time.FixedZone("PST", offset))
	}

	f(t, "en", Full, at(15, 4, -8*3600), "3:04:05\u202fPM GMT-08:00")
	f(t, "en", Long, at(15, 4, -8*3600), "3:04:05\u202fPM GMT-8")
	f(t, "en", Medium, at(15, 4, -8*3600), "3:04:05\u202fPM")
	f(t, "en", Short, at(15, 4, -8*3600), "3:04\u202fPM")
	f(t, "en", Short, at(0, 5, 0), "12:05\u202fAM")
	f(t, "en", Short, at(12, 5, 0), "12:05\u202fPM")
	f(t, "de", Full, at(15, 4, 3600), "15:04:05 GMT+01:00")
	f(t, "und", Full, at(15, 4, 0), "15:04:05 GMT+00:00")
	f(t, "ar-EG", Full, at(15, 4, 3600), "٣:٠٤:٠٥ م غرينتش+٠١:٠٠")
	f(t, "en", Full, at(15, 4, 0), "3:04:05\u202fPM GMT+00:00")
	f(t, "en", Long, at(15, 4, 0), "3:04:05\u202fPM GMT+0")
	f(t, "en", Long, at(15, 4, -30*60), "3:04:05\u202fPM GMT-0:30")
	f(t, "en", Full, at(15, 4, 12*3600+45*60), "3:04:05\u202fPM GMT+12:45")
	f(t, "en", Long, at(15, 4, 12*3600+45*60), "3:04:05\u202fPM GMT+12:45")
	// Before about 1900, zones used local mean time, whose offsets have seconds.
	f(t, "en", Full, at(15, 4, -(16*60+8)), "3:04:05\u202fPM GMT-00:16:08")
	f(t, "en", Long, at(15, 4, -(16*60+8)), "3:04:05\u202fPM GMT-0:16:08")
	f(t, "en", Long, at(15, 4, 3600+1), "3:04:05\u202fPM GMT+1:00:01")
	f(t, "fi", Full, at(15, 4, -3*3600-30*60), "15.04.05 UTC-03.30")
	f(t, "am", Full, at(15, 4, 3600), "3:04:05 ከሰዓት ጂ ኤም ቲ+0100")
	// As in ICU, GMT-3 lacks the suffix of the offset in he.
	f(t, "he", Full, at(15, 4, -3*3600), "15:04:05 GMT-03:00\u200e\u200e")
	f(t, "he", Long, at(15, 4, -3*3600), "15:04:05 GMT-3\u200e")
	f(t, "he", Long, at(15, 4, -3*3600-30*60), "15:04:05 GMT-3:30\u200e\u200e")
	// Of the zones with offset 0, only UTC has names. The parent of az-Cyrl is und,
	// so it lacks the long name of az.
	utc := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
	f(t, "en", Full, utc, "3:04:05\u202fPM Coordinated Universal Time")
	f(t, "en", Long, utc, "3:04:05\u202fPM UTC")
	f(t, "fr", Long, utc, "15:04:05 TU")
	f(t, "de", Full, at(15, 4, 3600).UTC(), "14:04:05 Koordinierte Weltzeit")
	f(t, "de", Full, utc.In(time.FixedZone("UTC", 0)), "15:04:05 Koordinierte Weltzeit")
	f(t, "de", Full, utc.In(time.FixedZone("GMT", 0)), "15:04:05 GMT+00:00")
	f(t, "az-Cyrl", Full, utc, "15:04:05 GMT+00:00")
	f(t, "az-Cyrl", Long, utc, "15:04:05 UTC")
	f(t, "sr-Cyrl-ME", Full, utc, "15:04:05 Координисано универзално време")
	// Times are written in their location.
	f(t, "de", Medium, at(15, 4, 3600).UTC(), "14:04:05")
	// The keyword hc sets the hour cycle, and the patterns come from skeletons.
	f(t, "en-u-hc-h23", Short, at(15, 4, 0), "15:04")
	f(t, "en-u-hc-h23", Short, at(0, 5, 0), "00:05")
	f(t, "en-u-hc-h24", Short, at(0, 5, 0), "24:05")
	f(t, "en-u-hc-h11", Short, at(0, 5, 0), "0:05\u202fAM")
	f(t, "de-u-hc-h12", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "ja-u-hc-h11", Short, at(15, 4, 0), "午後3:04")
	f(t, "ja-u-hc-h23", Full, at(15, 4, 3600), "15:04:05 GMT+01:00")
	f(t, "en-u-hc-h25", Short, at(15, 4, 0), "3:04\u202fPM")
	// So does the region of the keyword rg.
	f(t, "en-US-u-rg-gbzzzz", Short, at(15, 4, 0), "15:04")
	f(t, "en-US-u-rg-gbzzzz", Full, utc, "15:04:05 Coordinated Universal Time")
	f(t, "de-u-rg-uszzzz", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "fr-u-rg-cazzzz", Short, at(15, 4, 0), "15:04")
	f(t, "en-u-hc-h12-rg-gbzzzz", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "en-US-u-rg-gb", Short, at(15, 4, 0), "3:04\u202fPM")
	// So does a region that CLDR has no locale for.
	f(t, "de-US", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "de-US", Full, utc, "3:04:05\u202fPM Koordinierte Weltzeit")
	f(t, "ru-US", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "en-RU", Short, at(15, 4, 0), "15:04")
	f(t, "en-RU", Medium, at(15, 4, 0), "15:04:05")
	f(t, "en-Latn-RU", Short, at(15, 4, 0), "15:04")
	f(t, "en-RU-u-hc-h12", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "en-RU-u-rg-uszzzz", Short, at(15, 4, 0), "3:04\u202fPM")
	f(t, "en-RU-u-rg-ru", Short, at(15, 4, 0), "15:04")
	f(t, "de-DE", Short, at(15, 4, 0), "15:04")
	f(t, "de-CH", Short, at(15, 4, 0), "15:04")
	f(t, "en-GB", Short, at(15, 4, 0), "15:04")
	f(t, "en-DE", Short, at(15, 4, 0), "15:04")
	f(t, "en-CA", Short, at(15, 4, 0), "3:04\u202fp.m.")
	f(t, "zh-TW", Short, at(15, 4, 0), "下午3:04")
	f(t, "zh-TW", Short, at(5, 4, 0), "清晨5:04")
	f(t, "zh-US", Short, at(5, 4, 0), "上午5:04")
	f(t, "zh-GB", Short, at(15, 4, 0), "15:04")
}

// TestFlexibleDayPeriods ensures that [Time] writes the flexible day period
// of each hour as ICU does, which ignores midnight.
func TestFlexibleDayPeriods(t *testing.T) {
	tag := locale.MustParse("zh-Hant")
	for hour, expect := range [...]string{
		"凌晨12:00", "凌晨1:30", "凌晨2:30", "凌晨3:30", "凌晨4:30", "清晨5:30",
		"清晨6:30", "清晨7:30", "上午8:30", "上午9:30", "上午10:30", "上午11:30",
		"中午12:00", "下午1:30", "下午2:30", "下午3:30", "下午4:30", "下午5:30",
		"下午6:30", "晚上7:30", "晚上8:30", "晚上9:30", "晚上10:30", "晚上11:30",
	} {
		minute := 30
		if hour%12 == 0 {
			minute = 0
		}
		tm := time.Date(2026, time.January, 1, hour, minute, 0, 0, time.UTC)
		test.RequireEqual(t, expect, Time(tag, Short).Format(tm), "%d:%d", hour, minute)
	}
}

// TestAppendPattern ensures that [Format.Append] writes the fields and the literal
// text of patterns.
func TestAppendPattern(t *testing.T) {
	en := &locales[localesByID[lookup(locale.MustParse("en"))]]
	f := func(t *testing.T, pattern, expect string) {
		t.Helper()
		tm := time.Date(2026, time.March, 5, 15, 4, 5, 0, time.UTC)
		test.RequireEqual(t,
			expect,
			Format{pattern: pattern, l: en}.Format(tm),
			"%q", pattern)
	}

	f(t, "", "")
	f(t, "y-MM-dd HH:mm:ss", "2026-03-05 15:04:05")
	f(t, "yy/M/d h:m:s a", "26/3/5 3:4:5 PM")
	f(t, "EEEE, MMMM d", "Thursday, March 5")
	f(t, "MMM. d", "Mar. 5")
	// Two quotes stand for one, in quoted text too.
	f(t, "h 'o''clock' a", "3 o'clock PM")
	f(t, "''h''", "'3'")
	f(t, "'''h'''", "'h'")
	f(t, "'yy'yy", "yy26")
	f(t, "HH'h'mm", "15h04")
	f(t, "'de' MMMM", "de March")
	f(t, "MMMM 'de'", "March de")
}

// TestISOZones ensures that the zone fields Z, X and x write offsets as ICU does.
func TestISOZones(t *testing.T) {
	f := func(t *testing.T, tag string, offset int, pattern, expect string) {
		t.Helper()
		l := &locales[localesByID[lookup(locale.MustParse(tag))]]
		tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", offset))
		test.RequireEqual(t,
			expect,
			Format{pattern: pattern, l: l}.Format(tm),
			"%s %d %q", tag, offset, pattern)
	}

	f(t, "en", 0, "Z ZZZZ ZZZZZ", "+0000 GMT+00:00 Z")
	f(t, "en", 0, "X XXX x xxx", "Z Z +00 +00:00")
	f(t, "en", 19800, "Z XX XXX", "+0530 +0530 +05:30")
	f(t, "en", 3601, "Z ZZZZ ZZZZZ", "+010001 GMT+01:00:01 +01:00:01")
	f(t, "en", 3601, "X XX XXX XXXX XXXXX", "+01 +0100 +01:00 +010001 +01:00:01")
	// Without seconds, offsets lose them, and X writes Z for those under a minute.
	f(t, "en", -28378, "Z X XXX XXXX XXXXX", "-075258 -0752 -07:52 -075258 -07:52:58")
	f(t, "en", -30, "Z ZZZZZ X XXXX x xxx", "-000030 -00:00:30 Z -000030 +00 +00:00")
	// Only ZZZZ writes the digits of the locale.
	f(t, "ar-EG", -28378, "Z ZZZZ XXX x", "-075258 غرينتش-٠٧:٥٢:٥٨ -07:52 -0752")
}

// TestZero ensures that the zero [Format] is the full date format
// of [locale.Root].
func TestZero(t *testing.T) {
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
	test.RequireEqual(t, "2026 M12 5, Sat", Format{}.Format(tm))
	test.RequireEqual(t, "2026 M12 5, Sat", string(Format{}.Append(nil, tm)))
}

// TestAppend ensures that [Format.Append] appends to dst.
func TestAppend(t *testing.T) {
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.UTC)
	b := Date(locale.MustParse("en"), Short).Append([]byte("on "), tm)
	b = Time(locale.MustParse("de"), Short).Append(append(b, " at "...), tm)
	test.RequireEqual(t, "on 12/5/26 at 15:04", string(b))
}

// TestAllocs ensures that [Date], [Time] and [Format.Append] don't allocate
// if dst has room.
func TestAllocs(t *testing.T) {
	tag := locale.MustParse("ar-EG")
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 3600))
	var buf [128]byte
	allocs := testing.AllocsPerRun(100, func() {
		_ = Date(tag, Full).Append(buf[:0], tm)
		_ = Time(tag, Full).Append(buf[:0], tm)
		_ = Time(tag, Full).Append(buf[:0], tm.UTC())
	})
	test.RequireEqual(t, 0.0, allocs)
	// Only the string allocates.
	var s string
	allocs = testing.AllocsPerRun(100, func() { s = Date(tag, Full).Format(tm) })
	test.RequireEqual(t, 1.0, allocs)
	test.RequireEqual(t, "السبت، ٥ ديسمبر ٢٠٢٦", s)
}

// BenchmarkDate measures the lookups of [Date] and [Time].
func BenchmarkDate(b *testing.B) {
	for _, tag := range [...]string{"en", "en-US", "de-CH", "zh-Hant-TW"} {
		b.Run("tag="+tag, func(b *testing.B) {
			t := locale.MustParse(tag)
			for b.Loop() {
				_ = Date(t, Full)
				_ = Time(t, Full)
			}
		})
	}
}

// BenchmarkAppend measures [Format.Append] for the formats of each length.
func BenchmarkAppend(b *testing.B) {
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", 3600))
	var buf [128]byte
	for _, tag := range [...]string{"en", "ar-EG"} {
		t := locale.MustParse(tag)
		for l := Full; l <= Short; l++ {
			for i, f := range [...]Format{Date(t, l), Time(t, l)} {
				kind := [...]string{"date", "time"}[i]
				name := "tag=" + tag + "/length=" + lengthNames[l] + "/kind=" + kind
				b.Run(name, func(b *testing.B) {
					for b.Loop() {
						_ = f.Append(buf[:0], tm)
					}
				})
			}
		}
	}
}

// TestRoot ensures that root is the [Full] [Date] format of [locale.Root].
func TestRoot(t *testing.T) {
	test.RequireEqual(t, Date(locale.Root, Full), root)
}
