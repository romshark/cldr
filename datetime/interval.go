package datetime

import (
	"strings"
	"time"

	"github.com/romshark/cldr/casing"
	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/locale"
)

// IntervalFormat formats ranges of times, such as Dec 3 – 5, 2026.
// The zero IntervalFormat writes the start and end with the zero [Format]
// as the root locale joins them, or only the start if both fall on the same day.
type IntervalFormat struct {
	f Format // The format of a single time.
	p *intervalPatterns
}

// The fields that interval formats tell apart, from the greatest,
// and their pattern letters.
const (
	intervalEra = iota
	intervalYear
	intervalMonth
	intervalDay
	intervalAMPM
	intervalHour
	intervalMinute
	intervalSecond
	intervalMillisecond
	noInterval

	intervalLetters = "GyMdahmsS"
)

// intervalEntry is an interval format of a locale: its skeleton and its patterns
// by the greatest different field, from era to minute, as indexes in intervalNames.
type intervalEntry struct {
	skeleton uint16
	patterns [intervalSecond]uint16
}

// intervalLocale holds the indexes of the interval formats of a locale
// in [intervalLists], and those of its interval fallback and standard
// date-time format in intervalNames.
type intervalLocale struct{ entries, fallback, dateTime uint16 }

// intervalPatterns holds the patterns of an [IntervalFormat].
type intervalPatterns struct {
	parts [intervalSecond]intervalPart // By the greatest different field.
	// date and time format a range of times within a day without a part,
	// which dateTime joins, if the skeleton has a date and a time.
	date, time, dateTime string
	fallback             string // Joins a start, {0}, and an end, {1}.
}

// intervalPart formats a range with first, then second. With laterFirst,
// first formats the end and second the start. If first is empty, second formats
// both times for the fallback.
type intervalPart struct {
	first, second string
	laterFirst    bool
}

// noIntervals holds the patterns of the zero [IntervalFormat], with the fallback
// of the root locale.
var noIntervals = intervalPatterns{fallback: "{0}\u2009–\u2009{1}"}

// intervalItems holds the skeletons and patterns of the interval formats.
var intervalItems = items{intervalNames, intervalNameOffsets, intervalNameWraps}

// Interval returns the format of ranges of times that ICU 79 creates
// for the [skeleton] s in the locale that tag identifies:
//
//	f, _ := datetime.Interval(locale.MustParse("en"), "yMMMd")
//	start := time.Date(2026, time.December, 3, 0, 0, 0, 0, time.UTC)
//	f.Format(start, start.AddDate(0, 0, 2)) // Dec 3 – 5, 2026
//
// It fails as [Skeleton] does.
func Interval(tag locale.Tag, s string) (IntervalFormat, error) {
	if err := SkeletonValidityError(s); !err.IsZero() {
		return IntervalFormat{}, err
	}
	id := lookup(tag)
	i := localesByID[id]
	l := &locales[i]
	parsed := load()
	system := l.numberingSystem(tag.Keyword("nu"))
	decimal := name(l.decimals + numberingSystems[system].decimal)
	il := &intervalLocales[i]
	b := intervalBuilder{
		g:        skeleton.Generator[patternMap]{Locale: patternMap{l, parsed, decimal}},
		hour:     hourLetter(tag),
		skeleton: s,
		entries:  intervalLists[il.entries:],
		p:        &intervalPatterns{fallback: intervalItems.item(il.fallback)},
		dateTime: intervalItems.item(il.dateTime),
	}
	single := b.best(s)
	b.laterFirst = strings.Index(b.p.fallback, "{1}") < strings.Index(b.p.fallback, "{0}")
	b.noDayPeriod = strings.IndexByte(s, 'J') >= 0
	b.init()

	f := newFormat(tag, id, l, system, canonical(single))
	weeks := f.tag.minDays() != 0
	for _, p := range b.p.patterns(single) {
		if field, ok := unsupportedField(p); ok {
			return IntervalFormat{}, SkeletonError{s, ErrUnsupported, field, p}
		}
		if !weeks && strings.ContainsAny(p, "wWYec") {
			first, minDays := weekRules(tag)
			f.tag.week = uint8(first) | uint8(minDays)<<3
			weeks = true
		}
	}
	b.p.canonicalize()
	return IntervalFormat{f, b.p}, nil
}

