package skeleton

import "math"

// Locale is the data of a locale that a [Generator] matches skeletons with.
type Locale interface {
	// Skeleton returns the skeleton of entry i of the pattern map, in the order
	// that ICU tries the entries, or nil past the last entry.
	Skeleton(i int) *Skeleton
	// Pattern returns the pattern of entry i, and whether an available format
	// specifies its skeleton.
	Pattern(i int) (p string, specified bool)
	// DateTime returns the date-time format of a length, from 0 for full
	// to 3 for short.
	DateTime(length int) string
	// AppendItem and FieldName return the append item and the name of a field,
	// such as [Year].
	AppendItem(field int) string
	FieldName(field int) string
	// Decimal returns the decimal separator for fractions of seconds.
	Decimal() string
}

// Masks of fields, as getBestPattern and getBestAppending use them.
const (
	dateFields        = 1<<DayPeriod - 1
	timeFields        = 1<<NumFields - 1 - dateFields
	fractionField     = 1 << FractionalSecond
	secondAndFraction = 1<<Second | fractionField
)

// Generator holds the state of ICU's DateTimePatternGenerator.
type Generator[L Locale] struct {
	Locale L
	req    Skeleton // The requested skeleton, with j and J replaced.
	hour   byte     // The hour field of j: h, H, K or k.
	capJ   bool     // The skeleton has J.
	// The fields that the last pattern of bestRaw lacks and has in excess.
	missing, extra uint32
	tokens         Tokens
}

// BestPattern returns the pattern for the skeleton s as getBestPattern does
// without options, with hour, which is h, H, K or k, for j. s must not have
// the field C.
func (g *Generator[L]) BestPattern(s string, hour byte) string {
	g.hour, g.capJ = hour, false
	var buf [64]byte
	g.req = Parse(string(g.appendMetacharacters(buf[:0], s)))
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
	// The date-time format goes by the month, from full (0) to short (3).
	length := 3
	switch g.req.Base[Month].Len {
	case 4:
		length = 1
		if g.req.Base[Weekday].Len > 0 {
			length = 0
		}
	case 3:
		length = 2
	}
	return format(g.Locale.DateTime(length), tm, date)
}

// appendMetacharacters appends s with [j and J] replaced,
// as mapSkeletonMetacharacters does.
//
// [j and J]: https://www.unicode.org/reports/tr35/tr35-dates.html#Mapping_Requested_Time_Skeletons_To_Patterns
func (g *Generator[L]) appendMetacharacters(dst []byte, s string) []byte {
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
			if hasDayPeriod(g.hour) {
				periods := 1
				if extra >= 2 {
					periods = 3 + extra>>1
				}
				dst = appendRepeat(dst, 'a', periods)
			}
			dst = appendRepeat(dst, g.hour, 1+extra&1)
		case 'J':
			dst = append(dst, 'H')
			g.capJ = true
		default:
			dst = append(dst, s[i])
		}
	}
	return dst
}

func appendRepeat(dst []byte, c byte, n int) []byte {
	for range n {
		dst = append(dst, c)
	}
	return dst
}

// bestRaw returns the pattern nearest to the requested fields in mask, and its
// skeleton if an available format specifies it, as getBestRaw does.
// It sets g.missing and g.extra.
func (g *Generator[L]) bestRaw(mask uint32) (string, *Skeleton) {
	best, bestMissing, bestEntry := math.MaxInt32, -1, -1
	var specified *Skeleton
	for i := 0; ; i++ {
		trial := g.Locale.Skeleton(i)
		if trial == nil {
			break
		}
		if !yearLengthIsCompatible(&g.req, trial) {
			continue
		}
		dist, missing, extra := g.req.Distance(trial, mask)
		// At equal distances, ICU prefers the larger mask of missing fields.
		if dist < best || dist == best && bestMissing < int(missing) {
			best, bestMissing, bestEntry = dist, int(missing), i
			specified = trial
			g.missing, g.extra = missing, extra
			if dist == 0 {
				break
			}
		}
	}
	if bestEntry < 0 {
		return "", nil
	}
	p, ok := g.Locale.Pattern(bestEntry)
	if !ok {
		specified = nil
	}
	return p, specified
}

