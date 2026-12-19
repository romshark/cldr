// Package skeleton parses the fields of date and time [patterns] and [skeletons],
// such as yMMMd, and picks the pattern of a locale for a skeleton, as
// the DateTimePatternGenerator of ICU 79 does, for package datetime and gendatetime.
// Names in comments, such as getCanonicalIndex, are those of ICU.
//
// [patterns]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Field_Symbol_Table
// [skeletons]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
package skeleton

import "unicode/utf8"

// Fields, in the order of UDateTimePatternField.
const (
	Era = iota
	Year
	Quarter
	Month
	WeekOfYear
	WeekOfMonth
	Weekday
	DayOfYear
	DayOfWeekInMonth
	Day
	DayPeriod
	Hour
	Minute
	Second
	FractionalSecond
	Zone
	NumFields
)

// Types of fields. Numeric types are positive, and [Parse] adds the length
// of the field to them.
const (
	narrow  = -0x101
	shorter = -0x102
	short   = -0x103
	long    = -0x104
	numeric = 0x100
	delta   = 0x10
)

// Row is a row of dtTypes, which gives the field and type of a letter repeated
// at least MinLen times.
type Row struct {
	Letter byte
	Field  uint8
	Type   int16
	MinLen uint8
}

// rows holds dtTypes, which lists the rows of a letter by MinLen.
var rows = [...]Row{
	{'G', Era, short, 1},
	{'G', Era, long, 4},
	{'G', Era, narrow, 5},

	{'y', Year, numeric, 1},
	{'Y', Year, numeric + delta, 1},
	{'u', Year, numeric + 2*delta, 1},
	{'r', Year, numeric + 3*delta, 1},
	{'U', Year, short, 1},
	{'U', Year, long, 4},
	{'U', Year, narrow, 5},

	{'Q', Quarter, numeric, 1},
	{'Q', Quarter, short, 3},
	{'Q', Quarter, long, 4},
	{'Q', Quarter, narrow, 5},
	{'q', Quarter, numeric + delta, 1},
	{'q', Quarter, short - delta, 3},
	{'q', Quarter, long - delta, 4},
	{'q', Quarter, narrow - delta, 5},

	{'M', Month, numeric, 1},
	{'M', Month, short, 3},
	{'M', Month, long, 4},
	{'M', Month, narrow, 5},
	{'L', Month, numeric + delta, 1},
	{'L', Month, short - delta, 3},
	{'L', Month, long - delta, 4},
	{'L', Month, narrow - delta, 5},
	{'l', Month, numeric + delta, 1},

	{'w', WeekOfYear, numeric, 1},

	{'W', WeekOfMonth, numeric, 1},

	{'E', Weekday, short, 1},
	{'E', Weekday, long, 4},
	{'E', Weekday, narrow, 5},
	{'E', Weekday, shorter, 6},
	{'c', Weekday, numeric + 2*delta, 1},
	{'c', Weekday, short - 2*delta, 3},
	{'c', Weekday, long - 2*delta, 4},
	{'c', Weekday, narrow - 2*delta, 5},
	{'c', Weekday, shorter - 2*delta, 6},
	{'e', Weekday, numeric + delta, 1},
	{'e', Weekday, short - delta, 3},
	{'e', Weekday, long - delta, 4},
	{'e', Weekday, narrow - delta, 5},
	{'e', Weekday, shorter - delta, 6},

	{'d', Day, numeric, 1},
	{'d', Day, short, 3},
	{'g', Day, numeric + delta, 1},

	{'D', DayOfYear, numeric, 1},

	{'F', DayOfWeekInMonth, numeric, 1},

	{'a', DayPeriod, short, 1},
	{'a', DayPeriod, long, 4},
	{'a', DayPeriod, narrow, 5},
	{'b', DayPeriod, short - delta, 1},
	{'b', DayPeriod, long - delta, 4},
	{'b', DayPeriod, narrow - delta, 5},
	{'B', DayPeriod, short - 3*delta, 1},
	{'B', DayPeriod, long - 3*delta, 4},
	{'B', DayPeriod, narrow - 3*delta, 5},

	{'H', Hour, numeric + 10*delta, 1},
	{'k', Hour, numeric + 11*delta, 1},
	{'h', Hour, numeric, 1},
	{'K', Hour, numeric + delta, 1},
	{'J', Hour, numeric + 5*delta, 1},
	{'j', Hour, numeric + 6*delta, 1},
	{'C', Hour, numeric + 7*delta, 1},

	{'m', Minute, numeric, 1},

	{'s', Second, numeric, 1},
	{'A', Second, numeric + delta, 1},

	{'S', FractionalSecond, numeric, 1},

	{'v', Zone, short - 2*delta, 1},
	{'v', Zone, long - 2*delta, 4},
	{'z', Zone, short, 1},
	{'z', Zone, long, 4},
	{'Z', Zone, narrow - delta, 1},
	{'Z', Zone, long - delta, 4},
	{'Z', Zone, short - delta, 5},
	{'O', Zone, short - delta, 1},
	{'O', Zone, long - delta, 4},
	{'V', Zone, short - delta, 1},
	{'V', Zone, long - delta, 2},
	{'V', Zone, long - 1 - delta, 3},
	{'V', Zone, long - 2 - delta, 4},
	{'X', Zone, narrow - delta, 1},
	{'X', Zone, short - delta, 2},
	{'X', Zone, long - delta, 4},
	{'x', Zone, narrow - delta, 1},
	{'x', Zone, short - delta, 2},
	{'x', Zone, long - delta, 4},
}