// patterns returns the patterns of p and single, the format of a single time.
func (p *intervalPatterns) patterns(single string) []string {
	list := append(make([]string, 0, 3+2*len(p.parts)), single, p.date, p.time)
	for _, part := range p.parts {
		list = append(list, part.first, part.second)
	}
	return list
}

// canonicalize replaces the patterns of p with their [canonical] forms.
func (p *intervalPatterns) canonicalize() {
	p.date, p.time = canonical(p.date), canonical(p.time)
	for i := range p.parts {
		part := &p.parts[i]
		part.first, part.second = canonical(part.first), canonical(part.second)
	}
}

// For returns f with the first field of the range capitalized for c,
// as [Format.For] does:
//
//	f, _ := datetime.Interval(locale.MustParse("fr"), "yMMMM")
//	start := time.Date(2026, time.June, 3, 0, 0, 0, 0, time.UTC)
//	f.For(casing.StandAlone).Format(start, start.AddDate(0, 2, 0)) // Juin – août 2026
func (f IntervalFormat) For(c casing.Context) IntervalFormat {
	f.f = f.f.For(c)
	return f
}

// Format returns the range of times from start to end in format f.
// It writes end in the location of start.
func (f IntervalFormat) Format(start, end time.Time) string {
	var buf [256]byte
	return string(f.Append(buf[:0], start, end))
}

// Append is like [IntervalFormat.Format], but appends to dst and returns
// the extended buffer.
func (f IntervalFormat) Append(dst []byte, start, end time.Time) []byte {
	p := f.p
	if p == nil {
		p = &noIntervals
	}
	if f.f.l == nil {
		f.f = root
	}
	end = end.In(start.Location())
	field := greatestDifference(start, end)
	if field == noInterval {
		return f.f.Append(dst, start)
	}
	var part intervalPart
	if field < len(p.parts) {
		part = p.parts[field]
	}
	sameDay := field >= intervalAMPM
	g := f.f
	switch {
	case part.first == "" && part.second == "":
		if ignores(g.pattern, field) {
			return g.Append(dst, start)
		}
		return p.appendFallback(dst, g, start, end, sameDay)
	case part.first == "":
		g.pattern = part.second
		return p.appendFallback(dst, g, start, end, sameDay)
	}
	first, second := start, end
	if part.laterFirst {
		first, second = end, start
	}
	g.pattern = part.first
	dst = appendTime(dst, &g, first)
	if part.second != "" {
		g.pattern = part.second
		dst = g.Append(dst, second)
	}
	return dst
}

// appendTime appends t in format g, and then sets g to capitalize no more,
// as ICU capitalizes only the first time of a range.
func appendTime(dst []byte, g *Format, t time.Time) []byte {
	dst = g.Append(dst, t)
	g.tag.context = casing.MidSentence
	return dst
}

// greatestDifference returns the greatest field in which a and b differ,
// or noInterval if they differ in less than a millisecond.
func greatestDifference(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	switch {
	case ay > 0 != (by > 0):
		return intervalEra
	case ay != by:
		return intervalYear
	case am != bm:
		return intervalMonth
	case ad != bd:
		return intervalDay
	}
	ah, amin, as := a.Clock()
	bh, bmin, bs := b.Clock()
	switch {
	case ah/12 != bh/12:
		return intervalAMPM
	case ah != bh:
		return intervalHour
	case amin != bmin:
		return intervalMinute
	case as != bs:
		return intervalSecond
	case a.Nanosecond()/1e6 != b.Nanosecond()/1e6:
		return intervalMillisecond
	}
	return noInterval
}

