package datetime

import (
	"fmt"
	"strings"

	"github.com/romshark/cldr/internal/errs"
	"github.com/romshark/cldr/internal/skeleton"
	"github.com/romshark/cldr/locale"
)

var errPatternField = &errs.Wrap{Msg: "invalid pattern: unknown field", Err: &syntax}

// Pattern returns the format of the [date format pattern] p in the locale that tag
// identifies, as ICU message arguments such as {t, date, yyyy-MM-dd} do:
//
//	t := time.Date(2026, time.December, 5, 15, 4, 0, 0, time.UTC)
//	f, _ := datetime.Pattern(locale.MustParse("de"), "EEEE, d. MMMM y, HH:mm")
//	f.Format(t) // Samstag, 5. Dezember 2026, 15:04
//
// As in ICU, p keeps its hours with the keyword hc, g writes the Julian day,
// and fields longer than TR35 defines write as ICU does, such as EEEEEEE as EEE.
//
// Its errors wrap [ErrSyntax] for letters and lengths that are no fields, such as
// i and OO, and [ErrUnsupported] for the [time zone] V and for ddd, which ICU
// writes as an ordinal, such as 5th.
//
// [date format pattern]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Field_Symbol_Table
// [time zone]: https://www.unicode.org/reports/tr35/tr35-dates.html#dfst-zone
func Pattern(tag locale.Tag, p string) (Format, error) {
	if err := PatternValidityError(p); !err.IsZero() {
		return Format{}, err
	}
	loadNames()
	id := lookup(tag)
	l := &locales[localesByID[id]]
	return newFormat(tag, id, l, l.numberingSystem(tag.Keyword("nu")), canonical(p)), nil
}

// ValidatePattern returns the error of [Pattern] for p.
//
// To avoid allocating the error, use [PatternValidityError].
func ValidatePattern(p string) error {
	if err := PatternValidityError(p); !err.IsZero() {
		return err
	}
	return nil
}

// PatternValidityError is like [ValidatePattern], but doesn't allocate the error.
// It returns the zero [PatternError] if p is valid:
//
//	if err := datetime.PatternValidityError(p); !err.IsZero() {
//		fmt.Println(err) // datetime: pattern "y-ii": invalid pattern: unknown field ii
//	}
//
// Don't return it as an error without checking [PatternError.IsZero],
// since its zero value isn't nil.
func PatternValidityError(p string) PatternError {
	for i := 0; ; {
		start, end := nextField(p, i)
		if start == len(p) {
			return PatternError{}
		}
		c, n := p[start], end-start
		// ICU ignores l, which TR35 deprecates.
		if c2, n2 := patternField(c, n); c != 'l' && !skeleton.Supported(c2, n2) {
			var err error = errPatternField
			if c == 'V' && n <= 4 || c == 'd' {
				err = ErrUnsupported
			}
			return PatternError{p, err, p[start:end]}
		}
		i = end
	}
}

// PatternError is the error of [Pattern] and [PatternValidityError].
// Zero value means that the pattern is valid.
type PatternError struct {
	input string
	err   error
	field string // The field at fault.
}

// IsZero reports whether e is zero, which means that the pattern is valid.
func (e PatternError) IsZero() bool { return e.err == nil }

// Error constructs and returns the message of e.
func (e PatternError) Error() string {
	if e.IsZero() {
		return "datetime: valid pattern"
	}
	return fmt.Sprintf("datetime: pattern %q: %v %s", e.input, e.err, e.field)
}

// Unwrap returns the reason of e, which is or wraps [ErrSyntax] or [ErrUnsupported].
// Unlike errors.Is(e, ErrUnsupported), errors.Is(e.Unwrap(), ErrUnsupported)
// doesn't allocate.
func (e PatternError) Unwrap() error { return e.err }

// nextField returns the start and end of the first field of p from i on,
// outside quoted text, or else len(p) twice.
func nextField(p string, i int) (start, end int) {
	for i < len(p) {
		switch c := p[i]; {
		case isLetter(c):
			j := i + 1
			for j < len(p) && p[j] == c {
				j++
			}
			return i, j
		case c == '\'':
			// As in [Format.Append], '' is a quote, also in quoted text,
			// which runs to the next quote or the end.
			if i+1 < len(p) && p[i+1] == '\'' {
				i += 2
				continue
			}
			for i++; i < len(p); i++ {
				if p[i] == '\'' {
					if i+1 < len(p) && p[i+1] == '\'' {
						i++
						continue
					}
					break
				}
			}
			i++
		default:
			i++
		}
	}
	return len(p), len(p)
}

// patternField returns the field that writes c repeated n times as ICU does,
// such as E for EEEEEEE.
func patternField(c byte, n int) (byte, int) {
	switch c {
	case 'G', 'a':
		if n > 5 {
			n = 1
		}
	case 'Z':
		if n > 5 {
			n = 4
		}
	case 'b', 'B':
		n = min(n, 6)
	case 'E':
		if n > 6 {
			n = 1
		}
	case 'e', 'c':
		if n > 6 {
			n = 3
		}
	case 'Q', 'q':
		n = min(n, 5)
	case 'z':
		n = min(n, 4)
	case 'S':
		n = min(n, 13)
	case 'U':
		// The names of cyclic years, which the Gregorian calendar lacks.
		c, n = 'y', min(n, 10)
	default:
		n = min(n, 10)
	}
	return c, n
}

// canonical returns pattern p with the fields of [patternField].
func canonical(p string) string {
	var b strings.Builder
	last := 0
	for i := 0; ; {
		start, end := nextField(p, i)
		if start == len(p) {
			break
		}
		c, n := p[start], end-start
		if c2, n2 := patternField(c, n); c2 != c || n2 != n {
			b.WriteString(p[last:start])
			for range n2 {
				b.WriteByte(c2)
			}
			last = end
		}
		i = end
	}
	if last == 0 {
		return p
	}
	b.WriteString(p[last:])
	return b.String()
}
