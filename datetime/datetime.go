package datetime

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/title"
	"github.com/romshark/cldr/internal/zonehook"
	"github.com/romshark/cldr/locale"
)

//go:generate go run ../internal/cmd/gendatetime

// Length selects one of the four date or time formats of a locale.
type Length uint8

// The lengths, with the English formats as examples.
const (
	Full   Length = iota // Saturday, December 5, 2026 and 3:04:05 PM GMT-08:00
	Long                 // December 5, 2026 and 3:04:05 PM GMT-8
	Medium               // Dec 5, 2026 and 3:04:05 PM
	Short                // 12/5/26 and 3:04 PM
)

// Format is a date or time format of a locale.
// The zero value is the full date format of [locale.Root].
type Format struct {
	pattern string
	l       *localeData
	tag     formatTag
}

// formatTag holds what a [Format] takes from its tag besides the locale data.
type formatTag struct {
	// The index of the tag in [localeIDs] and its region, for [zonehook.Name].
	id, region uint16
	// The first day of the week and, from bit 3, the days that week 1 needs,
	// for w, W and Y, in one byte so that a Format takes one register less.
	week    uint8
	context casing.Context // For [Format.For].
}

// firstDay returns the first day of the week.
func (t formatTag) firstDay() time.Weekday { return time.Weekday(t.week & 7) }

// minDays returns the days that week 1 needs, or 0 for formats without weeks.
func (t formatTag) minDays() int { return int(t.week >> 3) }

// localeData is a locale in the tables of datetime_gen.go.
// A list of names is the index of its first name for [name], or 0 if none.
// Arrays of lists hold names by [context and width]. flexibleDayPeriods,
// dateTime, appendItems and fieldNames hold [day periods], [date-time formats],
// [append items] and the names of [calendar fields].
//
// [context and width]: https://www.unicode.org/reports/tr35/tr35-dates.html#months_days_quarters_eras
// [day periods]: https://www.unicode.org/reports/tr35/tr35-dates.html#dayPeriods
// [date-time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#dateTimeFormat
// [append items]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
type localeData struct {
	date, time         [4]uint16    // For [pattern], by [Length].
	hourCycles         uint16       // Index in [hourCycleTimes].
	entries            uint16       // Index in [entryLists].
	months             [2][3]uint16 // Format and stand-alone.
	weekdays           [2][4]uint16 // Likewise, from Sunday as [time.Weekday] counts.
	dayPeriods         [3]uint16    // AM and PM.
	flexibleDayPeriods [4]uint16    // Hours 0 to 23 and noon, by width and for BBBBBB.
	eras               [3]uint16    // BC and AD.
	dateTime           uint16       // By [Length].
	appendItems        uint16       // By field.
	fieldNames         uint16       // By field.
	decimals           uint16       // Decimal separators, by numberingSystem.decimal.
	monthNumerals      uint16       // Roman numerals for numeric months, as in haw.
	zone               uint16       // Index in [zones].
	utc                uint16       // The long and short UTC names, each empty if none.
	zero               rune         // Digit 0, followed by 1 to 9, or 〇 of [hanidec].
	// The default, native, traditional and finance numbering systems,
	// as indexes in [numberingSystems].
	systems [4]uint8
	// casing has two bits for each usage of names, such as eraAbbrUsage:
	// whether the locale capitalizes them in menus, and on their own.
	casing uint16
}

// The usages of names in the [context transforms] of CLDR.
//
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
const (
	eraAbbrUsage = iota
	eraNameUsage
	monthFormatUsage
	monthStandAloneUsage
	dayFormatUsage
	dayStandAloneUsage
	noUsage = -1
)

// skeletonLocale holds the names of a locale that only the formats of [Skeleton]
// and [Pattern] write, in the order of [locales].
type skeletonLocale struct {
	quarters    [2][3]uint16 // Format and stand-alone, by width.
	noon        uint16       // The names of noon for b, by width, each empty if none.
	unknownCity uint16       // The exemplar city of Etc/Unknown, for VVV.
}

// numberingSystem is a [numbering system].
// Algorithmic ones, such as roman, have the digits of latn.
//
// [numbering system]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
type numberingSystem struct {
	name    string
	zero    rune
	decimal uint16 // Offset in localeData.decimals.
}

// Widths of names, which index the arrays of localeData.
const (
	abbreviated = iota
	wide
	narrow
	short
)