// appendFallback appends the range from start to end, each in format g, joined
// by the fallback. For a range within a day, if the skeleton has a date
// and a time, it appends the date once and the range of times.
func (p *intervalPatterns) appendFallback(
	dst []byte, g Format, start, end time.Time, sameDay bool,
) []byte {
	if !sameDay || p.date == "" || p.time == "" {
		return appendRange(dst, p.fallback, &g, start, end)
	}
	// {0} is the range of times and {1} the date.
	dt := p.dateTime
	i0, i1 := strings.Index(dt, "{0}"), strings.Index(dt, "{1}")
	if i0 < i1 {
		g.pattern = p.time
		dst = appendRange(append(dst, dt[:i0]...), p.fallback, &g, start, end)
		g.pattern = p.date
		dst = g.Append(append(dst, dt[i0+3:i1]...), start)
		return append(dst, dt[i1+3:]...)
	}
	g.pattern = p.date
	dst = appendTime(append(dst, dt[:i1]...), &g, start)
	g.pattern = p.time
	dst = appendRange(append(dst, dt[i1+3:i0]...), p.fallback, &g, start, end)
	return append(dst, dt[i0+3:]...)
}

// appendRange appends start and end in format g, joined by the pattern p
// of {0} and {1}.
func appendRange(dst []byte, p string, g *Format, start, end time.Time) []byte {
	i0, i1 := strings.Index(p, "{0}"), strings.Index(p, "{1}")
	if i1 < i0 {
		i0, i1 = i1, i0
		start, end = end, start
	}
	dst = appendTime(append(dst, p[:i0]...), g, start)
	dst = g.Append(append(dst, p[i0+3:i1]...), end)
	return append(dst, p[i1+3:]...)
}

// letterLevels holds the levels of the pattern letters from A to z as
// SimpleDateFormat::getLevelFromChar does, where greater levels are smaller
// units, such as 10 for a year and 30 for a day, and -1 stands for none.
var letterLevels = [...]int8{
	40, -1, -1, 20, 30, 30, 0, 50, -1, -1, 50, 20, 20, -1, 0, // A to O
	-1, 20, -1, 80, -1, 10, 0, 30, 0, 10, 0, // P to Z
	-1, -1, -1, -1, -1, -1, // [ to `
	40, -1, 30, 30, 30, -1, 0, 50, -1, -1, 50, 0, 60, -1, -1, // a to o
	-1, 20, 10, 70, -1, 10, 0, 20, 0, 10, 0, // p to z
}

// ignores reports whether pattern p has no field as small as the interval
// field, as SimpleDateFormat::isFieldUnitIgnored does.
func ignores(p string, field int) bool {
	level := int8(10 * field)
	quoted := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '\'':
			// Two quotes stand for one, so they toggle quoted twice.
			quoted = !quoted
		case !quoted && isLetter(c) && letterLevels[c-'A'] >= level:
			return false
		}
	}
	return true
}

// intervalBuilder sets the patterns of an [IntervalFormat] as the
// initializePattern of ICU's DateIntervalFormat does.
type intervalBuilder struct {
	g           skeleton.Generator[patternMap]
	hour        byte   // The hour field of j.
	skeleton    string // As requested.
	entries     []uint16
	p           *intervalPatterns
	dateTime    string // The standard date-time format.
	laterFirst  bool   // The default order, by the fallback.
	noDayPeriod bool   // The skeleton has J.
}

// best returns the pattern for the skeleton s as DateFormat::getBestPattern
// does, which matches s in canonical form. Unlike [Skeleton], it drops
// the day period of jB, and the first M of MdM.
func (b *intervalBuilder) best(s string) string {
	return b.g.BestPattern(skeleton.Canonical(s), b.hour)
}

