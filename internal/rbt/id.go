package rbt

import "strings"

// Direction is the direction in which rules or IDs apply.
type Direction uint8

const (
	Forward Direction = iota
	Reverse
)

// SingleID is a transform in an ID, such as [:Greek:] Greek-Latin.
type SingleID struct {
	// Canon is the canonical ID, with the filter and the inverse.
	Canon string
	// Basic is the ID without filter, such as Any-NFD, or "" for none.
	Basic string
	// Filter is the filter of the transform, nil for none.
	Filter *Set
}

// specs holds the parts of an ID, as ICU's TransliteratorIDParser::Specs.
type specs struct {
	source, target, variant string
	sawSource               bool
	filter                  string // the pattern of the filter
	filterSet               *Set
}

// inverses holds the special inverses of targets with the source Any, by
// their loose names, as ICU registers them.
var inverses = map[string]string{
	"remove": "Null",
	"nfc":    "NFD",
	"nfd":    "NFC",
	"nfkc":   "NFKD",
	"nfkd":   "NFKC",
	"fcc":    "NFD",
	"fcd":    "FCD",
	"null":   "Null",
	"upper":  "Lower",
	"lower":  "Upper",
	"title":  "Lower",
}

// AnyTargets is implemented by the Props that know the targets of the IDs
// Any-Target that ICU registers for AnyTransliterator, whose inverse is
// Any-Null.
type AnyTargets interface {
	IsAnyTarget(target string) bool
}

func specialInverse(target string, props Props) (string, bool) {
	key := strings.ToLower(target)
	if inv, ok := inverses[key]; ok {
		return inv, true
	}
	if at, ok := props.(AnyTargets); ok && at.IsAnyTarget(target) {
		return "Null", true
	}
	return "", false
}

// parseChar skips white space and then c, if present.
func parseChar(id []rune, pos *int, c rune) bool {
	skipWhiteSpace(id, pos)
	if *pos < len(id) && id[*pos] == c {
		*pos++
		return true
	}
	return false
}

func skipWhiteSpace(id []rune, pos *int) {
	for *pos < len(id) && IsPatternWhiteSpace(id[*pos]) {
		*pos++
	}
}

// parseIdentifier returns the Unicode identifier at id[*pos:], as ICU's
// ICU_Utility::parseUnicodeIdentifier does.
func parseIdentifier(id []rune, pos *int) string {
	name, end := parseReference(id, *pos)
	*pos = end
	return name
}

// parseFilterID parses [filter] Source-Target/Variant, as ICU's
// TransliteratorIDParser::parseFilterID does.
func parseFilterID(id []rune, pos *int, allowFilter bool, props Props) *specs {
	var first, source, target, variant, filter string
	var filterSet *Set
	var delimiter rune
	count := 0
	start := *pos
	for {
		skipWhiteSpace(id, pos)
		if *pos == len(id) {
			break
		}
		if allowFilter && filter == "" && ResemblesSet(id, *pos) {
			s, end, err := ParseSet(id, *pos, props, nil)
			if err != nil {
				*pos = start
				return nil
			}
			filter, filterSet = string(id[*pos:end]), s
			*pos = end
			continue
		}
		if delimiter == 0 {
			c := id[*pos]
			if c == '-' && target == "" || c == '/' && variant == "" {
				delimiter = c
				*pos++
				continue
			}
		}
		if delimiter == 0 && count > 0 {
			break
		}
		spec := parseIdentifier(id, pos)
		if spec == "" {
			break
		}
		switch delimiter {
		case 0:
			first = spec
		case '-':
			target = spec
		case '/':
			variant = spec
		}
		count++
		delimiter = 0
	}
	if first != "" {
		if target == "" {
			target = first
		} else {
			source = first
		}
	}
	if source == "" && target == "" {
		*pos = start
		return nil
	}
	sawSource := true
	if source == "" {
		source, sawSource = "Any", false
	}
	if target == "" {
		target = "Any"
	}
	return &specs{source, target, variant, sawSource, filter, filterSet}
}

// specsToID ports ICU's TransliteratorIDParser::specsToID.
func specsToID(s *specs, dir Direction) SingleID {
	if s == nil {
		return SingleID{}
	}
	var buf, prefix string
	if dir == Forward {
		if s.sawSource {
			buf = s.source + "-"
		} else {
			prefix = s.source + "-"
		}
		buf += s.target
	} else {
		buf = s.target + "-" + s.source
	}
	if s.variant != "" {
		buf += "/" + s.variant
	}
	return SingleID{Canon: s.filter + buf, Basic: prefix + buf}
}

// specsToSpecialInverse ports ICU's TransliteratorIDParser::specsToSpecialInverse.
func specsToSpecialInverse(s *specs, props Props) (SingleID, bool) {
	if !strings.EqualFold(s.source, "Any") {
		return SingleID{}, false
	}
	inv, ok := specialInverse(s.target, props)
	if !ok {
		return SingleID{}, false
	}
	buf := s.filter
	if s.sawSource {
		buf += "Any-"
	}
	buf += inv
	basic := "Any-" + inv
	if s.variant != "" {
		buf += "/" + s.variant
		basic += "/" + s.variant
	}
	return SingleID{Canon: buf, Basic: basic}, true
}

