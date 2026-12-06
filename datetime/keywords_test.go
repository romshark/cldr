package datetime

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// keywordLines returns the fields of the lines of kind in testdata/keywords.txt,
// without the kind.
func keywordLines(t *testing.T, kind string) [][]string {
	t.Helper()
	file, err := os.Open("testdata/keywords.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	var lines [][]string
	s := bufio.NewScanner(file)
	for s.Scan() {
		if rest, ok := strings.CutPrefix(s.Text(), kind+"\t"); ok {
			lines = append(lines, strings.Split(rest, "\t"))
		}
	}
	test.RequireNoErr(t, s.Err())
	return lines
}

// TestTimeHourCycles ensures that [Time] has the formats of ICU in
// testdata/keywords.txt for the keyword hc.
func TestTimeHourCycles(t *testing.T) {
	lines := keywordLines(t, "time")
	for _, fields := range lines {
		if len(fields) != 5 {
			t.Fatalf("line %q", fields)
		}
		tag := locale.MustParse(fields[0])
		for l := Full; l <= Short; l++ {
			test.RequireEqual(t,
				fields[1+l],
				Time(tag, l).pattern,
				"%s %s", tag, lengthNames[l])
		}
	}
	if len(lines) < 500 {
		t.Fatalf("only %d test lines", len(lines))
	}
}

// TestSkeletonHourCycles ensures that [Skeleton] finds the patterns of ICU in
// testdata/keywords.txt for the keyword hc, and formats times with them as ICU does.
func TestSkeletonHourCycles(t *testing.T) {
	times := [...]time.Time{
		time.Date(2026, time.December, 5, 15, 4, 5, 678e6,
			time.FixedZone("", -(3*3600+30*60))),
		time.Date(2027, time.January, 4, 0, 8, 7, 9e6, time.FixedZone("", 3600)),
	}
	lines := keywordLines(t, "skeleton")
	for _, fields := range lines {
		if len(fields) != 3+len(times) {
			t.Fatalf("line %q", fields)
		}
		tag := locale.MustParse(fields[0])
		f, err := Skeleton(tag, fields[1])
		test.RequireNoErr(t, err, "%s %s", tag, fields[1])
		test.RequireEqual(t, fields[2], f.pattern, "%s %s", tag, fields[1])
		for i, tm := range times {
			test.RequireEqual(t,
				fields[3+i],
				f.Format(tm),
				"%s %s at %v", tag, fields[1], tm)
		}
	}
	if len(lines) < 1000 {
		t.Fatalf("only %d test lines", len(lines))
	}
}

// TestNumberingSystems ensures that [Date], [Time] and [Skeleton] write the digits
// and decimal separators of ICU in testdata/keywords.txt for the keyword nu.
func TestNumberingSystems(t *testing.T) {
	tm := time.Date(2026, time.December, 5, 15, 4, 5, 678e6,
		time.FixedZone("", -(3*3600+30*60)))
	lines := keywordLines(t, "digits")
	for _, fields := range lines {
		if len(fields) != 4 {
			t.Fatalf("line %q", fields)
		}
		tag := locale.MustParse(fields[0])
		test.RequireEqual(t, fields[1], Date(tag, Short).Format(tm), "%s date", tag)
		test.RequireEqual(t, fields[2], Time(tag, Full).Format(tm), "%s time", tag)
		f, err := Skeleton(tag, "HmsSSS")
		test.RequireNoErr(t, err, "%s", tag)
		test.RequireEqual(t, fields[3], f.Format(tm), "%s skeleton", tag)
	}
	if len(lines) < 200 {
		t.Fatalf("only %d test lines", len(lines))
	}
}