// width returns the width of names for a field of n letters, such as wide for MMMM.
func width(n int) int { return max(n-3, abbreviated) }

// amPM returns AM or PM for hour as an index for [name],
// in the width of a field of n letters.
func (l *localeData) amPM(hour, n int) uint16 {
	return l.dayPeriods[width(n)] + uint16(hour/12)
}

// zone is a [localized GMT format], such as GMT+01:00, split around the offset.
//
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
type zone struct {
	prefix, suffix string
	pos, neg       offsetFormat
}

// offsetFormat is the text around the hours and minutes of an offset,
// such as + and : in +HH:mm.
type offsetFormat struct{ prefix, sep, suffix string }

// Date returns the date format of the locale that tag identifies:
//
//	t := time.Date(2026, time.December, 5, 0, 0, 0, 0, time.UTC)
//	de := locale.MustParse("de")
//	datetime.Date(de, datetime.Full).Format(t)  // Samstag, 5. Dezember 2026
//	datetime.Date(de, datetime.Short).Format(t) // 05.12.26
func Date(tag locale.Tag, length Length) Format {
	id := lookup(tag)
	l := &locales[localesByID[id]]
	return Format{
		pattern: pattern(l.date[length]),
		l:       l.withDigits(l.numberingSystem(tag.Keyword("nu"))),
		tag:     formatTag{id: id, region: zonehook.Region(tag.Region())},
	}
}

// Time returns the time format of the locale that tag identifies:
//
//	t := time.Date(2026, time.December, 5, 15, 4, 5, 0, time.FixedZone("", -8*3600))
//	en := locale.MustParse("en")
//	datetime.Time(en, datetime.Full).Format(t)  // 3:04:05 PM GMT-08:00
//	datetime.Time(en, datetime.Short).Format(t) // 3:04 PM
//
// As in ICU, with the keyword hc, the region of the keyword rg or a region that CLDR
// has no locale for, Time returns the format that [Skeleton] picks for the fields,
// such as HH:mm for en-u-hc-h23, en-US-u-rg-gbzzzz and en-RU.
func Time(tag locale.Tag, length Length) Format {
	id := lookup(tag)
	l := &locales[localesByID[id]]
	p := l.time[length]
	region := tag.Region()
	c := hourCycle(tag.Keyword("hc"))
	if c < 0 {
		hours := region
		if r, ok := keywordRegion(tag.Keyword("rg")); ok {
			hours = string(r[:])
		} else if strings.Contains(localeIDs.Key(int(id)), region) {
			hours = "" // The formats of l are those of the region, if any.
		}
		if hours != "" {
			// hourLetter would link the data of [locale.Tag.Maximize].
			c = strings.IndexByte(hourCycleLetters, preferredHour(tag, hours))
		}
	}
	if c >= 0 {
		p = hourCycleTimes[l.hourCycles][c][length]
	}
	return Format{
		pattern: pattern(p),
		l:       l.withDigits(l.numberingSystem(tag.Keyword("nu"))),
		tag:     formatTag{id: id, region: zonehook.Region(region)},
	}
}

// lookup returns the index in [localeIDs] of tag, or of its nearest parent.
func lookup(tag locale.Tag) uint16 {
	for {
		// The key stays on the stack unless it outgrows buf.
		var buf [64]byte
		key, _ := tag.AppendText(buf[:0])
		// The extensions and private use subtags start with a subtag of one character.
		for i := 0; i+2 < len(key); i++ {
			if key[i] == '-' && key[i+2] == '-' {
				key = key[:i]
				break
			}
		}
		if i, ok := phash.Find(&localeIDs, key); ok {
			return uint16(i)
		}
		tag = tag.Parent()
	}
}

// numberingSystem returns the index in [numberingSystems] of the numbering system
// that the value nu of the keyword nu selects in l, or else of the default one of l.
func (l *localeData) numberingSystem(nu string) uint8 {
	if nu == "" {
		return l.systems[0]
	}
	return l.keywordSystem(nu)
}

// keywordSystem is [localeData.numberingSystem] for nu other than "".
func (l *localeData) keywordSystem(nu string) uint8 {
	switch nu {
	case "native":
		return l.systems[1]
	case "traditio":
		return l.systems[2]
	case "finance":
		return l.systems[3]
	default:
		i, ok := slices.BinarySearchFunc(numberingSystems[:], nu,
			func(s numberingSystem, name string) int {
				return strings.Compare(s.name, name)
			})
		if ok {
			return uint8(i)
		}
	}
	return l.systems[0]
}

