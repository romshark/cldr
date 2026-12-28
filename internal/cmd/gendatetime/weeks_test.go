package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// newWeekData returns the week data of 001 with pairs of a field and a value,
// such as firstDay and US=sun.
func newWeekData(pairs ...string) *ModelWeekData {
	var d ModelWeekData
	w := &d.Supplemental.WeekData
	w.FirstDay = map[string]string{"001": "mon"}
	w.MinDays = map[string]string{"001": "1"}
	w.WeekendStart = map[string]string{"001": "sat"}
	w.WeekendEnd = map[string]string{"001": "sun"}
	fields := map[string]map[string]string{
		"firstDay": w.FirstDay, "minDays": w.MinDays,
		"weekendStart": w.WeekendStart, "weekendEnd": w.WeekendEnd,
	}
	for i := 0; i < len(pairs); i += 2 {
		k, v, _ := strings.Cut(pairs[i+1], "=")
		fields[pairs[i]][k] = v
	}
	return &d
}

// regionIndex returns the index of region in the regions of [weekTables].
func regionIndex(region string) int {
	return int(region[0]-'A')*26 + int(region[1]-'A')
}

// TestWeekTables ensures that [weekTables] fills in regions from 001, lists
// each week data once, 001 first, and ignores alternative data.
func TestWeekTables(t *testing.T) {
	weeks, regions, err := weekTables(newWeekData(
		"firstDay", "US=sun", "minDays", "DE=4", "minDays", "FR=4",
		"firstDay", "GB=mon", "firstDay", "GB-alt-variant=sun",
		"weekendStart", "IN=sun", "weekendStart", "IR=fri", "weekendEnd", "IR=fri",
		"firstDay", "AF=sat", "weekendStart", "AF=thu", "weekendEnd", "AF=fri",
		"weekendStart", "SA=fri", "weekendEnd", "SA=sat", "firstDay", "SA=sun",
	))
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, []weekData{
		{1, 1, 0b1000001}, // 001 and GB
		{6, 1, 0b0110000}, // AF
		{1, 4, 0b1000001}, // DE and FR
		{1, 1, 0b0000001}, // IN
		{1, 1, 0b0100000}, // IR
		{0, 1, 0b1100000}, // SA
		{0, 1, 0b1000001}, // US
	}, weeks)
	for region, index := range map[string]int{
		"AF": 1, "DE": 2, "FR": 2, "GB": 0, "IN": 3, "IR": 4, "SA": 5, "US": 6,
		"CH": 0, "ZZ": 0,
	} {
		test.RequireEqual(t, index, regions[regionIndex(region)], "%s", region)
	}
}

// TestWeekTablesErr ensures that [weekTables] fails on incomplete or invalid data
// and on regions other than 001 and AA to ZZ.
func TestWeekTablesErr(t *testing.T) {
	f := func(t *testing.T, d *ModelWeekData, expect string) {
		t.Helper()
		_, _, err := weekTables(d)
		test.RequireErrContains(t, err, expect)
	}

	d := newWeekData()
	delete(d.Supplemental.WeekData.WeekendEnd, "001")
	f(t, d, "no weekendEnd of 001")
	f(t, newWeekData("firstDay", "419=sun"), "unsupported: week data of 419")
	f(t, newWeekData("minDays", "us=4"), "unsupported: week data of us")
	f(t, newWeekData("minDays", "DE=0"), `minDays of DE "0": out of range`)
	f(t, newWeekData("minDays", "DE=8"), `minDays of DE "8": out of range`)
	f(t, newWeekData("minDays", "DE=x"), `minDays of DE "x": strconv.Atoi`)
	f(t, newWeekData("firstDay", "US=sunday"), `firstDay of US "sunday": unknown day`)
	f(t, newWeekData("weekendEnd", "001=xyz"), `weekendEnd of 001 "xyz": unknown day`)
}

// TestWriteWeeks ensures that [writeWeeks] lists each weekend from its first day
// and writes only the regions with their own data.
func TestWriteWeeks(t *testing.T) {
	weeks, regions, err := weekTables(newWeekData(
		"firstDay", "US=sun", "weekendStart", "IN=sun",
		"weekendStart", "AF=thu", "weekendEnd", "AF=fri",
		"weekendStart", "XA=mon", "weekendEnd", "XA=sun",
	))
	test.RequireNoErr(t, err)
	var b bytes.Buffer
	writeWeeks(&b, weeks, regions, []uint64{0, 0x5})
	out := b.String()
	for _, s := range [...]string{
		"var weeks = [...]weekData{\n" +
			"{1, 1, 0b1000001}, // mon 1 sat sun\n" +
			"{1, 1, 0b0110000}, // mon 1 thu fri\n" +
			"{1, 1, 0b0000001}, // mon 1 sun\n" +
			"{0, 1, 0b1000001}, // sun 1 sat sun\n" +
			"{1, 1, 0b1111111}, // mon 1 sat sun mon tue wed thu fri\n" +
			"}\n",
		"var regionWeeks = [26 * 26]uint8{\n" +
			"5: 1, // AF\n" +
			"221: 2, // IN\n" +
			"538: 3, // US\n" +
			"598: 4, // XA\n" +
			"}\n",
		"var regularRegions = [...]uint64{\n0,\n0x5,\n}\n",
	} {
		test.RequireTrue(t, strings.Contains(out, s), "%q in\n%s", s, out)
	}
}
