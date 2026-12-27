package datetime

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/romshark/cldr/internal/errs"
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
	namesOnce, loadOnce sync.Once
	parsed              *[len(skeletons)]skeleton.Skeleton
)

// loadNames sets the names, locales and zone IDs of [skeletonItems]. Only
// [Skeleton] and [Pattern] call it, so that the linker drops these tables
// from programs without them.
func loadNames() {
	namesOnce.Do(func() {
		skeletonItems.names = items{skeletonNames, skeletonNameOffsets, skeletonNameWraps}
		skeletonItems.locales = skeletonLocales[:]
		skeletonItems.zoneID = zonehook.ID
	})
}

// load is loadNames for [Skeleton], which also sets the patterns
// of [skeletonItems] and returns the parsed [skeletons].
func load() *[len(skeletons)]skeleton.Skeleton {
	loadNames()
	loadOnce.Do(func() {
		skeletonItems.patterns = items{
			skeletonPatterns, skeletonPatternOffsets, skeletonPatternWraps,
		}
		parsed = new([len(skeletons)]skeleton.Skeleton)
		for i, s := range skeletons {
			parsed[i] = skeleton.Parse(s)
		}
	})
	return parsed
}

var (
	// ErrSyntax is wrapped by the errors of [Skeleton] and [Pattern] for invalid
	// skeletons and patterns, such as y-M and y-ii.
	ErrSyntax error = &syntax
	// ErrUnsupported is wrapped by the errors of [Skeleton] and [Pattern] for
	// fields that package datetime doesn't support.
	ErrUnsupported = errors.New("unsupported field")
)

var (
	syntax          = errs.Text{Msg: "invalid skeleton"}
	errNoFields     = &errs.Wrap{Msg: "invalid skeleton: no fields", Err: &syntax}
	errUnknownField = &errs.Wrap{Msg: "invalid skeleton: unknown field", Err: &syntax}
)

// Skeleton returns the format that ICU 79 picks for the [skeleton] s
// in the locale that tag identifies:
//
//	t := time.Date(2026, time.December, 5, 15, 4, 0, 0, time.UTC)
//	f, _ := datetime.Skeleton(locale.MustParse("de"), "yMMMdjm")
//	f.Format(t) // 5. Dez. 2026, 15:04
//
// Fields longer than TR35 defines write as ICU does, such as EEEEEEE as EEE.
//
// Its errors wrap [ErrSyntax] for invalid skeletons, and [ErrUnsupported]
// for the [hour field] C and for fields of the format that ICU writes
// as ordinals, such as ddd for yMMMddd, or not at all, such as VVVVV.
//
// [skeleton]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
// [hour field]: https://www.unicode.org/reports/tr35/tr35-dates.html#Mapping_Requested_Time_Skeletons_To_Patterns
func Skeleton(tag locale.Tag, s string) (Format, error) {
	if err := SkeletonValidityError(s); !err.IsZero() {
		return Format{}, err
	}
	id := lookup(tag)
	l := &locales[localesByID[id]]
	parsed := load()
	system := l.numberingSystem(tag.Keyword("nu"))
	decimal := name(l.decimals + numberingSystems[system].decimal)
	g := skeleton.Generator[patternMap]{Locale: patternMap{l, parsed, decimal}}
	p := g.BestPattern(s, hourLetter(tag))
	if field, ok := unsupportedField(p); ok {
		return Format{}, SkeletonError{s, ErrUnsupported, field, p}
	}
	return newFormat(tag, id, l, system, canonical(p)), nil
}

// newFormat returns the format of pattern p by [Skeleton] or [Pattern]
// in the locale l of tag, at index id in [localeIDs], with the digits
// of the numbering system at index system in [numberingSystems].
func newFormat(tag locale.Tag, id uint16, l *localeData, system uint8, p string) Format {
	l = l.withDigits(system)
	// ICU writes numeric months in Roman numerals only in the standard formats.
	if l.monthNumerals != 0 {
		c := *l
		c.monthNumerals = 0
		l = &c
	}
	f := Format{p, l, formatTag{id: id, region: zonehook.Region(tag.Region())}}
	// Quoted text may match too, which only costs the lookup.
	if strings.ContainsAny(p, "wWYec") {
		first, minDays := weekRules(tag)
		f.tag.week = uint8(first) | uint8(minDays)<<3
	}
	return f
}

// ValidateSkeleton returns the error of [Skeleton] for s without making a format.
// Skeleton can still fail with [ErrUnsupported] on a field of the pattern that
// the locale selects, such as VVVVV in h:mm a VVVVV, which en selects
// for hmVVVVV.
//
// To avoid allocating the error, use [SkeletonValidityError].
func ValidateSkeleton(s string) error {
	if err := SkeletonValidityError(s); !err.IsZero() {
		return err
	}
	return nil
}