// withDigits returns l, or a copy of l with the digits of the numbering system s.
func (l *localeData) withDigits(s uint8) *localeData {
	if zero := numberingSystems[s].zero; zero != l.zero {
		c := *l
		c.zero = zero
		return &c
	}
	return l
}

// hourCycleLetters holds the hour fields of the hour cycles h11, h12, h23 and h24.
const hourCycleLetters = "KhHk"

// hourCycle returns the index in [hourCycleLetters] of the value hc of the keyword hc,
// or -1 if it isn't valid.
func hourCycle(hc string) int {
	switch hc {
	case "h11":
		return 0
	case "h12":
		return 1
	case "h23":
		return 2
	case "h24":
		return 3
	}
	return -1
}

// For returns f with its first field capitalized for c, the context of
// a [CLDR context transform], as ICU's SimpleDateFormat does. Only the start
// of a sentence capitalizes fields other than names, such as the day period:
//
//	t := time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)
//	f, _ := datetime.Pattern(locale.MustParse("fr"), "LLLL y")
//	f.Format(t)                           // juin 2026
//	f.For(casing.StandAlone).Format(t)    // Juin 2026
//	f.For(casing.Menu).Format(t)          // juin 2026
//	f.For(casing.SentenceStart).Format(t) // Juin 2026
//
// The zero [casing.Context], [casing.MidSentence], writes fields as they are.
//
// [CLDR context transform]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
func (f Format) For(c casing.Context) Format {
	if f.l == nil {
		f = root
	}
	f.tag.context = c
	return f
}

// Format returns t in format f.
func (f Format) Format(t time.Time) string {
	var buf [128]byte
	return string(f.Append(buf[:0], t))
}

// Append is like [Format.Format], but appends to dst and returns the extended buffer.
func (f Format) Append(dst []byte, t time.Time) []byte {
	if f.l == nil {
		f = root
	}
	v := values{t: t}
	p := f.pattern
	if f.tag.context != casing.MidSentence {
		dst, p = f.appendFirst(dst, &v, p)
	}
	for i := 0; i < len(p); {
		switch c := p[i]; {
		case isLetter(c):
			j := i + 1
			for j < len(p) && p[j] == c {
				j++
			}
			dst = f.appendField(dst, &v, c, j-i)
			i = j
		case c == '\'':
			// Two quotes stand for one, in quoted text too.
			if i+1 < len(p) && p[i+1] == '\'' {
				dst = append(dst, '\'')
				i += 2
				break
			}
			for i++; i < len(p); {
				j := i
				for j < len(p) && p[j] != '\'' {
					j++
				}
				dst = append(dst, p[i:j]...)
				i = j + 1
				if i < len(p) && p[i] == '\'' {
					dst = append(dst, '\'')
					i++
					continue
				}
				break
			}
		default:
			j := i + 1
			for j < len(p) && p[j] != '\'' && !isLetter(p[j]) {
				j++
			}
			// Most literals are one byte, such as a colon, and a byte appends faster.
			if j == i+1 {
				dst = append(dst, c)
			} else {
				dst = append(dst, p[i:j]...)
			}
			i = j
		}
	}
	return dst
}

// appendFirst appends p up to its first field and the field, capitalized,
// and returns the rest of p.
func (f *Format) appendFirst(dst []byte, v *values, p string) ([]byte, string) {
	quoted := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '\'':
			// Two quotes stand for one, in quoted text too.
			if i+1 < len(p) && p[i+1] == '\'' {
				dst = append(dst, c)
				i++
			} else {
				quoted = !quoted
			}
		case quoted || !isLetter(c):
			dst = append(dst, c)
		default:
			j := i + 1
			for j < len(p) && p[j] == c {
				j++
			}
			start := len(dst)
			dst = f.appendField(dst, v, c, j-i)
			return f.capitalize(dst, start, c, j-i), p[j:]
		}
	}
	return dst, ""
}

// capitalize capitalizes dst[start:], the field of the letter c repeated n times,
// in the context of f.
func (f *Format) capitalize(dst []byte, start int, c byte, n int) []byte {
	switch f.tag.context {
	case casing.Menu, casing.StandAlone:
		u := usage(c, n)
		if u == noUsage || f.l.casing>>(2*u+int(f.tag.context-casing.Menu))&1 == 0 {
			return dst
		}
	case casing.SentenceStart:
	default:
		return dst
	}
	return title.Bytes(dst, start, title.RulesOf(localeIDs.Key(int(f.tag.id))))
}

