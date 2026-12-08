package main

import (
	"bufio"
	"bytes"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/rbt"
)

// ucdFields lists the fields of ppucd.txt that gentranslit reads,
// which ucd.txt keeps. Binary properties are present or prefixed by "-".
var ucdFields = []string{
	// Enumerated properties.
	"gc", "sc", "ccc", "blk", "WB", "dt",
	// String properties. The full case mappings, such as lc, are only
	// those that differ from the simple ones, such as slc.
	"dm", "lc", "uc", "tc", "slc", "suc", "stc", "Conditional_Case_Mappings",
	// Binary properties.
	"AHex", "Alpha", "Bidi_C", "Bidi_M", "Cased", "CI", "Comp_Ex", "CWCF",
	"CWCM", "CWKCF", "CWL", "CWT", "CWU", "Dash", "Dep", "DI", "Dia", "EBase",
	"EComp", "EMod", "Emoji", "EPres", "Ext", "ExtPict", "Gr_Base", "Gr_Ext",
	"Gr_Link", "Hex", "Hyphen", "IDC", "Ideo", "IDS", "IDSB", "IDST", "Join_C",
	"LOE", "Lower", "Math", "NChar", "Pat_Syn", "Pat_WS", "PCM", "QMark",
	"Radical", "RI", "SD", "STerm", "Term", "UIdeo", "Upper", "VS", "WSpace",
	"XIDC", "XIDS",
}

// ucd holds the Unicode properties of ucd.txt.
type ucd struct {
	version string

	// propNames maps the loose names of properties to their short names.
	propNames map[string]string
	// valueNames maps the short name of an enumerated property and
	// the loose name of a value to the value's short name.
	valueNames map[string]map[string]string
	// names holds the names of each property, the short one first, and
	// values the property and names of each value, in the order of
	// ucd.txt.
	names  map[string][]string
	values [][]string

	enum   map[string][]string        // Short value names by code point.
	binary map[string][]bool          // Values by code point.
	str    map[string]map[rune]string // Values that aren't the code point.

	// finalSigma holds the code points with the condition Final_Sigma.
	finalSigma map[rune]string

	sets map[string]*rbt.Set
}

const numRunes = rbt.MaxRune + 1

// parseUCD parses ucd.txt, which has the format of ICU's ppucd.txt.
func parseUCD(data []byte) (*ucd, error) {
	u := &ucd{
		propNames:  make(map[string]string),
		valueNames: make(map[string]map[string]string),
		names:      make(map[string][]string),
		enum:       make(map[string][]string),
		binary:     make(map[string][]bool),
		str:        make(map[string]map[rune]string),
		finalSigma: make(map[rune]string),
		sets:       make(map[string]*rbt.Set),
	}
	keep := make(map[string]bool)
	for _, f := range ucdFields {
		keep[f] = true
	}
	var defaults, block map[string]string
	var blockLo, blockHi rune
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, 1<<20)
	line := 0
	for sc.Scan() {
		line++
		text := sc.Text()
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = text[:i]
		}
		if text == "" {
			continue
		}
		f := strings.Split(text, ";")
		var err error
		switch f[0] {
		case "ucd":
			u.version = f[1]
		case "property":
			if len(f) < 4 {
				return nil, fmt.Errorf("ucd.txt:%d: short property", line)
			}
			short := f[2]
			if short == "" {
				short = f[3]
			}
			if !keep[short] {
				continue
			}
			for _, name := range f[2:] {
				if name != "" {
					u.propNames[rbt.LooseName(name)] = short
					u.names[short] = append(u.names[short], name)
				}
			}
			switch f[1] {
			case "Binary":
				u.binary[short] = make([]bool, numRunes)
			case "Enumerated", "Catalog":
				u.enum[short] = make([]string, numRunes)
				u.valueNames[short] = make(map[string]string)
			case "String":
				u.str[short] = make(map[rune]string)
			}
		case "value":
			names, ok := u.valueNames[f[1]]
			if !ok {
				continue
			}
			line := []string{f[1]}
			for _, name := range f[2:] {
				if name != "" {
					names[rbt.LooseName(name)] = f[2]
					line = append(line, name)
				}
			}
			u.values = append(u.values, line)
		case "defaults":
			defaults = applyFields(f[2:], nil, keep)
			err = u.set(0, rbt.MaxRune, defaults)
		case "block":
			blockLo, blockHi, err = parseRange(f[1])
			if err == nil {
				block = applyFields(f[2:], defaults, keep)
				err = u.set(blockLo, blockHi, block)
			}
		case "cp", "unassigned":
			var lo, hi rune
			lo, hi, err = parseRange(f[1])
			if err != nil {
				break
			}
			base := defaults
			if lo >= blockLo && hi <= blockHi {
				if f[0] == "cp" {
					base = block
				} else {
					base = clone(defaults)
					base["blk"] = block["blk"]
				}
			}
			err = u.set(lo, hi, applyFields(f[2:], base, keep))
		}
		if err != nil {
			return nil, fmt.Errorf("ucd.txt:%d: %w", line, err)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for _, p := range ucdFields {
		if u.enum[p] == nil && u.binary[p] == nil && u.str[p] == nil &&
			p != "Conditional_Case_Mappings" {
			return nil, fmt.Errorf("ucd.txt: no property %s", p)
		}
	}
	return u, nil
}

func clone(m map[string]string) map[string]string {
	c := make(map[string]string, len(m))
	maps.Copy(c, m)
	return c
}

