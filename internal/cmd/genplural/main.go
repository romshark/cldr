package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/romshark/cldr/internal/gen"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/locale"
)

// cldrFS holds the files of CLDR:
//
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/plurals.json
// https://github.com/unicode-org/cldr-json/blob/main/cldr-json/cldr-core/supplemental/ordinals.json
//
//go:embed plurals.json ordinals.json
var cldrFS embed.FS

// ModelVersion omits _unicodeVersion, which cldr-json doesn't keep current:
// it is 16.0.0 in CLDR 49, which is for Unicode 18.
type ModelVersion struct {
	CLDRVersion string `json:"_cldrVersion"`
}

type ModelCardinalSupplemental struct {
	Version             ModelVersion                `json:"version"`
	PluralsTypeCardinal map[string]ModelPluralRules `json:"plurals-type-cardinal"`
}

type ModelOrdinalSupplemental struct {
	Version            ModelVersion                `json:"version"`
	PluralsTypeOrdinal map[string]ModelPluralRules `json:"plurals-type-ordinal"`
}

// ModelPluralRules holds the rule of each plural category: its condition,
// followed by samples, such as "n = 1 @integer 1 @decimal 1.0, 1.00".
type ModelPluralRules struct {
	Zero  string `json:"pluralRule-count-zero"`
	One   string `json:"pluralRule-count-one"`
	Two   string `json:"pluralRule-count-two"`
	Few   string `json:"pluralRule-count-few"`
	Many  string `json:"pluralRule-count-many"`
	Other string `json:"pluralRule-count-other"`
}

type ModelOrdinal struct {
	Supplemental ModelOrdinalSupplemental `json:"supplemental"`
}

type ModelCardinal struct {
	Supplemental ModelCardinalSupplemental `json:"supplemental"`
}

// categories are the plural categories other than "other",
// in the order of [ruleSet]. Package plural names the constant of a category
// and the field of Categories that marks it by the identifier.
var categories = [...]struct{ name, identifier string }{
	{"zero", "Zero"},
	{"one", "One"},
	{"two", "Two"},
	{"few", "Few"},
	{"many", "Many"},
}

// icuOrder lists the indexes of categories in alphabetical order, in which ICU tests
// their rules. A number with a negative exponent, such as 1.2E-3 in fr, can match
// both many and one, and ICU picks many.
var icuOrder = [...]int{3, 4, 1, 2, 0}

// ruleSet holds the conditions of the plural categories in the order of [categories],
// with "" for a category the rules lack. Other is the category of the remaining numbers.
type ruleSet [len(categories)]string

func (m ModelPluralRules) ruleSet() ruleSet {
	var s ruleSet
	for i, rule := range [...]string{m.Zero, m.One, m.Two, m.Few, m.Many} {
		s[i] = condition(rule)
	}
	return s
}

// condition returns the condition of rule without its samples.
func condition(rule string) string {
	condition, _, _ := strings.Cut(rule, "@")
	return strings.TrimSpace(condition)
}

func main() {
	fOut := flag.String("out", "plural_gen.go", "Output Go file path")
	fPkgName := flag.String("pkgname", "plural", "Output Go package name")
	flag.Parse()

	if err := generate(*fOut, *fPkgName, cldrFS); err != nil {
		panic(err)
	}
}

// generate writes the Go source of the plural rules in fsys to the file path.
func generate(path, pkgName string, fsys fs.FS) error {
	ordinals, err := gen.ReadJSON[ModelOrdinal](fsys, "ordinals.json")
	if err != nil {
		return err
	}
	cardinals, err := gen.ReadJSON[ModelCardinal](fsys, "plurals.json")
	if err != nil {
		return err
	}

	var buffer bytes.Buffer
	if err := write(&buffer, pkgName, &cardinals, &ordinals); err != nil {
		return err
	}
	return gen.WriteSource(path, buffer.Bytes())
}

