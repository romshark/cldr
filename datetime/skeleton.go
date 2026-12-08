package datetime

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/internal/zonehook"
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
	id := lookup(tag)
	l := &locales[localesByID[id]]
	parsed := load()
	system := l.numberingSystem(tag.Keyword("nu"))
	decimal := name(l.decimals + numberingSystems[system].decimal)
	g := skeleton.Generator[patternMap]{Locale: patternMap{l, parsed, decimal}}
	p := g.BestPattern(s, hourLetter(tag))
	if field, ok := unsupportedField(p); ok {
		return Format{}, fmt.Errorf("datetime: skeleton %q: %w %s in pattern %q",
			s, errUnsupported, field, p)
	}
	l = l.withDigits(system)
	// ICU writes numeric months in Roman numerals only in the standard formats.
	if l.monthNumerals != 0 {
		c := *l
		c.monthNumerals = 0
		l = &c
	}
	return Format{p, l, id, zonehook.Region(tag.Region())}, nil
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

// hourLetter returns the hour field of the keyword hc of tag, or else
// the [hour field that the locale of tag prefers], h or H, as
// DateTimePatternGenerator::getAllowedHourFormats does.
//
// [hour field that the locale of tag prefers]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
func hourLetter(tag locale.Tag) byte {
	if c := hourCycle(tag.Keyword("hc")); c >= 0 {
		return hourCycleLetters[c]
	}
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

// patternMap is the pattern map of a locale, for [skeleton.Generator].
type patternMap struct {
	l       *localeData
	parsed  *[len(skeletons)]skeleton.Skeleton
	decimal string
}

func (m patternMap) Skeleton(i int) *skeleton.Skeleton {
	if e := entryLists[int(m.l.entries)+i]; e != 0 {
		return &m.parsed[entries[e].skeleton]
	}
	return nil
}

func (m patternMap) Pattern(i int) (string, bool) {
	e := &entries[entryLists[int(m.l.entries)+i]]
	return pattern(e.pattern), e.specified
}

func (m patternMap) DateTime(length int) string {
	return name(m.l.dateTime + uint16(length))
}

func (m patternMap) AppendItem(f int) string {
	return name(m.l.appendItems + uint16(f))
}

func (m patternMap) FieldName(f int) string {
	return name(m.l.fieldNames + uint16(f))
}

func (m patternMap) Decimal() string { return m.decimal }
