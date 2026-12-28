package demo

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/datetime"
)

var weekDemo = Demo{
	ID: "week",
	Default: State{
		"locales": WeekPresets[0].Locales,
		"date":    "2027-01-01",
		"fw":      "",
	},
	render: renderWeek,
}

// WeekPreset is a list of locales that differ in their week data.
type WeekPreset struct {
	Label, Locales string
}

var WeekPresets = []WeekPreset{
	{"First days", "en-US, de, pt-PT, ar-EG, fa-AF, en-MV, he-IL, hi-IN, ja"},
	{"Weekends", "en-US, he-IL, ar-SA, fa-IR, fa-AF, hi-IN, en-UG"},
	{"Week 1", "en-US, pt-BR, de, pt-PT, en-GB, ar-EG"},
	{"Keywords", "en-US-u-fw-mon, de-u-fw-sun, en-US-u-rg-dezzzz, und-u-sd-gbsct"},
}

// WeekDates are dates around the start of a year, which weeks split differently.
var WeekDates = []string{
	"2026-12-27", "2026-12-31", "2027-01-01", "2027-01-03", "2027-01-04",
}

// FirstDays are the values of the keyword fw.
var FirstDays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

type weekDay struct {
	Name    string
	Weekend bool
}

type weekRow struct {
	Tag, Dir, Err string
	// Days are the weekdays from the first day of the week.
	Days    [7]weekDay
	MinDays int
	Week    string // Such as 2026-W53.
}

type weekView struct {
	Lines []CodeLine
	Rows  []weekRow
	Err   string
}

func renderWeek(s State) templ.Component {
	var v weekView
	in := strings.TrimSpace(s["date"])
	t, err := time.Parse(time.DateOnly, in)
	if err != nil {
		v.Err = quote(in) + " isn't a date, such as 2027-01-01"
		return weekResult(v)
	}
	// The week from Sunday, January 3, 2027 names the days.
	sunday := time.Date(2027, time.January, 3, 12, 0, 0, 0, time.UTC)
	for _, l := range splitList(s["locales"]) {
		tag, err := parseTag(withKeyword(l, "fw", s["fw"]))
		if err != nil {
			v.Rows = append(v.Rows, weekRow{Tag: l, Err: err.Error()})
			continue
		}
		r := weekRow{Tag: tag.String(), Dir: dir(tag), MinDays: datetime.MinDaysOf(tag)}
		names, err := datetime.Skeleton(tag, "EEEEEE")
		if err != nil {
			v.Rows = append(v.Rows, weekRow{Tag: r.Tag, Err: err.Error()})
			continue
		}
		first := datetime.FirstDayOf(tag)
		for i := range r.Days {
			d := (first + time.Weekday(i)) % 7
			r.Days[i] = weekDay{
				Name:    names.Format(sunday.AddDate(0, 0, int(d))),
				Weekend: datetime.IsWeekend(tag, d),
			}
		}
		year, week := datetime.WeekOf(tag, t)
		r.Week = fmt.Sprintf("%d-W%02d", year, week)
		if v.Lines == nil {
			date := fmt.Sprintf("time.Date(%d, time.%s, %d, 0, 0, 0, 0, time.UTC)",
				t.Year(), t.Month(), t.Day())
			v.Lines = []CodeLine{
				{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"},
				{Code: "t := " + date},
				{Code: "datetime.FirstDayOf(tag)", Result: first.String()},
				{Code: "datetime.MinDaysOf(tag)", Result: strconv.Itoa(r.MinDays)},
				{
					Code:   "datetime.IsWeekend(tag, t.Weekday())",
					Result: strconv.FormatBool(datetime.IsWeekend(tag, t.Weekday())),
				},
				{
					Code:   "datetime.WeekOf(tag, t)",
					Result: fmt.Sprintf("%d, %d", year, week),
				},
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return weekResult(v)
}