// parseSingleID parses an ID with an optional filter and inverse, such as
// [:Greek:] Greek-Latin (Latin-Greek), as ICU's
// TransliteratorIDParser::parseSingleID does.
func parseSingleID(id []rune, pos *int, dir Direction, props Props) (SingleID, bool) {
	start := *pos
	var a, b *specs
	sawParen := false
	for pass := 1; pass <= 2; pass++ {
		if pass == 2 {
			a = parseFilterID(id, pos, true, props)
			if a == nil {
				*pos = start
				return SingleID{}, false
			}
		}
		if parseChar(id, pos, '(') {
			sawParen = true
			if !parseChar(id, pos, ')') {
				b = parseFilterID(id, pos, true, props)
				if b == nil || !parseChar(id, pos, ')') {
					*pos = start
					return SingleID{}, false
				}
			}
			break
		}
	}
	var single SingleID
	if sawParen {
		if dir == Forward {
			inv := specsToID(b, Forward)
			single = specsToID(a, Forward)
			single.Canon += "(" + inv.Canon + ")"
			if a != nil {
				single.Filter = a.filterSet
			}
		} else {
			inv := specsToID(a, Forward)
			single = specsToID(b, Forward)
			single.Canon += "(" + inv.Canon + ")"
			if b != nil {
				single.Filter = b.filterSet
			}
		}
		return single, true
	}
	if dir == Forward {
		single = specsToID(a, Forward)
	} else {
		var ok bool
		if single, ok = specsToSpecialInverse(a, props); !ok {
			single = specsToID(a, Reverse)
		}
	}
	single.Filter = a.filterSet
	return single, true
}

// parseGlobalFilter ports ICU's TransliteratorIDParser::parseGlobalFilter.
// withParens is -1 if parentheses are optional, 0 if disallowed and 1 if
// required; it returns whether they were present.
func parseGlobalFilter(id []rune, pos *int, withParens int, props Props) (*Set, int) {
	start := *pos
	switch withParens {
	case -1:
		withParens = 0
		if parseChar(id, pos, '(') {
			withParens = 1
		}
	case 1:
		if !parseChar(id, pos, '(') {
			*pos = start
			return nil, withParens
		}
	}
	skipWhiteSpace(id, pos)
	if !ResemblesSet(id, *pos) {
		return nil, withParens
	}
	s, end, err := ParseSet(id, *pos, props, nil)
	if err != nil {
		*pos = start
		return nil, withParens
	}
	*pos = end
	if withParens == 1 && !parseChar(id, pos, ')') {
		*pos = start
		return nil, withParens
	}
	return s, withParens
}

// CompoundID is an ID of transforms separated by semicolons, such as
// Any-Latin; Latin-ASCII, as ParseCompoundID returns it.
type CompoundID struct {
	// List holds the transforms in the order they apply.
	List []SingleID
	// Filter is the global filter, nil for none.
	Filter *Set
	// Compound is set if the canonical ID has a semicolon, for which ICU
	// makes a compound transform even of one transform.
	Compound bool
}

// ParseCompoundID parses an ID of transforms with optional filters, as ICU's
// TransliteratorIDParser::parseCompoundID does.
func ParseCompoundID(id string, dir Direction, props Props) (CompoundID, bool) {
	text := []rune(id)
	pos := 0
	var c CompoundID
	if f, _ := parseGlobalFilter(text, &pos, 0, props); f != nil {
		if parseChar(text, &pos, ';') {
			c.Compound = true
		} else {
			pos = 0
		}
		if dir == Forward {
			c.Filter = f
		}
	}
	sawDelimiter := true
	for {
		single, ok := parseSingleID(text, &pos, dir, props)
		if !ok {
			break
		}
		if dir == Forward {
			c.List = append(c.List, single)
		} else {
			c.List = append([]SingleID{single}, c.List...)
		}
		if !parseChar(text, &pos, ';') {
			sawDelimiter = false
			break
		}
	}
	if len(c.List) == 0 {
		return CompoundID{}, false
	}
	if len(c.List) > 1 {
		c.Compound = true
	}
	if sawDelimiter {
		if f, _ := parseGlobalFilter(text, &pos, 1, props); f != nil {
			parseChar(text, &pos, ';')
			c.Compound = true
			if dir == Reverse {
				c.Filter = f
			}
		}
	}
	skipWhiteSpace(text, &pos)
	if pos != len(text) {
		return CompoundID{}, false
	}
	return c, true
}

// SplitID returns the source, target and variant of a basic ID, as ICU's
// TransliteratorIDParser::IDtoSTV does.
func SplitID(id string) (source, target, variant string, sawSource bool) {
	source = "Any"
	sep := strings.IndexByte(id, '-')
	vsep := strings.IndexByte(id, '/')
	if vsep < 0 {
		vsep = len(id)
	}
	sawSource = true
	switch {
	case sep < 0:
		target = id[:vsep]
		variant = id[vsep:]
		sawSource = false
	case sep < vsep:
		if sep > 0 {
			source = id[:sep]
		} else {
			sawSource = false
		}
		target = id[sep+1 : vsep]
		variant = id[vsep:]
	default:
		if vsep > 0 {
			source = id[:vsep]
		} else {
			sawSource = false
		}
		variant = id[vsep:sep]
		target = id[sep+1:]
	}
	variant = strings.TrimPrefix(variant, "/")
	return source, target, variant, sawSource
}

// JoinID returns the ID of a source, target and variant, as ICU's
// TransliteratorIDParser::STVtoID does.
func JoinID(source, target, variant string) string {
	id := source
	if id == "" {
		id = "Any"
	}
	id += "-" + target
	if variant != "" {
		id += "/" + variant
	}
	return id
}
