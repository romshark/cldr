package demo

import (
	"github.com/a-h/templ"

	"github.com/romshark/cldr/plural"
)

var pluralGridDemo = Demo{
	ID:      "pluralgrid",
	Default: State{"locale": "ru", "kind": "cardinal"},
	render:  renderPluralGrid,
}

// gridSize goes past 111 so the grid shows 101 and 111 beside 1 and 11.
const gridSize = 120

type pluralCell struct {
	N   int
	Cat string
}

type pluralLegend struct {
	Cat   string
	Count int
}

type pluralGridView struct {
	Tag, Kind string
	Errs      []string
	Grid      []pluralCell
	Legend    []pluralLegend
}

func renderPluralGrid(s State) templ.Component {
	v := pluralGridView{Kind: s["kind"]}
	if v.Kind != "ordinal" {
		v.Kind = "cardinal"
	}
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag = tag.String()
	cardinal, ordinal := plural.LocaleFuncs(tag)
	cardinalCats, ordinalCats := plural.LocaleCategories(tag)
	selectCat, cats := cardinal, cardinalCats
	if v.Kind == "ordinal" {
		selectCat, cats = ordinal, ordinalCats
	}
	count := map[string]int{}
	for n := range gridSize {
		c := selectCat(plural.Operands{I: uint64(n)})
		count[c]++
		v.Grid = append(v.Grid, pluralCell{N: n, Cat: c})
	}
	for _, c := range categories(cats) {
		v.Legend = append(v.Legend, pluralLegend{Cat: c, Count: count[c]})
	}
	return pluralGridResult(v)
}

// call returns the call of plural.LocaleCategories for the categories of v.Kind.
func (v pluralGridView) call() string {
	vars := "cardinal, _"
	if v.Kind == "ordinal" {
		vars = "_, ordinal"
	}
	return vars + " := plural.LocaleCategories(locale.MustParse(" + quote(v.Tag) + "))"
}