// yearLengthIsCompatible reports false if req asks for a numeric year other
// than yy and trial has yy.
func yearLengthIsCompatible(req, trial *Skeleton) bool {
	if req.Types[Year] <= 0 || trial.Types[Year] <= 0 {
		return true
	}
	return trial.Fields[Year].Len != 2 || req.Fields[Year].Len == 2
}

// adjust returns p with its fields adjusted to the requested skeleton,
// as adjustFieldTypes does without options. specified is the skeleton of p
// if an available format specifies it. With fraction, adjust appends
// the requested fraction of seconds to the seconds.
func (g *Generator[L]) adjust(p string, specified *Skeleton, fraction bool) string {
	var buf [128]byte
	b := buf[:0]
	t := &g.tokens
	t.Split(p)
	for i := 0; i < t.N; i++ {
		field := t.Token(p, i)
		if field[0] == '\'' {
			var quoted string
			quoted, i = t.Quoted(p, i)
			b = append(b, quoted...)
			continue
		}
		if t.Separator(p, i) {
			b = append(b, field...)
			continue
		}
		row, ok := RowOf(field[0], len(field))
		f := int(row.Field)
		switch {
		case !ok:
			b = append(b, field...)
		case fraction && f == Second:
			b = append(b, field...)
			b = append(b, g.Locale.Decimal()...)
			s := g.req.Fields[FractionalSecond]
			b = appendRepeat(b, s.Letter, int(s.Len))
		case g.req.Types[f] != 0:
			c, n := g.adjustField(field, row, specified)
			b = appendRepeat(b, c, n)
		default:
			b = append(b, field...)
		}
	}
	if string(b) == p {
		return p
	}
	return string(b)
}

// adjustField returns the letter and length of field, whose row is row,
// for the requested skeleton.
func (g *Generator[L]) adjustField(
	field string, row Row, specified *Skeleton,
) (byte, int) {
	f := int(row.Field)
	req := g.req.Fields[f]
	reqLen := int(req.Len)
	if req.Letter == 'E' && reqLen < 3 {
		reqLen = 3 // E and EE are EEE.
	}
	n := reqLen
	switch {
	case f == Hour || f == Minute || f == Second:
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
	if f == Hour || f == Month || f == Weekday || f == Year && req.Letter != 'Y' {
		c = field[0]
	}
	if c == 'E' && n < 3 {
		c = 'e'
	}
	// A requested hour takes the hour field of j if both have day periods
	// or neither has, such as K for h where j is K.
	if f == Hour && (g.capJ || hasDayPeriod(req.Letter) == hasDayPeriod(g.hour)) {
		c = g.hour
	}
	return c, n
}

// hasDayPeriod reports whether the hour field c counts half days, which need
// a day period.
func hasDayPeriod(c byte) bool { return c == 'h' || c == 'K' }

// bestAppending returns the pattern for the requested fields in mask
// as getBestAppending does, which appends patterns for the [missing fields]
// of the nearest pattern.
//
// [missing fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
func (g *Generator[L]) bestAppending(mask uint32) string {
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
		var buf [64]byte
		name := append(append(append(buf[:0], '\''), g.Locale.FieldName(top)...), '\'')
		result = format(g.Locale.AppendItem(top), result, p, string(name))
		last = g.missing
	}
	return result
}

// topField returns the highest field in mask, or 0 if none, as getTopBitNumber does.
func topField(mask uint32) int {
	top := 0
	for ; mask > 1; mask >>= 1 {
		top++
	}
	return min(top, Zone)
}

// format replaces {0}, {1} and {2} in p with args, as SimpleFormatter does.
// Two apostrophes stand for one, and an apostrophe before a brace quotes
// the text up to the next apostrophe.
func format(p string, args ...string) string {
	var buf [128]byte
	b := buf[:0]
	quoted := false
	for i := 0; i < len(p); {
		c := p[i]
		i++
		switch {
		case c == '\'' && i < len(p) && p[i] == '\'':
			b = append(b, '\'')
			i++
		case c == '\'' && quoted:
			quoted = false
		case c == '\'' && i < len(p) && (p[i] == '{' || p[i] == '}'):
			b = append(b, p[i])
			i++
			quoted = true
		case c == '{' && !quoted && i+1 < len(p) && '0' <= p[i] && p[i] <= '2' &&
			p[i+1] == '}' && int(p[i]-'0') < len(args):
			b = append(b, args[p[i]-'0']...)
			i += 2
		default:
			b = append(b, c)
		}
	}
	return string(b)
}