// usage returns the usage of the names of the field of the letter c repeated
// n times, as ICU's SimpleDateFormat picks it, or noUsage if none.
// Narrow names have usages of their own, which CLDR doesn't transform.
func usage(c byte, n int) int {
	switch {
	case c == 'G' && n == 4:
		return eraNameUsage
	case c == 'G' && n != 5:
		return eraAbbrUsage
	case c == 'M' && (n == 3 || n == 4):
		return monthFormatUsage
	case c == 'L' && (n == 3 || n == 4):
		return monthStandAloneUsage
	case (c == 'E' || c == 'e' && n >= 3) && n != 5:
		return dayFormatUsage
	case c == 'c' && n >= 3 && n != 5:
		return dayStandAloneUsage
	}
	return noUsage
}

// isLetter reports whether c is an ASCII letter. Setting bit 0x20 lowercases one.
func isLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

// values computes the date and clock of a time once, and only if the pattern needs them.
type values struct {
	t                    time.Time
	year, day            int
	month                time.Month
	hour, minute, second int
	hasDate, hasClock    bool
}

func (v *values) date() {
	if !v.hasDate {
		v.year, v.month, v.day = v.t.Date()
		v.hasDate = true
	}
}

func (v *values) clock() {
	if !v.hasClock {
		v.hour, v.minute, v.second = v.t.Clock()
		v.hasClock = true
	}
}

// appendField appends the field of the letter c repeated n times, such as MMMM.
// gendatetime and [Skeleton] reject patterns with other fields,
// and gendatetime ensures that locales have the names of all fields.
func (f *Format) appendField(dst []byte, v *values, c byte, n int) []byte {
	l := f.l
	switch c {
	case 'G':
		v.date()
		era := l.eras[width(n)] + 1
		if v.year <= 0 {
			era--
		}
		return append(dst, name(era)...)
	case 'y':
		v.date()
		y := v.year
		if y <= 0 { // Year 0 is 1 BC.
			y = 1 - y
		}
		if n == 2 {
			y %= 100
		}
		return l.appendInt(dst, y, n)
	case 'M', 'L':
		v.date()
		m := uint16(v.month) - 1
		switch {
		case 3 <= n && n <= 5:
			return append(dst, name(l.months[standAlone(c)][width(n)]+m)...)
		case c == 'M' && l.monthNumerals != 0:
			return append(dst, name(l.monthNumerals+m)...)
		}
		return l.appendInt(dst, int(m)+1, n)
	case 'd':
		v.date()
		return l.appendInt(dst, v.day, n)
	case 'E', 'e', 'c':
		if n < 3 && c != 'E' {
			break // A number, which appendSkeletonField writes.
		}
		w := uint16(v.t.Weekday())
		return append(dst, name(l.weekdays[standAlone(c)][width(n)]+w)...)
	case 'a':
		v.clock()
		return append(dst, name(l.amPM(v.hour, n))...)
	case 'B':
		v.clock()
		return append(dst, name(l.flexibleDayPeriods[width(n)]+f.dayPeriod(v))...)
	case 'h', 'K':
		v.clock()
		h := v.hour % 12
		if h == 0 && c == 'h' {
			h = 12
		}
		return l.appendInt(dst, h, n)
	case 'H', 'k':
		v.clock()
		h := v.hour
		if h == 0 && c == 'k' {
			h = 24
		}
		return l.appendInt(dst, h, n)
	case 'm':
		v.clock()
		return l.appendInt(dst, v.minute, n)
	case 's':
		v.clock()
		return l.appendInt(dst, v.second, n)
	case 'S':
		// Truncated, as in ICU.
		ns := v.t.Nanosecond()
		if n > 9 {
			return l.appendInt(l.appendInt(dst, ns, 9), 0, n-9)
		}
		for range 9 - n {
			ns /= 10
		}
		return l.appendInt(dst, ns, n)
	case 'O':
		_, offset := v.t.Zone()
		return l.appendGMT(dst, offset, n < 4)
	case 'z', 'v':
		if zonehook.Name != nil {
			if p, a0, a1 := zonehook.Name(f.tag.id, f.tag.region, v.t, c, n); p != "" {
				return appendPattern(dst, p, a0, a1)
			}
		}
		// The abbreviation also matches Etc/UTC and a Local zone of UTC.
		zone, offset := v.t.Zone()
		if c == 'z' && zone == "UTC" && offset == 0 && l.utc != 0 {
			i := l.utc
			if n < 4 {
				i++
			}
			if s := name(i); s != "" {
				return append(dst, s...)
			}
		}
		return l.appendGMT(dst, offset, n < 4)
	}
	return f.appendSkeletonField(dst, v, c, n)
}