func write(
	b *bytes.Buffer, pkgName string, cardinals *ModelCardinal, ordinals *ModelOrdinal,
) error {
	cardinalRules := cardinals.Supplemental.PluralsTypeCardinal
	ordinalRules := ordinals.Supplemental.PluralsTypeOrdinal
	if _, ok := cardinalRules["und"]; !ok {
		return errors.New("no rules of the root locale und")
	}
	for k := range ordinalRules {
		if _, ok := cardinalRules[k]; !ok {
			return fmt.Errorf("ordinal rules of %q without cardinal rules", k)
		}
	}
	// Package plural looks up the canonical tag of a locale.
	// An alias, such as mo, sh or tl, parses as another tag: ro, sr-Latn or fil.
	// It isn't registered, so that package plural doesn't report its tag
	// as a locale with rules of its own.
	var locales, aliases []string
	isLocale := make(map[string]bool)
	for _, k := range slices.Sorted(maps.Keys(cardinalRules)) {
		tag, err := locale.Parse(k)
		if err != nil {
			return err
		}
		if tag.String() == k {
			locales = append(locales, k)
			isLocale[k] = true
		} else {
			aliases = append(aliases, k)
		}
	}
	for _, k := range aliases {
		l := resolve(locale.MustParse(k), isLocale)
		if cardinalRules[k].ruleSet() != cardinalRules[l].ruleSet() ||
			ordinalRules[k].ruleSet() != ordinalRules[l].ruleSet() {
			return fmt.Errorf("alias %q with rules other than those of %q", k, l)
		}
	}

	writef := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }

	writef("// Code generated by github.com/romshark/cldr/internal/cmd/genplural. " +
		"DO NOT EDIT.\n")
	writef("// CLDR Version: %s\n\n", cardinals.Supplemental.Version.CLDRVersion)

	writef("package %s\n\n", pkgName)
	writef("import \"github.com/romshark/cldr/internal/phash\"\n\n")

	// Locales share the functions of equal rule sets.
	funcIndexes := map[ruleSet]int{}
	var funcRuleSets []ruleSet
	funcIndex := func(s ruleSet) int {
		i, ok := funcIndexes[s]
		if !ok {
			i = len(funcRuleSets)
			funcIndexes[s] = i
			funcRuleSets = append(funcRuleSets, s)
		}
		return i
	}

	// Tables, unlike a call for each locale, take little code.
	ids, err := phash.New(locales)
	if err != nil {
		return err
	}
	writef("var ruleIDs = %#v\n\n", ids)
	und, _ := phash.Find(&ids, "und")
	writef("// und is the index of the root locale in ruleIDs.\nconst und = %d\n\n", und)
	writef("var ruleEntries = [...]localeRules{\n")
	for i := range ids.Len() {
		cardinal := cardinalRules[ids.Key(i)].ruleSet()
		ordinal := ordinalRules[ids.Key(i)].ruleSet()
		writef("{%s,\n%s,\n%d, %d}, // %s\n",
			categoriesLiteral(cardinal), categoriesLiteral(ordinal),
			funcIndex(cardinal), funcIndex(ordinal), ids.Key(i))
	}
	writef("}\n\n")
	if len(funcRuleSets) > 1<<8 {
		return errors.New("too many rule sets")
	}

	writef("var selects = [...]func(Operands) string{\n")
	for i := range funcRuleSets {
		writef("select%d,\n", i)
	}
	writef("}\n")

	for i, s := range funcRuleSets {
		if err := writeFunc(writef, "select"+strconv.Itoa(i), s); err != nil {
			return err
		}
	}
	return nil
}

// resolve returns the locale whose rules package plural uses for tag:
// that of tag without its extensions and private use subtags, or of its nearest
// parent, which package plural finds by removing the last subtag.
// isLocale reports the locales with rules.
func resolve(tag locale.Tag, isLocale map[string]bool) string {
	subtags := []string{tag.Language()}
	for _, s := range [...]string{tag.Script(), tag.Region()} {
		if s != "" {
			subtags = append(subtags, s)
		}
	}
	subtags = append(subtags, tag.Variants()...)
	for n := len(subtags); n > 0; n-- {
		if l := strings.Join(subtags[:n], "-"); isLocale[l] {
			return l
		}
	}
	return "und"
}

