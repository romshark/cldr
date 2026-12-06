package number

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// TestNumberingSystems ensures that formats take the numbering system of the
// keyword nu as ICU does in testdata/systems.txt.
func TestNumberingSystems(t *testing.T) {
	file, err := os.Open("testdata/systems.txt")
	test.RequireNoErr(t, err)
	defer func() { _ = file.Close() }()
	type testCase struct {
		skeleton string
		x        float64
	}
	var cases []testCase
	lines := 0
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := s.Text()
		if c, ok := strings.CutPrefix(line, "#\t"); ok {
			// A case: a skeleton, (none) or (scientific), and a number.
			if skeleton, number, ok := strings.Cut(c, "\t"); ok {
				x, err := strconv.ParseFloat(number, 64)
				test.RequireNoErr(t, err)
				cases = append(cases, testCase{strings.TrimPrefix(skeleton, "(none)"), x})
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 1+len(cases) {
			t.Fatalf("line %q", line)
		}
		base, name, _ := strings.Cut(fields[0], "-u-nu-")
		if rootData(locale.MustParse(base), name) {
			continue
		}
		tag := locale.MustParse(fields[0])
		for i, c := range cases {
			if c.skeleton == "(scientific)" {
				test.RequireEqual(t,
					fields[1+i],
					str(Scientific(tag).FormatFloat(c.x)),
					"%s scientific", tag)
				continue
			}
			f, err := Skeleton(tag, c.skeleton)
			test.RequireNoErr(t, err, "%s %q", tag, c.skeleton)
			test.RequireEqual(t,
				fields[1+i],
				str(f.FormatFloat(c.x)),
				"%s %q", tag, c.skeleton)
			var g Format
			switch c.skeleton {
			case "":
				g = Decimal(tag)
			case "percent scale/100":
				g = Percent(tag)
			case "currency/EUR":
				g = Currency(tag, currency.EUR)
			case "currency/EUR sign-accounting":
				g = Accounting(tag, currency.EUR)
			default:
				continue
			}
			test.RequireEqual(t, fields[1+i], str(g.FormatFloat(c.x)), "%s %v", tag, c.x)
		}
		lines++
	}
	test.RequireNoErr(t, s.Err())
	if lines < 500 {
		t.Fatalf("only %d test lines", lines)
	}
}

// rootData reports whether the locale of tag takes the data of the root locale
// in the numbering system name, as most locales do in arab. ICU takes only the
// symbols of root there.
func rootData(tag locale.Tag, name string) bool {
	name, zero, ok := numberingSystemNamed(name)
	if !ok || name == "latn" || tag == locale.Root {
		return false
	}
	i, ok := find(tag, name, zero)
	return ok && strings.HasPrefix(localeIDs.Key(i), "und")
}