// SkeletonValidityError is like [ValidateSkeleton], but doesn't allocate the error.
// It returns the zero [SkeletonError] if s is valid:
//
//	if err := datetime.SkeletonValidityError(s); !err.IsZero() {
//		fmt.Println(err) // datetime: skeleton "y-M": invalid skeleton: '-'
//	}
//
// Don't return it as an error without checking [SkeletonError.IsZero],
// since its zero value isn't nil:
//
//	func check(s string) error {
//		return datetime.SkeletonValidityError(s) // Wrong: never nil, even if valid.
//	}
func SkeletonValidityError(s string) SkeletonError {
	if s == "" {
		return SkeletonError{s, errNoFields, "", ""}
	}
	for i := 0; i < len(s); {
		c := s[i]
		j := i + 1
		for j < len(s) && s[j] == c {
			j++
		}
		switch _, ok := skeleton.RowOf(c, j-i); {
		case c == 'j' || c == 'J':
		case !isLetter(c):
			_, n := utf8.DecodeRuneInString(s[i:])
			return SkeletonError{s, ErrSyntax, s[i : i+n], ""}
		case c == 'C':
			return SkeletonError{s, ErrUnsupported, s[i : i+1], ""}
		case !ok:
			return SkeletonError{s, errUnknownField, s[i:j], ""}
		}
		i = j
	}
	return SkeletonError{}
}

// SkeletonError is the error of [Skeleton] and [SkeletonValidityError].
// Zero value means that the skeleton is valid.
type SkeletonError struct {
	input   string
	err     error
	field   string // The character or field at fault, in pattern or else in input.
	pattern string // The pattern of the locale, if field is in it.
}

// IsZero reports whether e is zero, which means that the skeleton is valid.
func (e SkeletonError) IsZero() bool { return e.err == nil }

// Error constructs and returns the message of e.
func (e SkeletonError) Error() string {
	switch {
	case e.IsZero():
		return "datetime: valid skeleton"
	case e.pattern != "":
		return fmt.Sprintf("datetime: skeleton %q: %v %s in pattern %q",
			e.input, e.err, e.field, e.pattern)
	case e.field == "":
		return fmt.Sprintf("datetime: skeleton %q: %v", e.input, e.err)
	case !isLetter(e.field[0]): // A character that starts no field.
		r, _ := utf8.DecodeRuneInString(e.field)
		return fmt.Sprintf("datetime: skeleton %q: %v: %q", e.input, e.err, r)
	}
	return fmt.Sprintf("datetime: skeleton %q: %v %s", e.input, e.err, e.field)
}

// Unwrap returns the reason of e, which is or wraps [ErrSyntax] or [ErrUnsupported].
// Unlike errors.Is(e, ErrUnsupported), errors.Is(e.Unwrap(), ErrUnsupported)
// doesn't allocate.
func (e SkeletonError) Unwrap() error { return e.err }

// unsupportedField returns the first field of pattern p that package datetime
// doesn't support as [patternField] maps it, if any.
func unsupportedField(p string) (string, bool) {
	for i := 0; ; {
		start, end := nextField(p, i)
		if start == len(p) {
			return "", false
		}
		if c, n := patternField(p[start], end-start); !skeleton.Supported(c, n) {
			return p[start:end], true
		}
		i = end
	}
}

// hourLetter returns the hour field of the keyword hc of tag, or else
// the one that the locale of tag prefers, as
// DateTimePatternGenerator::getAllowedHourFormats does: without a language,
// it ignores the keyword rg.
func hourLetter(tag locale.Tag) byte {
	if c := hourCycle(tag.Keyword("hc")); c >= 0 {
		return hourCycleLetters[c]
	}
	region := tag.Region()
	if r, ok := keywordRegion(tag.Keyword("rg")); ok {
		region = string(r[:])
	}
	if region == "" || tag.Language() == "und" {
		tag = tag.Maximize()
		region = tag.Region()
	}
	if region == "" {
		region = "001"
	}
	return preferredHour(tag, region)
}

// preferredHour returns the [hour field that the language of tag prefers in region],
// h or H.
//
// [hour field that the language of tag prefers in region]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
func preferredHour(tag locale.Tag, region string) byte {
	_, hour12 := phash.Find(&hour12Regions, region)
	// [locale.Tag.Language] would link the codes of all languages into programs
	// that only use [Time].
	var buf [64]byte
	key, _ := tag.AppendText(buf[:0])
	if i := bytes.IndexByte(key, '-'); i >= 0 {
		key = key[:i]
	}
	key = append(append(key, '-'), region...)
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
