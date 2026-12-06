package datetime

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/locale"
)

// entry is a pattern of a locale with its skeleton, which comes from
// an [available format] if specified, or else from the pattern.
//
// [available format]: https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems
type entry struct {
	skeleton, pattern uint16 // Indexes in [skeletons] and for [pattern].
	specified         bool
}

var (
	loadOnce sync.Once
	parsed   *[len(skeletons)]skeleton.Skeleton
)

// load sets [skeletonItems] and returns the parsed [skeletons]. Only [Skeleton]
// calls it, so that the linker drops these tables from programs without it.
func load() *[len(skeletons)]skeleton.Skeleton {
	loadOnce.Do(func() {
		skeletonItems.names = items{
			skeletonNames, skeletonNameOffsets[:], skeletonNameWraps[:],
		}
		skeletonItems.patterns = items{
			skeletonPatterns, skeletonPatternOffsets[:], skeletonPatternWraps[:],
		}
		parsed = new([len(skeletons)]skeleton.Skeleton)
		for i, s := range skeletons {
			parsed[i] = skeleton.Parse(s)
		}
	})
	return parsed
}

var (
	errSyntax      = errors.New("invalid skeleton")
	errUnsupported = errors.New("unsupported field")
)

// Skeleton returns the format that ICU 79 picks for the [skeleton] s
// in the locale that tag identifies:
//
//	t := time.Date(2026, time.December, 5, 15, 4, 0, 0, time.UTC)
//	f, _ := datetime.Skeleton(locale.MustParse("de"), "yMMMdjm")
//	f.Format(t) // 5. Dez. 2026, 15:04
//
// Skeleton fails on the [hour field] C, and on fields of s or of the format
// that package datetime doesn't support, such as [weeks], [quarters]
// and the [day period] b.
//
// [skeleton]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
// [hour field]: https://www.unicode.org/reports/tr35/tr35-dates.html#Mapping_Requested_Time_Skeletons_To_Patterns
// [weeks]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-week
// [quarters]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-quarter
// [day period]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-period
func Skeleton(tag locale.Tag, s string) (Format, error) {
	if err := checkSkeleton(s); err != nil {
		return Format{}, fmt.Errorf("datetime: skeleton %q: %w", s, err)
	}
	g := generator{l: &locales[lookup(tag)], parsed: load()}
	p := g.bestPattern(s, hourLetter(tag))
	if field, ok := unsupportedField(p); ok {
		return Format{}, fmt.Errorf("datetime: skeleton %q: %w %s in pattern %q",
			s, errUnsupported, field, p)
	}
	l := g.l
	// ICU writes numeric months in Roman numerals only in the standard formats.
	if l.monthNumerals != 0 {
		c := *l
		c.monthNumerals = 0
		l = &c
	}
	return Format{p, l}, nil
}

// checkSkeleton fails on letters of no field, on C, and on [unsupportedFields].
// [Skeleton] checks the pattern that s selects separately.
func checkSkeleton(s string) error {
	if s == "" {
		return fmt.Errorf("%w: no fields", errSyntax)
	}
	for i := 0; i < len(s); {
		c := s[i]
		j := i + 1
		for j < len(s) && s[j] == c {
			j++
		}
		switch row, ok := skeleton.RowOf(c, j-i); {
		case c == 'j' || c == 'J':
		case !isLetter(c):
			return fmt.Errorf("%w: %q", errSyntax, c)
		case c == 'C':
			return fmt.Errorf("%w %c", errUnsupported, c)
		case !ok:
			return fmt.Errorf("%w: unknown field %s", errSyntax, s[i:j])
		case unsupportedFields&(1<<row.Field) != 0:
			return fmt.Errorf("%w %c", errUnsupported, c)
		}
		i = j
	}
	return nil
}

// unsupportedFields holds the fields that package datetime writes
// with no letter, such as weeks.
const unsupportedFields = 1<<skeleton.Quarter | 1<<skeleton.WeekOfYear |
	1<<skeleton.WeekOfMonth | 1<<skeleton.DayOfYear | 1<<skeleton.DayOfWeekInMonth

// unsupportedField returns the first field of pattern p that package datetime
// doesn't support, if any.
func unsupportedField(p string) (string, bool) {
	for i := 0; i < len(p); {
		switch c := p[i]; {
		case c == '\'':
			j := strings.IndexByte(p[i+1:], '\'')
			if j < 0 {
				return "", false
			}
			i += j + 2
		case isLetter(c):
			j := i + 1
			for j < len(p) && p[j] == c {
				j++
			}
			if !skeleton.Supported(c, j-i) {
				return p[i:j], true
			}
			i = j
		default:
			i++
		}
	}
	return "", false
}

