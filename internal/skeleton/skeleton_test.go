package skeleton

import (
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestRowOf ensures that [RowOf] returns the last row of a letter whose MinLen
// n reaches, and fails on letters of no field.
func TestRowOf(t *testing.T) {
	f := func(t *testing.T, c byte, n int, expect Row) {
		t.Helper()
		actual, ok := RowOf(c, n)
		test.RequireTrue(t, ok, "%c%d", c, n)
		test.RequireEqual(t, expect, actual, "%c%d", c, n)
	}

	f(t, 'M', 1, Row{'M', Month, numeric, 1})
	f(t, 'M', 2, Row{'M', Month, numeric, 1})
	f(t, 'M', 3, Row{'M', Month, short, 3})
	f(t, 'M', 5, Row{'M', Month, narrow, 5})
	f(t, 'M', 9, Row{'M', Month, narrow, 5})
	f(t, 'E', 2, Row{'E', Weekday, short, 1})
	f(t, 'E', 6, Row{'E', Weekday, shorter, 6})
	f(t, 'd', 3, Row{'d', Day, short, 3})
	f(t, 'B', 4, Row{'B', DayPeriod, long - 3*delta, 4})
	f(t, 'j', 2, Row{'j', Hour, numeric + 6*delta, 1})
	f(t, 'x', 4, Row{'x', Zone, long - delta, 4})
	for _, c := range []byte("finoptINPRT1 '") {
		_, ok := RowOf(c, 1)
		test.RequireFalse(t, ok, "%c", c)
	}
}

// TestFirstRow ensures that [FirstRow] returns the first row of a field.
func TestFirstRow(t *testing.T) {
	test.RequireEqual(t, Row{'s', Second, numeric, 1}, FirstRow(Second))
	test.RequireEqual(t, Row{'a', DayPeriod, short, 1}, FirstRow(DayPeriod))
	test.RequireEqual(t, Row{'v', Zone, short - 2*delta, 1}, FirstRow(Zone))
}

// TestSupported ensures that [Supported] reports the fields that package datetime
// formats.
func TestSupported(t *testing.T) {
	for s := range strings.FieldsSeq("G GGGGG y yyyyyyyyyy Y YY YYYYYYYYYY u uu r " +
		"Q QQQQQ q qqqqq MMMMM MMMMMM MMMMMMMMMM LLLLL w www W WWW d dd D DDDD F FF " +
		"g gggggggggg E EEEEEE e ee eee eeeeee c cc cccccc a aaaaa b bbbbbb B BBBBBB " +
		"h hhh H HH K KK k kk m mm s ss S SSSSSSSSSSSSS A AAAAAAAAAA z zzzz " +
		"Z ZZZZZ O OOOO v vvvv V VVVV X XXXXX x xxxxx") {
		test.RequireTrue(t, Supported(s[0], len(s)), s)
	}
	for s := range strings.FieldsSeq("GGGGGG yyyyyyyyyyy YYYYYYYYYYY QQQQQQ qqqqqq " +
		"MMMMMMMMMMM ddd EEEEEEE eeeeeee ccccccc bbbbbbb BBBBBBB SSSSSSSSSSSSSS " +
		"zzzzz ZZZZZZ OO vv VVVVV XXXXXX xxxxxx U l j J C") {
		test.RequireFalse(t, Supported(s[0], len(s)), s)
	}
}

// TestSkeletonOnly ensures that [SkeletonOnly] reports the fields of quarters,
// weeks, the numeric days of the week, b and V.
func TestSkeletonOnly(t *testing.T) {
	for s := range strings.FieldsSeq("Q QQQQ q w W Y b e ee c cc V VVVV") {
		test.RequireTrue(t, SkeletonOnly(s[0], len(s)), s)
	}
	const others = "G y M L d E eee cccc a B h H K k m s S z Z O v X x D"
	for s := range strings.FieldsSeq(others) {
		test.RequireFalse(t, SkeletonOnly(s[0], len(s)), s)
	}
}

// TestSplit ensures that [Tokens.Split] splits patterns into runs of a letter
// and single characters, as FormatParser does.
func TestSplit(t *testing.T) {
	f := func(t *testing.T, p string, expect ...string) {
		t.Helper()
		var tokens Tokens
		tokens.Split(p)
		var actual []string
		for i := range tokens.N {
			actual = append(actual, tokens.Token(p, i))
		}
		test.RequireDeepEqual(t, expect, actual, "%q", p)
	}

	f(t, "")
	f(t, "yyyy-MM-dd", "yyyy", "-", "MM", "-", "dd")
	f(t, "h 'o''clock' a",
		"h", " ", "'", "o", "'", "'", "c", "l", "o", "c", "k", "'", " ", "a")
	f(t, "y年M月", "y", "年", "M", "月")
	f(t, "y\U0001F600d", "y", "\U0001F600", "d")
	// FormatParser stops after 50 tokens, counting a character outside
	// the BMP as two.
	ab, smileys := strings.Repeat("ab", 30), strings.Repeat("\U0001F600", 30)
	f(t, ab, strings.Split(ab[:50], "")...)
	f(t, smileys, strings.Split(smileys[:25*4], "")...)
}

// TestQuoted ensures that [Tokens.Quoted] returns quoted text, doubled quotes
// included, and the index of its last token.
func TestQuoted(t *testing.T) {
	f := func(t *testing.T, p string, i int, expect string, expectEnd int) {
		t.Helper()
		var tokens Tokens
		tokens.Split(p)
		actual, end := tokens.Quoted(p, i)
		test.RequireEqual(t, expect, actual, "%q %d", p, i)
		test.RequireEqual(t, expectEnd, end, "%q %d", p, i)
	}

	f(t, "h 'o''clock' a", 2, "'o''clock'", 11)
	f(t, "'at' h", 0, "'at'", 3)
	f(t, "''h", 0, "''", 1)
	// Unterminated quoted text runs to the end.
	f(t, "h 'at", 2, "'at", 5)
}

// TestSeparator ensures that [Tokens.Separator] reports separators as
// FormatParser::isPatternSeparator does, with its quirk for dots.
func TestSeparator(t *testing.T) {
	f := func(t *testing.T, p string, i int, expect bool) {
		t.Helper()
		var tokens Tokens
		tokens.Split(p)
		test.RequireEqual(t, expect, tokens.Separator(p, i), "%q %d", p, i)
	}

	f(t, "d, y", 1, true)
	f(t, "d, y", 2, true)
	f(t, "d-y", 1, true)
	f(t, "d/y", 1, false)
	f(t, "d.y", 1, false)
	f(t, "d y", 0, false)
	f(t, ".d", 0, true)
	f(t, "..yy", 2, true)
}

// TestParse ensures that [Parse] returns the skeleton of a skeleton or pattern
// as DateTimeMatcher::set does.
func TestParse(t *testing.T) {
	f := func(t *testing.T, p, expect, expectBase string) {
		t.Helper()
		s := Parse(p)
		test.RequireEqual(t, expect, s.String(), "%q", p)
		test.RequireEqual(t, expectBase, s.BaseString(), "%q", p)
	}

	f(t, "", "", "")
	f(t, "yMMMd", "yMMMd", "yMMMd")
	f(t, "d MMM y", "yMMMd", "yMMMd")
	f(t, "yyMMMMdd", "yyMMMMdd", "yMMMMd")
	f(t, "EEEE", "EEEE", "EEEE")
	f(t, "EE", "EE", "E")
	f(t, "zzzz", "zzzz", "zzzz")
	// Quoted text and letters of no field don't count.
	f(t, "h 'o''clock' a", "ah", "ah")
	f(t, "yi", "y", "y")
	// The last of two fields of a kind counts.
	f(t, "Eyccc", "yccc", "yccc")
	// Minutes with fractional seconds take seconds.
	f(t, "mSSS", "msSSS", "msS")
	// h and K take a day period, which H and k drop.
	f(t, "hm", "ahm", "ahm")
	f(t, "Km", "aKm", "aKm")
	f(t, "Bhm", "Bhm", "Bhm")
	f(t, "Hma", "Hm", "Hm")
	f(t, "kmB", "km", "km")

	s := Parse("MMM")
	test.RequireEqual(t, short, s.Types[Month])
	s = Parse("MM")
	test.RequireEqual(t, numeric+2, s.Types[Month])
}

// TestCanonical ensures that [Canonical] returns the fields of [Parse] in order
// without the day period that Parse adds.
func TestCanonical(t *testing.T) {
	for p, expect := range map[string]string{
		"":          "",
		"dMMMy":     "yMMMd",
		"MdM":       "Md",
		"mSSS":      "msSSS",
		"hm":        "hm",
		"Kmb":       "bKm",
		"jmB":       "jm",
		"JmB":       "Jm",
		"yMMMEdjmB": "yMMMEdjm",
		"h 'h' a":   "ah",
	} {
		test.RequireEqual(t, expect, Canonical(p), "%q", p)
	}
}

// TestFirstLetter ensures that [Skeleton.FirstLetter] returns the letter
// of the first base field, or 0.
func TestFirstLetter(t *testing.T) {
	for p, expect := range map[string]byte{"yMMMd": 'y', "hm": 'a', "LLLd": 'L', "": 0} {
		s := Parse(p)
		test.RequireEqual(t, expect, s.FirstLetter(), "%q", p)
	}
}

// TestMask ensures that [Skeleton.Mask] returns the fields of a skeleton.
func TestMask(t *testing.T) {
	s := Parse("yMd")
	test.RequireEqual(t, uint32(1<<Year|1<<Month|1<<Day), s.Mask())
	s = Parse("hm")
	test.RequireEqual(t, uint32(1<<DayPeriod|1<<Hour|1<<Minute), s.Mask())
}

// TestDistance ensures that [Skeleton.Distance] adds the differences of types,
// and costs for the fields in the mask that the trial lacks or has in excess.
func TestDistance(t *testing.T) {
	f := func(
		t *testing.T, s, trial string, mask uint32, expect int, missing, extra uint32,
	) {
		t.Helper()
		a, b := Parse(s), Parse(trial)
		d, m, e := a.Distance(&b, mask)
		test.RequireEqual(t, expect, d, "%s %s", s, trial)
		test.RequireEqual(t, missing, m, "%s %s", s, trial)
		test.RequireEqual(t, extra, e, "%s %s", s, trial)
	}
	const all = 1<<NumFields - 1

	f(t, "yMMMd", "yMMMd", all, 0, 0, 0)
	f(t, "yMMMd", "yMMMMd", all, 1, 0, 0)
	f(t, "yMMMd", "yMd", all, numeric+1-short, 0, 0)
	f(t, "yMMMd", "MMMd", all, missingField, 1<<Year, 0)
	f(t, "MMMd", "yMMMd", all, extraField, 0, 1<<Year)
	f(t, "yMMMd", "Ed", all, 2*missingField+extraField, 1<<Year|1<<Month, 1<<Weekday)
	// The fields outside the mask count as missing from s.
	f(t, "yMMMd", "MMMd", ^uint32(1<<Year), 0, 0, 0)
	f(t, "yMMMd", "yMMMd", ^uint32(1<<Year), extraField, 0, 1<<Year)
}