func (b *intervalBuilder) init() {
	date, normDate, tm, normTime := splitSkeleton(b.normalizeHour(b.skeleton))
	if date != "" && tm != "" {
		b.p.dateTime = b.dateTime
	}
	found := b.setSeparate(normDate, normTime)
	switch {
	case tm == "":
	case date == "":
		// Ranges over days repeat the date with each time.
		b.setFallback(intervalDay, "yMd"+tm)
		b.setFallback(intervalMonth, "yMd"+tm)
		b.setFallback(intervalYear, "yMd"+tm)
		b.setFallback(intervalEra, "GyMd"+tm)
	case found:
		// Ranges over days repeat the date with each time, with the fields
		// that tell them apart. Shorter ranges write the date once.
		s := b.skeleton
		fields := [...]int{intervalDay, intervalMonth, intervalYear, intervalEra}
		for _, field := range fields {
			if c := intervalLetters[field]; strings.IndexByte(date, c) < 0 {
				s = string(c) + s
				b.setFallback(field, s)
			}
		}
		datePattern := b.best(date)
		for _, field := range [...]int{intervalAMPM, intervalHour, intervalMinute} {
			if part := b.p.parts[field]; part.first != "" {
				p := appendPattern(nil, b.dateTime, part.first+part.second, datePattern)
				b.setPart(field, string(p), part.laterFirst)
			}
		}
	}
}

// setFallback sets the pattern of the field to that of the skeleton s,
// which the fallback joins.
func (b *intervalBuilder) setFallback(field int, s string) {
	b.p.parts[field] = intervalPart{"", b.best(s), b.laterFirst}
}

// normalizeHour returns s with the first hour field, which may be j, J or C,
// replaced by the hour field of the locale with the day period that it needs,
// and without the first day period field, as normalizeHourMetacharacters does.
func (b *intervalBuilder) normalizeHour(s string) string {
	var hourMeta, period byte
	hourStart, hourLen, periodStart, periodLen := 0, 0, 0, 0
scan:
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case 'j', 'J', 'C', 'h', 'H', 'k', 'K':
			if hourMeta == 0 {
				hourMeta, hourStart = c, i
			}
			hourLen++
		case 'a', 'b', 'B':
			if period == 0 {
				period, periodStart = c, i
			}
			periodLen++
		default:
			if hourMeta != 0 && period != 0 {
				break scan
			}
		}
	}
	if hourMeta == 0 {
		return s
	}
	p := withoutQuoted(b.best(string(hourMeta)))
	hour := byte('H')
	for _, c := range []byte("hKk") {
		if strings.IndexByte(p, c) >= 0 {
			hour = c
			break
		}
	}
	switch {
	case strings.IndexByte(p, 'b') >= 0:
		period = 'b'
	case strings.IndexByte(p, 'B') >= 0:
		period = 'B'
	case period == 0:
		period = 'a'
	}
	field := []byte{hour}
	if hour != 'H' && hour != 'k' {
		n := 1
		if periodLen >= 5 || hourLen >= 5 {
			n = 5
		} else if periodLen >= 3 || hourLen >= 3 {
			n = 3
		}
		field = append(field, strings.Repeat(string(period), n)...)
	}
	r := s[:hourStart] + string(field) + s[hourStart+hourLen:]
	if periodStart > hourStart {
		periodStart += len(field) - hourLen
	}
	// UnicodeString::remove pins the range to the string.
	periodStart = min(max(periodStart, 0), len(r))
	periodLen = min(periodLen, len(r)-periodStart)
	return r[:periodStart] + r[periodStart+periodLen:]
}

// withoutQuoted returns pattern p without its quoted text.
func withoutQuoted(p string) string {
	for {
		i := strings.IndexByte(p, '\'')
		if i < 0 {
			return p
		}
		j := strings.IndexByte(p[i+1:], '\'')
		if j < 0 {
			j = i
		} else {
			j += i + 1
		}
		p = p[:i] + p[j+1:]
	}
}