// parseRange parses a code point or a range such as 0000..007F.
func parseRange(s string) (lo, hi rune, err error) {
	a, b, ok := strings.Cut(s, "..")
	if !ok {
		b = a
	}
	x, err := strconv.ParseUint(a, 16, 32)
	if err != nil {
		return 0, 0, err
	}
	y, err := strconv.ParseUint(b, 16, 32)
	if err != nil || y < x || y > rbt.MaxRune {
		return 0, 0, fmt.Errorf("bad range %q", s)
	}
	return rune(x), rune(y), nil
}

// applyFields returns base with the fields f of the properties of keep
// applied. Binary properties map to "Y" or "N".
func applyFields(
	f []string, base map[string]string, keep map[string]bool,
) map[string]string {
	m := clone(base)
	for _, field := range f {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			v = "Y"
			if strings.HasPrefix(k, "-") {
				k, v = k[1:], "N"
			}
		}
		if !keep[k] {
			continue
		}
		m[k] = v
	}
	return m
}

// set sets the properties of lo through hi to m.
func (u *ucd) set(lo, hi rune, m map[string]string) error {
	for p, values := range u.enum {
		v := m[p]
		if v == "" && p == "ccc" {
			v = "0" // ppucd.txt lacks the default.
		}
		if v != "" {
			if _, ok := u.valueNames[p][rbt.LooseName(v)]; !ok {
				return fmt.Errorf("unknown value %s=%s", p, v)
			}
		}
		for c := lo; c <= hi; c++ {
			values[c] = v
		}
	}
	for p, values := range u.binary {
		v := m[p] == "Y"
		for c := lo; c <= hi; c++ {
			values[c] = v
		}
	}
	for p, values := range u.str {
		// <code point> stands for the code point itself.
		v := m[p]
		if v == "" || strings.HasPrefix(v, "<") {
			for c := lo; c <= hi; c++ {
				delete(values, c)
			}
			continue
		}
		s, err := parseCodePoints(v)
		if err != nil {
			return err
		}
		for c := lo; c <= hi; c++ {
			values[c] = s
		}
	}
	for c := lo; c <= hi; c++ {
		delete(u.finalSigma, c)
	}
	if v := m["Conditional_Case_Mappings"]; v != "" {
		for cond := range strings.SplitSeq(v, ",") {
			ctx, maps, _ := strings.Cut(cond, ":")
			if ctx != "Final_Sigma" {
				continue
			}
			for mp := range strings.SplitSeq(maps, "&") {
				if k, s, _ := strings.Cut(mp, "="); k == "lc" {
					lc, err := parseCodePoints(s)
					if err != nil {
						return err
					}
					for c := lo; c <= hi; c++ {
						u.finalSigma[c] = lc
					}
				}
			}
		}
	}
	return nil
}

// parseCodePoints parses hexadecimal code points separated by spaces.
func parseCodePoints(s string) (string, error) {
	var b strings.Builder
	for f := range strings.FieldsSeq(s) {
		c, err := strconv.ParseUint(f, 16, 32)
		if err != nil || c > rbt.MaxRune {
			return "", fmt.Errorf("bad code point %q", f)
		}
		b.WriteRune(rune(c))
	}
	return b.String(), nil
}

// Property implements [rbt.Props].
func (u *ucd) Property(name, value string) (*rbt.Set, bool) {
	p, ok := u.propNames[rbt.LooseName(name)]
	if !ok {
		return nil, false
	}
	key := p + "=" + rbt.LooseName(value)
	if s, ok := u.sets[key]; ok {
		return s, s != nil
	}
	s := u.property(p, value)
	u.sets[key] = s
	return s, s != nil
}

func (u *ucd) property(p, value string) *rbt.Set {
	if bits, ok := u.binary[p]; ok {
		want := true
		switch rbt.LooseName(value) {
		case "", "y", "yes", "t", "true":
		case "n", "no", "f", "false":
			want = false
		default:
			return nil
		}
		return setOf(func(c rune) bool { return bits[c] == want })
	}
	values, ok := u.enum[p]
	if !ok {
		return nil
	}
	if p == "gc" {
		v, ok := u.valueNames[p][rbt.LooseName(value)]
		if !ok {
			return nil
		}
		// A value of one letter, or LC, is a group of categories.
		return setOf(func(c rune) bool {
			gc := values[c]
			switch v {
			case "LC":
				return gc == "Lu" || gc == "Ll" || gc == "Lt"
			case "C", "L", "M", "N", "P", "S", "Z":
				return gc[0] == v[0]
			}
			return gc == v
		})
	}
	v, ok := u.valueNames[p][rbt.LooseName(value)]
	if !ok {
		return nil
	}
	return setOf(func(c rune) bool { return values[c] == v })
}

// setOf returns the set of the code points for which f is true.
func setOf(f func(rune) bool) *rbt.Set {
	s := new(rbt.Set)
	lo := rune(-1)
	for c := rune(0); c <= numRunes; c++ {
		in := c < numRunes && f(c)
		if in && lo < 0 {
			lo = c
		} else if !in && lo >= 0 {
			s.Ranges = append(s.Ranges, lo, c-1)
			lo = -1
		}
	}
	return s
}

// caseMapping returns the full case mapping of c by the property full, such
// as lc, or else by the simple one, such as slc.
func (u *ucd) caseMapping(c rune, full, simple string) string {
	if s, ok := u.str[full][c]; ok {
		return s
	}
	if s, ok := u.str[simple][c]; ok {
		return s
	}
	return string(c)
}