// appendSkeletonField is appendField for the fields that only the formats
// of [Skeleton] and [Pattern] have, such as quarters and weeks.
func (f *Format) appendSkeletonField(dst []byte, v *values, c byte, n int) []byte {
	l := f.l
	switch c {
	case 'Y':
		y, _ := f.week(v.t)
		if n == 2 {
			y %= 100
		}
		return l.appendSigned(dst, y, n)
	case 'u', 'r':
		// The year 0 is 1 BC, and -1 is 2 BC.
		v.date()
		return l.appendSigned(dst, v.year, n)
	case 'e', 'c':
		// The day of the week, from 1 for the first day of the week.
		d := (int(v.t.Weekday())-int(f.tag.firstDay())+7)%7 + 1
		if c == 'c' {
			n = 1 // As in ICU, cc writes one digit too.
		}
		return l.appendInt(dst, d, n)
	case 'g':
		// ICU writes the Julian day of the date, which starts at midnight.
		v.date()
		days := time.Date(v.year, v.month, v.day, 0, 0, 0, 0, time.UTC).Unix() / 86400
		return l.appendSigned(dst, int(days)+unixJulianDay, n)
	case 'A':
		v.clock()
		ms := ((v.hour*60+v.minute)*60+v.second)*1000 + v.t.Nanosecond()/1e6
		return l.appendInt(dst, ms, n)
	case 'Q', 'q':
		v.date()
		q := uint16(v.month-1) / 3
		if n >= 3 {
			s := f.skeletonLocale()
			return append(dst, name(s.quarters[standAlone(c)][width(n)]+q)...)
		}
		return l.appendInt(dst, int(q)+1, n)
	case 'w':
		_, w := f.week(v.t)
		return l.appendInt(dst, w, n)
	case 'W':
		w := weekOfMonth(v.t, f.tag.firstDay(), f.tag.minDays())
		return l.appendInt(dst, w, n)
	case 'D':
		return l.appendInt(dst, v.t.YearDay(), n)
	case 'F':
		v.date()
		return l.appendInt(dst, (v.day-1)/7+1, n)
	case 'b':
		v.clock()
		// As in ICU, bbbbbb writes noon in the wide width, and else falls back
		// to aaaaaa.
		if f.isNoon(v) {
			w := width(n)
			if n == 6 {
				w = wide
			}
			if s := f.skeletonLocale(); s.noon != 0 {
				if noon := name(s.noon + uint16(w)); noon != "" {
					return append(dst, noon...)
				}
			}
		}
		if n == 6 {
			n = 1
		}
		return append(dst, name(l.amPM(v.hour, n))...)
	case 'Z':
		_, offset := v.t.Zone()
		switch n {
		case 4:
			return l.appendGMT(dst, offset, false)
		case 5:
			return isoFormat{extended: true, utc: true, seconds: true}.append(dst, offset)
		}
		return isoFormat{seconds: true}.append(dst, offset)
	case 'X', 'x':
		_, offset := v.t.Zone()
		return isoFormat{
			extended: n == 3 || n == 5, utc: c == 'X', short: n == 1, seconds: n >= 4,
		}.append(dst, offset)
	case 'V':
		return f.appendZoneID(dst, v, n)
	}
	return dst
}

// appendZoneID appends the zone of v in the field V of length n. Without the names
// of package zonenames, V, VVV and VVVV write it as ICU writes zones it doesn't know.
func (f *Format) appendZoneID(dst []byte, v *values, n int) []byte {
	_, offset := v.t.Zone()
	if n == 2 {
		if id := skeletonItems.zoneID(v.t.Location()); id != "" {
			return append(dst, id...)
		}
		return appendCustomID(dst, offset)
	}
	if zonehook.Name != nil {
		if p, a0, a1 := zonehook.Name(f.tag.id, f.tag.region, v.t, 'V', n); p != "" {
			return appendPattern(dst, p, a0, a1)
		}
	}
	switch n {
	case 1:
		return append(dst, "unk"...)
	case 3:
		return append(dst, name(f.skeletonLocale().unknownCity)...)
	}
	return f.l.appendGMT(dst, offset, false)
}