// categoriesLiteral returns the Categories literal of the categories of s.
func categoriesLiteral(s ruleSet) string {
	var b strings.Builder
	b.WriteString("Categories{")
	for i, c := range categories {
		if s[i] != "" {
			b.WriteString(c.identifier)
			b.WriteString(": true, ")
		}
	}
	b.WriteString("Other: true}")
	return b.String()
}

// writeFunc writes the function name, which selects the plural category by s.
func writeFunc(writef func(format string, args ...any), name string, s ruleSet) error {
	if s == (ruleSet{}) {
		writef("\n// %s selects [Other].\n", name)
	} else {
		writef("\n// %s selects by the rules:\n//\n", name)
		for i, c := range categories {
			if s[i] == "" {
				continue
			}
			for _, line := range ruleLines(c.name, s[i]) {
				writef("//\t%s\n", line)
			}
		}
	}
	writef("func %s(o Operands) string {\n", name)
	for _, i := range icuOrder {
		c := categories[i]
		if s[i] == "" {
			continue
		}
		expr, err := compile(s[i])
		if err != nil {
			return fmt.Errorf("compiling %q: %w", s[i], err)
		}
		writef("if %s {\nreturn %s\n}\n", expr, c.identifier)
	}
	writef("return Other\n}\n")
	return nil
}

// maxCommentWidth is the most columns that a line of a rule comment takes,
// with a tab as 4 columns.
const maxCommentWidth = 90

// ruleLines returns the comment lines that show the condition of category.
// A condition that doesn't fit on one line breaks before each or.
// A part that still doesn't fit breaks before each and, with a deeper indentation,
// because and binds tighter than or.
func ruleLines(category, condition string) []string {
	// A comment line starts with "//" and a tab, which take 4 columns.
	fits := func(line string) bool { return 4+len(line) <= maxCommentWidth }
	if line := category + ": " + condition; fits(line) {
		return []string{line}
	}
	var lines []string
	for i, group := range strings.Split(condition, " or ") {
		start := "    or "
		if i == 0 {
			start = category + ": "
		}
		if fits(start + group) {
			lines = append(lines, start+group)
			continue
		}
		for j, r := range strings.Split(group, " and ") {
			if j > 0 {
				start = "        and "
			}
			lines = append(lines, start+r)
		}
	}
	return lines
}

var (
	errUnexpectedEnd   = errors.New("unexpected end of condition")
	errUnexpectedToken = errors.New("unexpected token")
	errOperand         = errors.New("unsupported operand")
	errValue           = errors.New("invalid value")
	errRange           = errors.New("invalid range")
)

// compile returns the Go expression of the plural rule condition,
// which tests the variable o of type Operands.
// The condition is in the preferred [syntax of plural rules], without samples:
// % for the modulus and = or != for relations. The old keywords mod, is, in
// and within, which TR35 keeps for backward compatibility, are errors.
//
// [syntax of plural rules]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Plural_rules_syntax
func compile(condition string) (string, error) {
	p := parser{tokens: strings.Fields(condition)}
	var or []string
	for {
		var and []relation
		for {
			r, err := p.relation()
			if err != nil {
				return "", err
			}
			and = append(and, r)
			if !p.accept("and") {
				break
			}
		}
		or = append(or, conjunction(and))
		if !p.accept("or") {
			break
		}
	}
	if p.pos < len(p.tokens) {
		return "", fmt.Errorf("%w: %q", errUnexpectedToken, p.tokens[p.pos])
	}
	return strings.Join(or, " ||\n"), nil
}

// relation is a relation of a plural rule condition.
type relation struct {
	expr  string // Go expression without || outside parentheses. Tests I in place of n.
	n     bool   // The relation tests n.
	equal bool   // The operator is =. Otherwise it is !=.
}