// RowOf returns the row of c repeated n times, as getCanonicalIndex does.
// It reports false if c is no field.
func RowOf(c byte, n int) (Row, bool) {
	for i := range len(rows) {
		if rows[i].Letter != c {
			continue
		}
		if i+1 < len(rows) && rows[i+1].Letter == c && int(rows[i+1].MinLen) <= n {
			continue
		}
		return rows[i], true
	}
	return Row{}, false
}

// FirstRow returns the first row of field f, which DateTimeMatcher::set adds
// when a skeleton implies f.
func FirstRow(f int) Row {
	for _, r := range rows {
		if int(r.Field) == f {
			return r
		}
	}
	panic("no row of field")
}

// Supported reports whether package datetime writes c repeated n times as ICU does.
// ICU writes numbers in at most 10 digits, and fractions of seconds in 13.
func Supported(c byte, n int) bool {
	switch c {
	case 'G', 'Q', 'q', 'a', 'Z', 'X', 'x':
		return n <= 5
	case 'b', 'B', 'E', 'e', 'c':
		return n <= 6
	case 'd':
		return n <= 2
	case 'z', 'V':
		return n <= 4
	case 'v', 'O':
		return n == 1 || n == 4
	case 'S':
		return n <= 13
	case 'y', 'Y', 'u', 'r', 'M', 'L', 'w', 'W', 'D', 'F', 'g', 'h', 'H', 'K', 'k',
		'm', 's', 'A':
		return n <= 10
	}
	return false
}

// SkeletonOnly reports whether only the formats of skeletons and patterns may have
// fields of c repeated n times, whose data Date and Time of package datetime don't
// look up: quarters, weeks, the numeric days of the week e and c, b and V.
func SkeletonOnly(c byte, n int) bool {
	switch c {
	case 'Q', 'q', 'w', 'W', 'Y', 'b', 'V':
		return true
	case 'e', 'c':
		return n <= 2
	}
	return false
}

// MaxTokens is the number of tokens at which FormatParser stops.
const MaxTokens = 50

// Tokens holds the tokens of a pattern as FormatParser splits it, into runs
// of an ASCII letter and single characters. Token i ends at Ends[i].
// Like FormatParser, [Tokens.Split] stops after [MaxTokens] tokens,
// and counts a character outside the BMP as two.
type Tokens struct {
	N    int
	Ends [MaxTokens]int
}

// Split sets t to the tokens of p.
func (t *Tokens) Split(p string) {
	t.N = 0
	for i, units := 0, 0; i < len(p); {
		j := i + 1
		if IsLetter(p[i]) {
			for j < len(p) && p[j] == p[i] {
				j++
			}
		} else if r, n := utf8.DecodeRuneInString(p[i:]); r >= 0x10000 {
			// A surrogate pair is two tokens in FormatParser.
			if units++; units == MaxTokens {
				return
			}
			j = i + n
		} else {
			j = i + n
		}
		t.Ends[t.N] = j
		t.N++
		i = j
		if units++; units == MaxTokens {
			return
		}
	}
}

// Token returns token i of p.
func (t *Tokens) Token(p string, i int) string {
	start := 0
	if i > 0 {
		start = t.Ends[i-1]
	}
	return p[start:t.Ends[i]]
}

// Quoted returns the quoted text that starts at token i of p, with its quotes,
// and the index of its last token, as FormatParser::getQuoteLiteral does.
func (t *Tokens) Quoted(p string, i int) (string, int) {
	start := 0
	if i > 0 {
		start = t.Ends[i-1]
	}
	i++
	for i < t.N {
		if t.Token(p, i) == "'" {
			if i+1 < t.N && t.Token(p, i+1) == "'" {
				// Two quotes in quoted text stand for one.
				i += 2
				continue
			}
			break
		}
		i++
	}
	return p[start:t.Ends[min(i, t.N-1)]], i
}