// splitSkeleton returns the date and time fields of the skeleton s, and their
// normalized forms, which have y, M, E, d and the hour, m, z and v once each,
// as DateIntervalFormat::getDateTimeSkeleton does.
func splitSkeleton(s string) (date, normDate, tm, normTime string) {
	var counts [4]int // Of E, d, M and y.
	var dateb, normDateb, tmb, normTimeb []byte
	var hour byte
	var m, z, v bool
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case 'E', 'd', 'M', 'y':
			dateb = append(dateb, c)
			counts[strings.IndexByte("EdMy", c)]++
		case 'G', 'Y', 'u', 'Q', 'q', 'L', 'l', 'W', 'w', 'D', 'F', 'g',
			'e', 'c', 'U', 'r':
			normDateb = append(normDateb, c)
			dateb = append(dateb, c)
		case 'h', 'H', 'k', 'K':
			tmb = append(tmb, c)
			if hour == 0 {
				hour = c
			}
		case 'm', 'z', 'v':
			tmb = append(tmb, c)
			m, z, v = m || c == 'm', z || c == 'z', v || c == 'v'
		case 'a', 'V', 'Z', 'j', 's', 'S', 'A', 'b', 'B':
			tmb = append(tmb, c)
			normTimeb = append(normTimeb, c)
		}
	}
	e, d, mo, y := counts[0], counts[1], counts[2], counts[3]
	normDateb = append(normDateb, strings.Repeat("y", y)...)
	if mo > 0 && mo < 3 {
		mo = 1
	}
	normDateb = append(normDateb, strings.Repeat("M", min(mo, 5))...)
	if e > 0 && e <= 3 {
		e = 1
	}
	normDateb = append(normDateb, strings.Repeat("E", min(e, 5))...)
	if d > 0 {
		normDateb = append(normDateb, 'd')
	}
	if hour != 0 {
		normTimeb = append(normTimeb, hour)
	}
	for _, f := range [...]struct {
		has bool
		c   byte
	}{{m, 'm'}, {z, 'z'}, {v, 'v'}} {
		if f.has {
			normTimeb = append(normTimeb, f.c)
		}
	}
	return string(dateb), string(normDateb), string(tmb), string(normTimeb)
}

// setSeparate sets the patterns of the interval formats for the date
// or else the time of the skeleton, and the patterns of both for the fallback,
// as setSeparateDateTimePtn does. It reports whether the locale has interval
// formats with the same fields.
func (b *intervalBuilder) setSeparate(date, tm string) bool {
	s := date
	if tm != "" {
		s = tm
	}
	best, diff, ok := b.bestSkeleton(s)
	if !ok {
		return false
	}
	if date != "" {
		b.p.date = b.best(date)
	}
	if tm != "" {
		b.p.time = b.best(tm)
	}
	if diff == -1 {
		return false
	}
	if tm != "" {
		b.setPattern(intervalMinute, &s, &best, diff, nil, nil)
		b.setPattern(intervalHour, &s, &best, diff, nil, nil)
		b.setPattern(intervalAMPM, &s, &best, diff, nil, nil)
		return true
	}
	// The skeletons that setPattern extends with a field, which the year
	// and era take over from the month.
	var ext, extBest string
	sp, bp := &s, &best
	b.setPattern(intervalDay, sp, bp, diff, &ext, &extBest)
	if b.setPattern(intervalMonth, sp, bp, diff, &ext, &extBest) {
		sp, bp = &ext, &extBest
	}
	b.setPattern(intervalYear, sp, bp, diff, &ext, &extBest)
	b.setPattern(intervalEra, sp, bp, diff, &ext, &extBest)
	return true
}