// conjunction returns the Go expression of the relations joined by and.
//
// Operands holds no n. The rules compare n only with integers,
// which n equals when F is 0 and I equals them.
func conjunction(relations []relation) string {
	integer := slices.ContainsFunc(relations, func(r relation) bool {
		return r.n && r.equal
	})
	exprs := make([]string, 0, len(relations)+1)
	if integer {
		exprs = append(exprs, "o.F == 0")
	}
	for _, r := range relations {
		if !r.n || integer {
			exprs = append(exprs, r.expr)
			continue
		}
		// n differs from integers with a fraction.
		expr := r.expr
		if strings.Contains(expr, " && ") {
			expr = "(" + expr + ")"
		}
		exprs = append(exprs, "(o.F != 0 || "+expr+")")
	}
	return strings.Join(exprs, " && ")
}

// parser parses the tokens of a plural rule condition.
type parser struct {
	tokens []string
	pos    int
}

func (p *parser) next() (string, error) {
	if p.pos >= len(p.tokens) {
		return "", errUnexpectedEnd
	}
	p.pos++
	return p.tokens[p.pos-1], nil
}

func (p *parser) accept(token string) bool {
	if p.pos < len(p.tokens) && p.tokens[p.pos] == token {
		p.pos++
		return true
	}
	return false
}

// relation parses a relation, such as "n % 10 = 2..4,9".
func (p *parser) relation() (relation, error) {
	operand, err := p.next()
	if err != nil {
		return relation{}, err
	}
	var x string
	switch operand {
	case "n", "i":
		x = "o.I"
	case "v":
		x = "o.V"
	case "f":
		x = "o.F"
	case "t":
		x = "o.T"
	case "c", "e":
		x = "o.C"
	default:
		return relation{}, fmt.Errorf("%w: %q", errOperand, operand)
	}
	if p.accept("%") {
		m, err := p.next()
		if err != nil {
			return relation{}, err
		}
		if v, err := parseValue(m); err != nil || v == 0 {
			return relation{}, fmt.Errorf("%w: modulus %q", errValue, m)
		}
		x += "%" + m
	}

	op, err := p.next()
	if err != nil {
		return relation{}, err
	}
	if op != "=" && op != "!=" {
		return relation{}, fmt.Errorf("%w: %q", errUnexpectedToken, op)
	}
	list, err := p.next()
	if err != nil {
		return relation{}, err
	}
	in, notIn, err := rangeList(x, list)
	if err != nil {
		return relation{}, err
	}
	r := relation{expr: notIn, n: operand == "n", equal: op == "="}
	if r.equal {
		r.expr = in
	}
	return r, nil
}

// rangeList returns the Go expressions that test whether x is in the range list,
// such as "2..4,9", and whether it is not. Neither holds || outside of parentheses.
func rangeList(x, list string) (in, notIn string, err error) {
	items := strings.Split(list, ",")
	ins := make([]string, len(items))
	notIns := make([]string, len(items))
	for i, item := range items {
		low, high, isRange := strings.Cut(item, "..")
		a, err := parseValue(low)
		if err != nil {
			return "", "", err
		}
		if !isRange {
			ins[i] = x + " == " + low
			notIns[i] = x + " != " + low
			continue
		}
		b, err := parseValue(high)
		if err != nil {
			return "", "", err
		}
		switch {
		case a > b:
			return "", "", fmt.Errorf("%w: %q", errRange, item)
		case a == 0 && !strings.HasPrefix(x, "o.C"):
			// The operands but the exponent are never negative.
			ins[i] = x + " <= " + high
			notIns[i] = x + " > " + high
		default:
			ins[i] = x + " >= " + low + " && " + x + " <= " + high
			notIns[i] = "(" + x + " < " + low + " || " + x + " > " + high + ")"
		}
	}
	if len(ins) == 1 {
		return ins[0], notIns[0], nil
	}
	for i, s := range ins {
		if strings.Contains(s, " && ") {
			ins[i] = "(" + s + ")"
		}
	}
	return "(" + strings.Join(ins, " || ") + ")", strings.Join(notIns, " && "), nil
}

// parseValue parses a value of a plural rule, a decimal integer such as "10".
// TR35 allows leading zeros, but parseValue rejects them: rangeList copies
// the value into Go source, where 010 would be the octal number 8.
func parseValue(s string) (uint64, error) {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil || len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("%w: %q", errValue, s)
	}
	return v, nil
}