// Separator reports whether token i of p is a separator, as
// FormatParser::isPatternSeparator does. As in ICU, it takes character j
// for a dot if token j starts with one.
func (t *Tokens) Separator(p string, i int) bool {
	tok := t.Token(p, i)
	for j := 0; j < len(tok); j++ {
		switch tok[j] {
		case '\'', '\\', ' ', ':', '"', ',', '-':
			continue
		}
		if j < t.N && t.Token(p, j)[0] == '.' {
			continue
		}
		return false
	}
	return true
}

// IsLetter reports whether c is an ASCII letter.
func IsLetter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

// Field is a letter repeated Len times, such as MMM.
type Field struct {
	Letter byte
	Len    uint8
}

// Skeleton is a parsed skeleton or pattern, as PtnSkeleton holds it.
type Skeleton struct {
	Types  [NumFields]int16
	Fields [NumFields]Field // original in ICU.
	Base   [NumFields]Field // baseOriginal in ICU, the first row of each field.
}

// Parse parses the skeleton or pattern p as DateTimeMatcher::set does,
// which keeps the last field of each kind, adds s to m with S, adds a to h
// and K, and drops day periods with H and k.
func Parse(p string) Skeleton {
	s, _ := parse(p)
	return s
}

// Canonical returns the skeleton of the skeleton or pattern p as
// DateTimePatternGenerator::staticGetSkeleton does: the fields of [Parse]
// in order, but without the a that it adds.
func Canonical(p string) string {
	s, added := parse(p)
	if added {
		s.Fields[DayPeriod] = Field{}
	}
	return s.String()
}

// parse is [Parse], which also reports whether it added a.
func parse(p string) (s Skeleton, added bool) {
	var t Tokens
	t.Split(p)
	for i := 0; i < t.N; i++ {
		tok := t.Token(p, i)
		if tok[0] == '\'' {
			_, i = t.Quoted(p, i)
			continue
		}
		r, ok := RowOf(tok[0], len(tok))
		if !ok {
			continue
		}
		s.set(r, Field{tok[0], uint8(min(len(tok), 0xff))})
	}
	if s.Fields[Minute].Len > 0 && s.Fields[FractionalSecond].Len > 0 &&
		s.Fields[Second].Len == 0 {
		r := FirstRow(Second)
		s.set(r, Field{r.Letter, r.MinLen})
	}
	switch s.Fields[Hour].Letter {
	case 0:
	case 'h', 'K':
		if s.Fields[DayPeriod].Len == 0 {
			r := FirstRow(DayPeriod)
			s.set(r, Field{r.Letter, r.MinLen})
			added = true
		}
	default:
		s.Types[DayPeriod] = 0
		s.Fields[DayPeriod] = Field{}
		s.Base[DayPeriod] = Field{}
	}
	return s, added
}

func (s *Skeleton) set(r Row, f Field) {
	s.Fields[r.Field] = f
	s.Base[r.Field] = Field{r.Letter, r.MinLen}
	s.Types[r.Field] = r.Type
	if r.Type > 0 {
		s.Types[r.Field] += int16(f.Len)
	}
}

// String returns the fields of s in order, such as yMMMd.
func (s *Skeleton) String() string { return fieldsString(&s.Fields) }

// BaseString returns the base fields of s in order, such as yMMMd for yyMMMdd.
func (s *Skeleton) BaseString() string { return fieldsString(&s.Base) }

func fieldsString(fields *[NumFields]Field) string {
	var b []byte
	for _, f := range fields {
		for range f.Len {
			b = append(b, f.Letter)
		}
	}
	return string(b)
}

// FirstLetter returns the letter of the first base field of s, or 0 if none.
func (s *Skeleton) FirstLetter() byte {
	for _, f := range s.Base {
		if f.Len > 0 {
			return f.Letter
		}
	}
	return 0
}

// Mask returns the fields of s as a bit set, as DateTimeMatcher::getFieldMask does.
func (s *Skeleton) Mask() uint32 {
	var m uint32
	for i, t := range s.Types {
		if t != 0 {
			m |= 1 << i
		}
	}
	return m
}

// Distances of a field that a trial has in excess or lacks, which outweigh
// differences of types.
const (
	extraField   = 0x10000
	missingField = 0x1000
)

// Distance returns the distance from the fields of s in mask to those of trial,
// and the sets of fields that trial lacks or has in excess,
// as DateTimeMatcher::getDistance does.
func (s *Skeleton) Distance(
	trial *Skeleton, mask uint32,
) (dist int, missing, extra uint32) {
	for i := range NumFields {
		var t int16
		if mask&(1<<i) != 0 {
			t = s.Types[i]
		}
		u := trial.Types[i]
		switch {
		case t == u:
		case t == 0:
			dist += extraField
			extra |= 1 << i
		case u == 0:
			dist += missingField
			missing |= 1 << i
		default:
			dist += abs(int(t) - int(u))
		}
	}
	return dist, missing, extra
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
