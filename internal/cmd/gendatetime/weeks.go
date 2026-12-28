package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// ModelWeekData holds the [week data] of regions. Regions missing from a map
// take the value of 001.
//
// [week data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data
type ModelWeekData struct {
	Supplemental struct {
		WeekData struct {
			// MinDays maps regions to the days that week 1 of a year needs.
			MinDays map[string]string `json:"minDays"`
			// FirstDay, WeekendStart and WeekendEnd map regions to days, such as sun.
			FirstDay     map[string]string `json:"firstDay"`
			WeekendStart map[string]string `json:"weekendStart"`
			WeekendEnd   map[string]string `json:"weekendEnd"`
		} `json:"weekData"`
	} `json:"supplemental"`
}

// weekData mirrors the weekData of package datetime.
type weekData struct {
	firstDay, minDays int
	weekend           int // Bit d marks day d of [weekdays] as a weekend day.
}

// weekTables returns the distinct week data of regions, that of 001 first,
// and the index in them of each region from AA to ZZ.
// It ignores alternative data, such as GB-alt-variant.
func weekTables(data *ModelWeekData) ([]weekData, [26 * 26]int, error) {
	var regions [26 * 26]int
	d := &data.Supplemental.WeekData
	fields := [...]struct {
		name   string
		values map[string]string
	}{
		{"firstDay", d.FirstDay},
		{"minDays", d.MinDays},
		{"weekendStart", d.WeekendStart},
		{"weekendEnd", d.WeekendEnd},
	}
	keys := map[string]bool{"001": true}
	for _, f := range fields {
		if _, ok := f.values["001"]; !ok {
			return nil, regions, fmt.Errorf("no %s of 001", f.name)
		}
		for k := range f.values {
			if !strings.Contains(k, "-alt-") {
				keys[k] = true
			}
		}
	}
	var weeks set[weekData]
	for _, k := range slices.SortedFunc(maps.Keys(keys), func(a, b string) int {
		// 001 comes first.
		return strings.Compare(strings.TrimPrefix(a, "001"), strings.TrimPrefix(b, "001"))
	}) {
		letters := len(k) == 2 && strings.Trim(k, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
		if k != "001" && !letters {
			return nil, regions, fmt.Errorf("%w: week data of %s", errUnsupported, k)
		}
		var values [len(fields)]int
		for i, f := range fields {
			v, ok := f.values[k]
			if !ok {
				v = f.values["001"]
			}
			var err error
			if f.name == "minDays" {
				values[i], err = strconv.Atoi(v)
				if err == nil && (values[i] < 1 || values[i] > 7) {
					err = errors.New("out of range")
				}
			} else if values[i] = slices.Index(weekdays[:], v); values[i] < 0 {
				err = errors.New("unknown day")
			}
			if err != nil {
				return nil, regions, fmt.Errorf("%s of %s %q: %w", f.name, k, v, err)
			}
		}
		w := weekData{firstDay: values[0], minDays: values[1]}
		for day := values[2]; ; day = (day + 1) % 7 {
			w.weekend |= 1 << day
			if day == values[3] {
				break
			}
		}
		i := weeks.add(w)
		if k != "001" {
			regions[int(k[0]-'A')*26+int(k[1]-'A')] = i
		}
	}
	if len(weeks.items) > 1<<8 {
		return nil, regions, errors.New("too many week data for uint8")
	}
	return weeks.items, regions, nil
}

// writeWeeks writes the tables of [weekTables] and the regular regions
// that [gen.RegularRegions] returns.
func writeWeeks(
	b *bytes.Buffer, weeks []weekData, regions [26 * 26]int, regular []uint64,
) {
	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("\n// weeks holds the distinct [week data] of regions, that of 001 first.\n")
	writef("//\n// [week data]: %s\n",
		"https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data")
	writef("var weeks = [...]weekData{\n")
	for _, w := range weeks {
		isWeekend := func(d int) bool { return w.weekend&(1<<(d%7)) != 0 }
		// List the weekend from its first day, as in sat sun.
		start := 0
		for start < 6 && (!isWeekend(start) || isWeekend(start+6)) {
			start++
		}
		var weekend []string
		for d := start; d < start+7 && isWeekend(d); d++ {
			weekend = append(weekend, weekdays[d%7])
		}
		writef("{%d, %d, %#07b}, // %s %d %s\n", w.firstDay, w.minDays, w.weekend,
			weekdays[w.firstDay], w.minDays, strings.Join(weekend, " "))
	}
	writef("}\n\n")

	writef("// regionWeeks holds the index in weeks of each region from AA to ZZ.\n")
	writef("var regionWeeks = [26 * 26]uint8{\n")
	for i, w := range regions {
		if w != 0 {
			writef("%d: %d, // %c%c\n", i, w, 'A'+i/26, 'A'+i%26)
		}
	}
	writef("}\n\n")

	writef("// regularRegions holds a bit for each regular region from AA to ZZ.\n")
	writef("var regularRegions = [...]uint64{\n")
	for _, w := range regular {
		if w == 0 {
			writef("0,\n")
		} else {
			writef("%#x,\n", w)
		}
	}
	writef("}\n")
}
