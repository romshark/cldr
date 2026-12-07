package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // For the zones of transitions on systems without them.
)

// use is the use of the currency at index code in region, from the minute from
// until just before the minute to, in minutes since 1970 in UTC.
type use struct {
	region   string
	code     int
	from, to int
	tender   bool
	period   string // The attributes of the dates, for a comment.
}

// noStart and noEnd stand for a use without a known start or end,
// as in package currency.
const (
	noStart = math.MinInt32
	noEnd   = math.MaxInt32
)

// buildUses returns the uses of the currencies of codes in regions, by region
// and in the order of CLDR, where the first legal tender at a time is the primary one.
func buildUses(codes []code, regions map[string][]ModelUse) ([]use, error) {
	index := make(map[string]int, len(codes))
	for i, c := range codes {
		index[c.code] = i
	}
	var uses []use
	for _, r := range slices.Sorted(maps.Keys(regions)) {
		if len(r) != 2 || strings.Trim(r, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return nil, fmt.Errorf("%w: region %q", errUnsupported, r)
		}
		for _, m := range regions[r] {
			if len(m) != 1 {
				return nil, fmt.Errorf("%s: %d currencies in one element", r, len(m))
			}
			for c, attrs := range m {
				u, err := buildUse(r, index, c, attrs)
				if err != nil {
					return nil, fmt.Errorf("%s %s: %w", r, c, err)
				}
				uses = append(uses, u)
			}
		}
	}
	return uses, nil
}

// buildUse returns the use of the currency c in the region r with the attributes
// attrs, where index holds the indexes of the codes.
func buildUse(
	r string, index map[string]int, c string, attrs map[string]string,
) (use, error) {
	i, ok := index[c]
	if !ok {
		return use{}, errors.New("unknown currency")
	}
	u := use{region: r, code: i, from: noStart, to: noEnd, tender: true}
	var period []string
	for _, k := range slices.Sorted(maps.Keys(attrs)) {
		switch v := attrs[k]; k {
		case "_from", "_to", "_tz", "_to-tz":
			period = append(period, k[1:]+"="+v)
		case "_tender":
			if v != "true" && v != "false" {
				return use{}, fmt.Errorf("invalid tender %q", v)
			}
			u.tender = v == "true"
		default:
			return use{}, fmt.Errorf("%w: attribute %q", errUnsupported, k)
		}
	}
	u.period = strings.Join(period, " ")
	var err error
	if s := attrs["_from"]; s != "" {
		if u.from, err = minute(s, attrs["_tz"], 0); err != nil {
			return use{}, err
		}
	}
	// A date without a time ends at its end.
	if s := attrs["_to"]; s != "" {
		if u.to, err = minute(s, cmp.Or(attrs["_to-tz"], attrs["_tz"]), 1); err != nil {
			return use{}, err
		}
	}
	if u.from >= u.to {
		return use{}, fmt.Errorf("ends before it starts: %s", u.period)
	}
	return u, nil
}

// minute returns the minute since 1970 in UTC of the midnight that starts the day
// days after the date s, such as 2023-01-01, in the time zone tz, or UTC if empty.
func minute(s, tz string, days int) (int, error) {
	loc := time.UTC
	if tz != "" {
		var err error
		if loc, err = time.LoadLocation(tz); err != nil {
			return 0, err
		}
	}
	t, err := time.ParseInLocation(time.DateOnly, s, loc)
	if err != nil {
		return 0, err
	}
	sec := t.AddDate(0, 0, days).Unix()
	if sec%60 != 0 || sec/60 <= noStart || sec/60 >= noEnd {
		return 0, fmt.Errorf("%w: date %s in %s", errUnsupported, s, loc)
	}
	return int(sec / 60), nil
}