// appendCustomID appends the ID that ICU gives a zone of offset seconds
// without one, such as GMT-03:30, or GMT for less than a minute.
func appendCustomID(dst []byte, offset int) []byte {
	dst = append(dst, "GMT"...)
	if offset/60 == 0 {
		return dst
	}
	return isoFormat{extended: true, seconds: true}.append(dst, offset)
}

// dayPeriod returns the index of the flexible day period of v in a list
// of [localeData.flexibleDayPeriods]: the hour, or 24 for noon.
func (f *Format) dayPeriod(v *values) uint16 {
	// Locales without a name for noon have that of hour 12 there.
	if f.isNoon(v) {
		return 24
	}
	return uint16(v.hour)
}

// unixJulianDay is the Julian day of January 1, 1970.
const unixJulianDay = 2440588

// appendSigned is [localeData.appendInt] for n of either sign.
func (l *localeData) appendSigned(dst []byte, n, width int) []byte {
	// ICU writes the minus sign of the locale, which in some, such as ar,
	// differs from -.
	if n < 0 {
		dst = append(dst, '-')
		n = -n
	}
	return l.appendInt(dst, n, width)
}

// appendPattern appends p with {0} and {1} replaced by a0 and a1.
func appendPattern(dst []byte, p, a0, a1 string) []byte {
	for {
		i := strings.IndexByte(p, '{')
		if i < 0 || i+2 >= len(p) || p[i+2] != '}' || p[i+1] != '0' && p[i+1] != '1' {
			return append(dst, p...)
		}
		arg := a0
		if p[i+1] == '1' {
			arg = a1
		}
		dst = append(append(dst, p[:i]...), arg...)
		p = p[i+3:]
	}
}

// standAlone returns 1 for L, c and q, whose names stand alone, or else 0.
func standAlone(c byte) int {
	if c == 'L' || c == 'c' || c == 'q' {
		return 1
	}
	return 0
}

// skeletonLocale returns the names of the locale of f that only formats
// of [Skeleton] and [Pattern] write.
func (f *Format) skeletonLocale() *skeletonLocale {
	return &skeletonItems.locales[localesByID[f.tag.id]]
}

// week returns the week of the year of t and its year by the week data of f.
func (f *Format) week(t time.Time) (year, week int) {
	return weekNumber(t, f.tag.firstDay(), f.tag.minDays())
}

// isNoon reports whether v is noon for b and B. As in ICU, that is 12:00:00,
// ignoring the minutes and seconds that the pattern lacks.
func (f *Format) isNoon(v *values) bool {
	return v.hour == 12 && (v.minute == 0 || !hasField(f.pattern, 'm')) &&
		(v.second == 0 || !hasField(f.pattern, 's'))
}

// hasField reports whether pattern p has a field of letter c.
func hasField(p string, c byte) bool {
	quoted := false
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\'':
			quoted = !quoted
		case c:
			if !quoted {
				return true
			}
		}
	}
	return false
}

// items holds strings joined, the low 16 bits of their offsets, and for each
// multiple of 1<<16 the index of the first offset to reach it.
type items struct {
	s              string
	offsets, wraps []uint16
}

var (
	nameItems    = items{names, nameOffsets, nameWraps}
	patternItems = items{patterns, patternOffsets, patternWraps}
	// skeletonItems holds the names, patterns, locales and zone IDs that only
	// [Skeleton] and [Pattern] use. They set it, so that the linker drops them
	// from programs without them.
	skeletonItems struct {
		names, patterns items
		locales         []skeletonLocale
		zoneID          func(*time.Location) string // [zonehook.ID].
	}
)

// name returns name i of [names] or, from [firstSkeletonName] on,
// of [skeletonNames].
func name(i uint16) string {
	t := &nameItems
	if i >= firstSkeletonName {
		t, i = &skeletonItems.names, i-firstSkeletonName
	}
	return t.item(i)
}

// pattern returns pattern i of [patterns] or, from [firstSkeletonPattern] on,
// of [skeletonPatterns].
func pattern(i uint16) string {
	t := &patternItems
	if i >= firstSkeletonPattern {
		t, i = &skeletonItems.patterns, i-firstSkeletonPattern
	}
	return t.item(i)
}