// hourLetter returns the [hour field that the locale of tag prefers], h or H,
// as DateTimePatternGenerator::getAllowedHourFormats does.
//
// [hour field that the locale of tag prefers]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
func hourLetter(tag locale.Tag) byte {
	lang, region := tag.Language(), tag.Region()
	if lang == "und" || region == "" {
		m := tag.Maximize()
		lang, region = m.Language(), m.Region()
	}
	if region == "" {
		region = "001"
	}
	_, hour12 := phash.Find(&hour12Regions, region)
	var buf [16]byte
	key := append(append(append(buf[:0], lang...), '-'), region...)
	if _, ok := phash.Find(&hour12Regions, key); ok {
		hour12 = !hour12
	}
	if hour12 {
		return 'h'
	}
	return 'H'
}

// Masks of fields, as getBestPattern and getBestAppending use them.
const (
	dateFields        = 1<<skeleton.DayPeriod - 1
	timeFields        = 1<<skeleton.NumFields - 1 - dateFields
	fractionField     = 1 << skeleton.FractionalSecond
	secondAndFraction = 1<<skeleton.Second | fractionField
)

// generator holds the state of ICU's DateTimePatternGenerator.
type generator struct {
	l      *localeData
	parsed *[len(skeletons)]skeleton.Skeleton
	req    skeleton.Skeleton // The requested skeleton, with j and J replaced.
	hour   byte              // The preferred hour field, h or H.
	capJ   bool              // The skeleton has J.
	// The fields that the last pattern of bestRaw lacks and has in excess.
	missing, extra uint32
	tokens         skeleton.Tokens
}

// bestPattern returns the pattern for skeleton s as getBestPattern does
// without options, where the locale prefers the hour field hour.
func (g *generator) bestPattern(s string, hour byte) string {
	g.hour = hour
	g.req = skeleton.Parse(g.mapMetacharacters(s))
	p, specified := g.bestRaw(math.MaxUint32)
	if g.missing == 0 && g.extra == 0 {
		return g.adjust(p, specified, false)
	}
	needed := g.req.Mask()
	date := g.bestAppending(needed & dateFields)
	tm := g.bestAppending(needed & timeFields)
	switch {
	case date == "":
		return tm
	case tm == "":
		return date
	}
	length := Short
	switch g.req.Base[skeleton.Month].Len {
	case 4:
		length = Long
		if g.req.Base[skeleton.Weekday].Len > 0 {
			length = Full
		}
	case 3:
		length = Medium
	}
	return format(name(g.l.dateTime+uint16(length)), tm, date)
}