// setPattern sets the pattern of the field from the interval format
// of the skeleton best, the nearest to s by diff, as setIntervalPattern does.
// For a date field that best lacks, it looks up best with the field
// in extBest, and s with it in ext, and reports whether it found a pattern
// with ext set. ext may be s and extBest best.
func (b *intervalBuilder) setPattern(
	field int, s, best *string, diff int, ext, extBest *string,
) bool {
	p := b.pattern(*best, field)
	if p == "" {
		if ignores(*best, field) {
			return false
		}
		// The interval formats of hours from 0 to 23 may lack AM and PM.
		if field == intervalAMPM {
			if p = b.pattern(*best, intervalHour); p != "" {
				p = adjustWidths(*s, *best, p, diff, b.noDayPeriod)
				b.setPart(field, p, b.laterFirst)
			}
			return false
		}
		if ext != nil {
			c := string(intervalLetters[field])
			*ext = c + *s
			*extBest = c + *best
			p = b.pattern(*extBest, field)
			if p == "" && diff == 0 {
				var nearest string
				var ok bool
				nearest, diff, ok = b.bestSkeleton(*extBest)
				if ok && diff != -1 {
					p = b.pattern(nearest, field)
					best = &nearest
				}
			}
		}
	}
	if p == "" {
		return false
	}
	if diff != 0 || b.noDayPeriod {
		p = adjustWidths(*s, *best, p, diff, b.noDayPeriod)
	}
	b.setPart(field, p, b.laterFirst)
	return ext != nil && *ext != ""
}

// setPart splits the interval pattern p of the field at its first repeated
// field, after the prefix latestFirst: or earliestFirst: if any.
func (b *intervalBuilder) setPart(field int, p string, laterFirst bool) {
	if q, ok := strings.CutPrefix(p, "latestFirst:"); ok {
		p, laterFirst = q, true
	} else if q, ok := strings.CutPrefix(p, "earliestFirst:"); ok {
		p, laterFirst = q, false
	}
	i := splitInterval(p)
	b.p.parts[field] = intervalPart{p[:i], p[i:], laterFirst}
}

// splitInterval returns the start of the first field of the interval
// pattern p whose letter came before, as splitPatternInto2Part does.
func splitInterval(p string) int {
	var seen ['z' - 'A' + 1]bool
	quoted, repeated := false, false
	var prev byte
	count, i := 0, 0
	for ; i < len(p); i++ {
		c := p[i]
		if c != prev && count > 0 {
			if seen[prev-'A'] {
				repeated = true
				break
			}
			seen[prev-'A'] = true
			count = 0
		}
		switch {
		case c == '\'':
			if i+1 < len(p) && p[i+1] == '\'' {
				i++
			} else {
				quoted = !quoted
			}
		case !quoted && isLetter(c):
			prev = c
			count++
		}
	}
	if count > 0 && !repeated && !seen[prev-'A'] {
		count = 0
	}
	return i - count
}

// pattern returns the pattern of the interval format of the skeleton s
// for the field, or "" if none.
func (b *intervalBuilder) pattern(s string, field int) string {
	for _, e := range b.entries {
		if e == 0 {
			break
		}
		if entry := &intervalEntries[e]; intervalItems.item(entry.skeleton) == s {
			return intervalItems.item(entry.patterns[field])
		}
	}
	return ""
}

// skeletonWidths holds the number of each letter of a skeleton from A to z.
type skeletonWidths ['z' - 'A' + 1]int

func widthsOf(s string) *skeletonWidths {
	var w skeletonWidths
	for i := 0; i < len(s); i++ {
		w[s[i]-'A']++
	}
	return &w
}

// bestSkeleton returns the skeleton of the interval formats nearest to s
// as DateIntervalInfo::getBestSkeleton does, and diff 0 if it equals s,
// 1 if they differ in widths, 2 if they also differ in z for v, k for H,
// K for h, a or b, and -1 if they differ in fields. It reports false if none
// is near enough.
func (b *intervalBuilder) bestSkeleton(s string) (best string, diff int, ok bool) {
	// The interval formats have v, h and H but not z, k, K, a or b.
	replaced := strings.ContainsAny(s, "zkKab")
	if replaced {
		s = strings.NewReplacer("z", "v", "k", "H", "K", "h", "a", "", "b", "").Replace(s)
	}
	in := widthsOf(s)
	bestDistance := 56632 // MAX_POSITIVE_INT of ICU.
	for _, e := range b.entries {
		if e == 0 {
			break
		}
		sk := intervalItems.item(intervalEntries[e].skeleton)
		w := widthsOf(sk)
		distance, d := 0, 1
		for i, n := range in {
			switch m := w[i]; {
			case n == m:
			case n == 0 || m == 0:
				distance += 0x1000
				d = -1
			case i == 'M'-'A' && n <= 2 != (m <= 2):
				// Numeric and text months are far apart.
				distance += 0x100
			default:
				distance += max(n-m, m-n)
			}
		}
		if distance < bestDistance {
			best, bestDistance, diff, ok = sk, distance, d, true
		}
		if distance == 0 {
			diff = 0
			break
		}
	}
	if replaced && diff != -1 {
		diff = 2
	}
	return best, diff, ok
}