// item returns item i of t.
func (t *items) item(i uint16) string {
	start := int(t.offsets[i])
	for _, w := range t.wraps {
		if i >= w {
			start += 1 << 16
		}
	}
	// An item is shorter than 1<<16 bytes, so its length is the difference
	// of the low 16 bits, wrapped.
	return t.s[start : start+int(t.offsets[i+1]-t.offsets[i])]
}

// appendInt appends n ≥ 0 in the digits of l, padded with zeros to width.
func (l *localeData) appendInt(dst []byte, n, width int) []byte {
	// Shortcuts for the common cases of 1, 2 and 4 ASCII digits.
	if l.zero == '0' {
		switch {
		case n < 10 && width < 2:
			return append(dst, byte('0'+n))
		case n < 100 && width <= 2:
			return append(dst, byte('0'+n/10), byte('0'+n%10))
		case 1000 <= n && n < 10000 && width <= 4:
			return append(dst, byte('0'+n/1000), byte('0'+n/100%10),
				byte('0'+n/10%10), byte('0'+n%10))
		}
	}
	// An int has at most 19 digits.
	var buf [19]byte
	i := len(buf)
	for n > 0 || width > 0 || i == len(buf) {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
		width--
	}
	if l.zero == '0' {
		return append(dst, buf[i:]...)
	}
	return l.appendDigits(dst, buf[i:])
}

// appendDigits appends the ASCII digits ascii in the digits of l.
func (l *localeData) appendDigits(dst, ascii []byte) []byte {
	if l.zero == '\u3007' { // '〇'
		// The digits of hanidec aren't consecutive, and each takes 3 bytes.
		for _, c := range ascii {
			i := 3 * int(c-'0')
			dst = append(dst, hanidec[i:i+3]...)
		}
		return dst
	}
	for _, c := range ascii {
		dst = utf8.AppendRune(dst, l.zero+rune(c-'0'))
	}
	return dst
}

// hanidec holds the digits of the numbering system hanidec.
const hanidec = "〇一二三四五六七八九"

// appendGMT appends the short or long localized GMT format of an offset
// in seconds east of GMT, such as GMT-8 or GMT-08:00. As in ICU, the short format
// of whole hours omits the suffix of the offset, such as U+200E in he.
func (l *localeData) appendGMT(dst []byte, offset int, short bool) []byte {
	z := &zones[l.zone]
	o := &z.pos
	if offset < 0 {
		o = &z.neg
		offset = -offset
	}
	h, m, s := offset/3600, offset/60%60, offset%60
	dst = append(dst, z.prefix...)
	dst = append(dst, o.prefix...)
	if short && m == 0 && s == 0 {
		dst = l.appendInt(dst, h, 1)
		return append(dst, z.suffix...)
	}
	width := 2
	if short {
		width = 1
	}
	dst = l.appendInt(dst, h, width)
	dst = append(dst, o.sep...)
	dst = l.appendInt(dst, m, 2)
	if s != 0 {
		dst = append(dst, o.sep...)
		dst = l.appendInt(dst, s, 2)
	}
	dst = append(dst, o.suffix...)
	return append(dst, z.suffix...)
}

// isoFormat is an [ISO 8601 format] of offsets, which writes Latin digits
// in every locale, as ICU does.
//
// [ISO 8601 format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
type isoFormat struct {
	extended bool // +01:30, or else +0130.
	utc      bool // Z for UTC, or else +0000.
	short    bool // +01 for whole hours.
	seconds  bool // The seconds unless 0, or else truncated.
}

// append appends an offset in seconds east of UTC in format o.
func (o isoFormat) append(dst []byte, offset int) []byte {
	if !o.seconds {
		offset = offset / 60 * 60
	}
	if o.utc && offset == 0 {
		return append(dst, 'Z')
	}
	sign := byte('+')
	if offset < 0 {
		sign, offset = '-', -offset
	}
	fields := [...]int{offset / 3600, offset / 60 % 60, offset % 60}
	last := 1
	switch {
	case fields[2] != 0:
		last = 2
	case o.short && fields[1] == 0:
		last = 0
	}
	dst = append(dst, sign)
	for i, n := range fields[:last+1] {
		if i > 0 && o.extended {
			dst = append(dst, ':')
		}
		if n < 10 {
			dst = append(dst, '0')
		}
		dst = strconv.AppendInt(dst, int64(n), 10)
	}
	return dst
}
