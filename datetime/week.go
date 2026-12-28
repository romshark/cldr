package datetime

import (
	"time"

	"github.com/romshark/cldr/locale"
)

// weekData is the [week data] of a region.
//
// [week data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data
type weekData struct {
	firstDay, minDays uint8
	weekend           uint8 // Bit d marks [time.Weekday] d as a weekend day.
}

// FirstDayOf returns the first day of the week in the region of tag,
// or the day that the [keyword fw] of tag sets:
//
//	datetime.FirstDayOf(locale.MustParse("en-US"))          // Sunday
//	datetime.FirstDayOf(locale.MustParse("de"))             // Monday
//	datetime.FirstDayOf(locale.MustParse("en-US-u-fw-mon")) // Monday
//
// The region comes from the [keyword rg], as in en-US-u-rg-dezzzz, or else from
// [locale.Tag.Region], the [keyword sd] or [locale.Tag.Maximize], in that order.
//
// [keyword fw]: https://www.unicode.org/reports/tr35/#UnicodeFirstDayIdentifier
// [keyword rg]: https://www.unicode.org/reports/tr35/#RegionOverride
// [keyword sd]: https://www.unicode.org/reports/tr35/#UnicodeSubdivisionIdentifier
func FirstDayOf(tag locale.Tag) time.Weekday {
	if d, ok := keywordDay(tag.Keyword("fw")); ok {
		return d
	}
	return time.Weekday(weekOf(tag).firstDay)
}

// MinDaysOf returns how many days of a year its first week needs in the region
// of tag, as [FirstDayOf] finds it, such as 4 in Germany and 1 in the US.
func MinDaysOf(tag locale.Tag) int { return int(weekOf(tag).minDays) }

// IsWeekend reports whether d is a weekend day in the region of tag,
// as [FirstDayOf] finds it. The weekend is Friday and Saturday in Israel,
// and only Sunday in India.
func IsWeekend(tag locale.Tag, d time.Weekday) bool {
	return uint(d) < 7 && weekOf(tag).weekend&(1<<d) != 0
}

// WeekOf is like [time.Time.ISOWeek], but numbers the weeks by tag.
// They start on the day of [FirstDayOf], and week 1 is the first
// with at least [MinDaysOf] days of the year:
//
//	t := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC) // A Friday.
//	datetime.WeekOf(locale.MustParse("en-US"), t) // 2027, 1
//	datetime.WeekOf(locale.MustParse("de"), t)    // 2026, 53
func WeekOf(tag locale.Tag, t time.Time) (year, week int) {
	first, minDays := weekRules(tag)
	return weekNumber(t, first, minDays)
}

// weekRules returns [FirstDayOf] and [MinDaysOf] of tag.
func weekRules(tag locale.Tag) (first time.Weekday, minDays int) {
	w := weekOf(tag)
	first, ok := keywordDay(tag.Keyword("fw"))
	if !ok {
		first = time.Weekday(w.firstDay)
	}
	return first, int(w.minDays)
}

// weekNumber is [WeekOf] with weeks that start on first
// and a week 1 of at least minDays days.
func weekNumber(t time.Time, first time.Weekday, minDays int) (year, week int) {
	year = t.Year()
	day := t.YearDay() - 1
	// January 1 is day jan1 of its week, from 0.
	jan1 := ((int(t.Weekday()-first)-day)%7 + 7) % 7
	start := week1(jan1, minDays)
	if day < start {
		n := daysIn(year - 1)
		return year - 1, (day+n-week1((jan1-n%7+7)%7, minDays))/7 + 1
	}
	n := daysIn(year)
	if day >= n+week1((jan1+n)%7, minDays) {
		return year + 1, 1
	}
	return year, (day-start)/7 + 1
}

// weekOfMonth returns the week of the month of t with weeks that start on first and
// a week 1 of at least minDays days. As in ICU, the days before week 1 are in week 0.
func weekOfMonth(t time.Time, first time.Weekday, minDays int) int {
	day := t.Day() - 1
	// The 1st is day d1 of its week, from 0.
	d1 := ((int(t.Weekday()-first)-day)%7 + 7) % 7
	week := (day + d1) / 7
	if 7-d1 >= minDays {
		week++
	}
	return week
}

// week1 returns the day on which week 1 starts, counted from January 1 as 0,
// when January 1 is day jan1 of its week.
func week1(jan1, minDays int) int {
	if 7-jan1 >= minDays {
		return -jan1
	}
	return 7 - jan1
}

// daysIn returns the number of days in year.
func daysIn(year int) int {
	if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		return 366
	}
	return 365
}

// keywordDay returns the day of a value of the keyword fw, such as Monday for mon.
func keywordDay(v string) (time.Weekday, bool) {
	switch v {
	case "sun":
		return time.Sunday, true
	case "mon":
		return time.Monday, true
	case "tue":
		return time.Tuesday, true
	case "wed":
		return time.Wednesday, true
	case "thu":
		return time.Thursday, true
	case "fri":
		return time.Friday, true
	case "sat":
		return time.Saturday, true
	}
	return 0, false
}

// weekOf returns the week data of the region of tag, or else that of 001.
func weekOf(tag locale.Tag) weekData {
	r, ok := regionOf(tag)
	if !ok {
		return weeks[0]
	}
	return weeks[regionWeeks[int(r[0]-'A')*26+int(r[1]-'A')]]
}

// regionOf returns the region of tag as ICU's ulocimp_getRegionForSupplementalData
// finds it with inferRegion, and false for regions of digits, such as 419.
func regionOf(tag locale.Tag) ([2]byte, bool) {
	if r, ok := keywordRegion(tag.Keyword("rg")); ok {
		return r, true
	}
	r := tag.Region()
	if r == "" {
		if r, ok := keywordRegion(tag.Keyword("sd")); ok {
			return r, true
		}
		r = tag.Maximize().Region()
	}
	if len(r) != 2 {
		return [2]byte{}, false
	}
	return [2]byte{r[0], r[1]}, true
}

// keywordRegion returns the region of a value of the keyword rg or sd,
// such as US for usca. Like ICU, it rejects regions that aren't regular.
func keywordRegion(v string) ([2]byte, bool) {
	// Keywords without a value are true. ICU reads them as yes, the region YE.
	if v == "true" ||
		len(v) < 3 || len(v) > 6 || !isLetter(v[0]) || !isLetter(v[1]) {
		return [2]byte{}, false
	}
	r := [2]byte{v[0] &^ 0x20, v[1] &^ 0x20}
	i := int(r[0]-'A')*26 + int(r[1]-'A')
	return r, regularRegions[i/64]>>(i%64)&1 != 0
}