// adjustWidths returns the interval pattern p of the skeleton best widened
// to the fields of the skeleton s, as adjustFieldWidth does. With diff 2,
// it takes z, K, k and b from s for v, h, H and a. With noDayPeriod,
// it drops a.
func adjustWidths(s, best, p string, diff int, noDayPeriod bool) string {
	in, bw := widthsOf(s), widthsOf(best)
	if noDayPeriod {
		for _, a := range [...]string{"\u00a0a", "\u202fa", "a\u00a0", "a\u202f", "a"} {
			p = replaceUnquoted(p, a, "")
		}
		p = strings.TrimFunc(replaceUnquoted(p, "  ", " "), isWhitespace)
	}
	if diff == 2 {
		for _, r := range [...]struct{ in, from, to string }{
			{"z", "v", "z"}, {"K", "h", "K"}, {"k", "H", "k"}, {"b", "a", "b"},
		} {
			if strings.Contains(s, r.in) {
				p = replaceUnquoted(p, r.from, r.to)
			}
		}
	}
	for _, c := range [...]byte{'a', 'b'} {
		if strings.IndexByte(p, c) >= 0 && bw[c-'A'] == 0 {
			bw[c-'A'] = 1
		}
	}
	dst := make([]byte, 0, len(p)+8)
	widen := func(c byte, count int) {
		k := c
		if k == 'L' {
			// Skeletons have M for L.
			k = 'M'
		}
		if n, m := bw[k-'A'], in[k-'A']; n == count && m > n {
			dst = append(dst, strings.Repeat(string(c), m-n)...)
		}
	}
	quoted := false
	var prev byte
	count := 0
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c != prev && count > 0 {
			widen(prev, count)
			count = 0
		}
		dst = append(dst, c)
		switch {
		case c == '\'':
			if i+1 < len(p) && p[i+1] == '\'' {
				dst = append(dst, '\'')
				i++
			} else {
				quoted = !quoted
			}
		case !quoted && isLetter(c):
			prev = c
			count++
		}
	}
	if count > 0 {
		widen(prev, count)
	}
	return string(dst)
}

// replaceUnquoted replaces old with new in the text of pattern p outside
// quotes, as DateIntervalFormat::findReplaceInPattern does.
func replaceUnquoted(p, old, new string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(p, '\'')
		if i < 0 {
			break
		}
		j := strings.IndexByte(p[i+1:], '\'')
		if j < 0 {
			j = len(p) - 1
		} else {
			j += i + 1
		}
		b.WriteString(strings.ReplaceAll(p[:i], old, new))
		b.WriteString(p[i : j+1])
		p = p[j+1:]
	}
	b.WriteString(strings.ReplaceAll(p, old, new))
	return b.String()
}

// isWhitespace reports whether UnicodeString::trim removes r: a space, or
// whitespace for u_isWhitespace, which excludes the no-break spaces.
func isWhitespace(r rune) bool {
	switch {
	case r == ' ', '\t' <= r && r <= '\r', 0x1c <= r && r <= 0x1f, r == 0x1680,
		0x2000 <= r && r <= 0x200a && r != 0x2007, r == 0x2028, r == 0x2029,
		r == 0x205f, r == 0x3000:
		return true
	}
	return false
}
