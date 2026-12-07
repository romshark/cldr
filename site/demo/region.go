package demo

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
)

var regionDemo = Demo{
	ID:      "region",
	Default: State{"region": "150", "in": "en"},
	render:  renderRegion,
}

// RegionPresets are continents, groupings and deprecated codes.
var RegionPresets = []string{
	"001", "019", "419", "150", "142", "009", "EU", "UN", "MX", "AQ", "SU",
}

// groupings are the regions outside the tree that [locale.Subregions] spans
// from 001.
var groupings = []string{"003", "202", "419", "EU", "EZ", "UN"}

// Regions are the regions that the Region field suggests: the tree from 001
// and the groupings, sorted by code.
var Regions = allRegions()

func allRegions() []string {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(r string) {
		if seen[r] {
			return
		}
		seen[r] = true
		for c := range locale.Subregions(r) {
			walk(c)
		}
	}
	walk("001")
	for _, g := range groupings {
		walk(g)
	}
	return slices.Sorted(maps.Keys(seen))
}

// regionLink is a button that sets the Region field to Code.
type regionLink struct {
	Code, Name string
}

func (r regionLink) preset() string {
	b, err := json.Marshal(map[string]string{"region": r.Code})
	if err != nil {
		panic(err)
	}
	return string(b)
}

type subregion struct {
	regionLink
	Subregions []regionLink
}

type regionView struct {
	Input, Code, Name string
	// Replaced reports whether Code replaces a deprecated Input, such as RU for SU.
	Replaced  bool
	In, InDir string
	Errs      []string
	Lines     []CodeLine
	// Path runs from 001 down to the region that contains Code directly.
	Path, Groupings []regionLink
	Subregions      []subregion
	// Nested reports whether some subregion has subregions.
	Nested bool
}

func renderRegion(s State) templ.Component {
	v := regionView{Input: strings.TrimSpace(s["region"])}
	in, err := parseTag(s["in"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.In, v.InDir = in.String(), dir(in)
	namer := display.In(in)
	link := func(code string) regionLink {
		return regionLink{Code: code, Name: namer.Region(code)}
	}

	t, err := locale.Parse("und-" + v.Input)
	if !isRegionCode(v.Input) || err != nil || english.Region(v.Input) == "" {
		v.Errs = append(v.Errs, quote(v.Input)+" isn't a region, such as DE or 150")
		return regionResult(v)
	}
	v.Code, v.Name = t.Region(), namer.Region(v.Input)
	v.Replaced = v.Code != strings.ToUpper(v.Input)

	path := regionPath(v.Code)
	for _, r := range path {
		v.Path = append(v.Path, link(r))
	}
	for _, g := range groupings {
		if g != v.Code && !slices.Contains(path, g) && locale.RegionContains(g, v.Code) {
			v.Groupings = append(v.Groupings, link(g))
		}
	}
	subs := slices.Collect(locale.Subregions(v.Input))
	for _, r := range subs {
		sub := subregion{regionLink: link(r)}
		for c := range locale.Subregions(r) {
			sub.Subregions = append(sub.Subregions, link(c))
		}
		v.Nested = v.Nested || len(sub.Subregions) > 0
		v.Subregions = append(v.Subregions, sub)
	}

	group := "001"
	if len(path) > 0 {
		group = path[len(path)-1]
	}
	v.Lines = []CodeLine{
		{Code: "namer := display.In(locale.MustParse(" + quote(v.In) + "))"},
		{Code: "namer.Region(" + quote(v.Input) + ")", Result: v.Name},
		{
			Code:   "slices.Collect(locale.Subregions(" + quote(v.Input) + "))",
			Result: listString(subs),
		},
		{
			Code:   "locale.RegionContains(" + quote(group) + ", " + quote(v.Input) + ")",
			Result: strconv.FormatBool(locale.RegionContains(group, v.Input)),
		},
	}
	return regionResult(v)
}

// isRegionCode reports whether s has the form of a region subtag.
func isRegionCode(s string) bool {
	letters := len(s) == 2
	digits := len(s) == 3
	for i := range len(s) {
		c := s[i] | 0x20
		letters = letters && 'a' <= c && c <= 'z'
		digits = digits && '0' <= s[i] && s[i] <= '9'
	}
	return letters || digits
}

// regionPath returns the regions from 001 down to the one that contains code
// directly, or nil if 001 doesn't contain code.
func regionPath(code string) []string {
	if code == "001" || !locale.RegionContains("001", code) {
		return nil
	}
	path := []string{"001"}
	for {
		next := ""
		for r := range locale.Subregions(path[len(path)-1]) {
			if r != code && locale.RegionContains(r, code) {
				next = r
				break
			}
		}
		if next == "" {
			return path
		}
		path = append(path, next)
	}
}

// listString writes s as fmt does, up to 9 elements.
func listString(s []string) string {
	if len(s) > 9 {
		return "[" + strings.Join(s[:9], " ") + " …]"
	}
	return "[" + strings.Join(s, " ") + "]"
}