// mapMetacharacters returns s with [j and J] replaced, as mapSkeletonMetacharacters
// does. checkSkeleton rejects C.
//
// [j and J]: https://www.unicode.org/reports/tr35/tr35-dates.html#Mapping_Requested_Time_Skeletons_To_Patterns
func (g *generator) mapMetacharacters(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case 'j':
			extra := 0
			for i+1 < len(s) && s[i+1] == 'j' {
				extra++
				i++
			}
			// Even counts ask for two digits. j and jj ask for abbreviated
			// day periods, jjj and jjjj for wide ones, and longer runs for narrow ones.
			if g.hour == 'h' {
				periods := 1
				if extra >= 2 {
					periods = 3 + extra>>1
				}
				b.WriteString(strings.Repeat("a", periods))
			}
			b.WriteString(strings.Repeat(string(g.hour), 1+extra&1))
		case 'J':
			b.WriteByte('H')
			g.capJ = true
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// bestRaw returns the pattern nearest to the requested fields in mask, and its
// skeleton if an available format specifies it, as getBestRaw does.
// It sets g.missing and g.extra.
func (g *generator) bestRaw(mask uint32) (string, *skeleton.Skeleton) {
	best, bestMissing := math.MaxInt32, -1
	var p string
	var specified *skeleton.Skeleton
	for i := g.l.entries; entryLists[i] != 0; i++ {
		e := &entries[entryLists[i]]
		trial := &g.parsed[e.skeleton]
		if !yearLengthIsCompatible(&g.req, trial) {
			continue
		}
		dist, missing, extra := g.req.Distance(trial, mask)
		// At equal distances, ICU prefers the larger mask of missing fields.
		if dist < best || dist == best && bestMissing < int(missing) {
			best, bestMissing = dist, int(missing)
			p, specified = pattern(e.pattern), nil
			if e.specified {
				specified = trial
			}
			g.missing, g.extra = missing, extra
			if dist == 0 {
				break
			}
		}
	}
	return p, specified
}

// yearLengthIsCompatible reports false if req asks for a numeric year other
// than yy and trial has yy.
func yearLengthIsCompatible(req, trial *skeleton.Skeleton) bool {
	if req.Types[skeleton.Year] <= 0 || trial.Types[skeleton.Year] <= 0 {
		return true
	}
	return trial.Fields[skeleton.Year].Len != 2 || req.Fields[skeleton.Year].Len == 2
}

// adjust returns p with its fields adjusted to the requested skeleton,
// as adjustFieldTypes does without options. specified is the skeleton of p
// if an available format specifies it. With fraction, adjust appends
// the requested fraction of seconds to the seconds.
func (g *generator) adjust(p string, specified *skeleton.Skeleton, fraction bool) string {
	var b strings.Builder
	t := &g.tokens
	t.Split(p)
	for i := 0; i < t.N; i++ {
		field := t.Token(p, i)
		if field[0] == '\'' {
			var quoted string
			quoted, i = t.Quoted(p, i)
			b.WriteString(quoted)
			continue
		}
		if t.Separator(p, i) {
			b.WriteString(field)
			continue
		}
		row, ok := skeleton.RowOf(field[0], len(field))
		f := int(row.Field)
		switch {
		case !ok:
			b.WriteString(field)
		case fraction && f == skeleton.Second:
			b.WriteString(field)
			b.WriteString(name(g.l.decimal))
			s := g.req.Fields[skeleton.FractionalSecond]
			b.WriteString(strings.Repeat(string(s.Letter), int(s.Len)))
		case g.req.Types[f] != 0:
			c, n := g.adjustField(field, row, specified)
			b.WriteString(strings.Repeat(string(c), n))
		default:
			b.WriteString(field)
		}
	}
	return b.String()
}

// adjustField returns the letter and length of field, whose row is row,
// for the requested skeleton.
func (g *generator) adjustField(
	field string, row skeleton.Row, specified *skeleton.Skeleton,
) (byte, int) {
	f := int(row.Field)
	req := g.req.Fields[f]
	reqLen := int(req.Len)
	if req.Letter == 'E' && reqLen < 3 {
		reqLen = 3 // E and EE are EEE.
	}
	n := reqLen
	switch {
	case f == skeleton.Hour || f == skeleton.Minute || f == skeleton.Second:
		// Without options, ICU keeps the lengths of the locale.
		n = len(field)
	case specified != nil && req.Letter != 'c' && req.Letter != 'e':
		// ICU keeps the field if its skeleton has the requested length,
		// or if only one of the two is numeric.
		sameLen := int(specified.Fields[f].Len) == reqLen
		if sameLen || (row.Type > 0) != (g.req.Types[f] > 0) {
			n = len(field)
		}
	}
	c := req.Letter
	// These fields keep the letter of the pattern, such as L for a requested M.
	if f == skeleton.Hour || f == skeleton.Month || f == skeleton.Weekday ||
		f == skeleton.Year && req.Letter != 'Y' {
		c = field[0]
	}
	if c == 'E' && n < 3 {
		c = 'e'
	}
	if f == skeleton.Hour {
		switch {
		case g.capJ || req.Letter == g.hour:
			c = g.hour
		case req.Letter == 'k' && g.hour == 'H':
			c = 'H'
		case req.Letter == 'K' && g.hour == 'h':
			c = 'h'
		}
	}
	return c, n
}

// bestAppending returns the pattern for the requested fields in mask
// as getBestAppending does, which appends patterns for the [missing fields]
// of the nearest pattern.
//
// [missing fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
func (g *generator) bestAppending(mask uint32) string {
	if mask == 0 {
		return ""
	}
	p, specified := g.bestRaw(mask)
	result := g.adjust(p, specified, false)
	for last := uint32(0); g.missing != 0 && g.missing != last; {
		// ICU writes a missing fraction after the seconds.
		if g.missing&secondAndFraction == fractionField &&
			mask&secondAndFraction == secondAndFraction {
			result = g.adjust(result, specified, true)
			g.missing &^= fractionField
			continue
		}
		start := g.missing
		p, specified = g.bestRaw(g.missing)
		p = g.adjust(p, specified, false)
		top := topField(start &^ g.missing)
		// The name of the field is quoted text in the pattern.
		result = format(name(g.l.appendItems+top), result, p,
			"'"+name(g.l.fieldNames+top)+"'")
		last = g.missing
	}
	return result
}

// topField returns the highest field in mask, or 0 if none, as getTopBitNumber does.
func topField(mask uint32) uint16 {
	top := uint16(0)
	for ; mask > 1; mask >>= 1 {
		top++
	}
	return min(top, skeleton.Zone)
}

// format replaces {0}, {1} and {2} in p with args, as SimpleFormatter does.
// Two apostrophes stand for one, and an apostrophe before a brace quotes
// the text up to the next apostrophe.
func format(p string, args ...string) string {
	var b strings.Builder
	quoted := false
	for i := 0; i < len(p); {
		c := p[i]
		i++
		switch {
		case c == '\'' && i < len(p) && p[i] == '\'':
			b.WriteByte('\'')
			i++
		case c == '\'' && quoted:
			quoted = false
		case c == '\'' && i < len(p) && (p[i] == '{' || p[i] == '}'):
			b.WriteByte(p[i])
			i++
			quoted = true
		case c == '{' && !quoted && i+1 < len(p) && '0' <= p[i] && p[i] <= '2' &&
			p[i+1] == '}' && int(p[i]-'0') < len(args):
			b.WriteString(args[p[i]-'0'])
			i += 2
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
