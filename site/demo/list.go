package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/list"
	"github.com/romshark/cldr/locale"
)

var listDemo = Demo{
	ID: "list",
	Default: State{
		"locales": ListPresets[0].Locales,
		"items":   ListPresets[0].Items,
		"type":    ListPresets[0].Type,
	},
	render: renderList,
}

// ListPreset is a list that shows the patterns of some locales.
type ListPreset struct {
	Label, Type, Items, Locales string
}

const listLocales = "en, en-GB, de, fr, es, it, ru, ja, zh, ar, he, hi, mn"

var ListPresets = []ListPreset{
	{"Names", "and", "Anna, Ben, Inés", listLocales},
	{"Alternatives", "or", "tea, coffee, water", listLocales},
	{"Measurements", "unit", "5 ft, 11 in", listLocales},
	{"Spanish y as e", "and", "Pedro, Inés", "es, es-MX, ca, gl, pt"},
	{"Spanish o as u", "or", "siete, ocho", "es, es-MX, ca, gl, pt"},
	{"Hebrew ו-", "and", "יוסי, Anna", "he, ar, en"},
}

// listTypes are the functions of package list by the values of the type field.
var listTypes = map[string]struct {
	name string
	f    func(locale.Tag, list.Width) list.Format
}{
	"and":  {"list.And", list.And},
	"or":   {"list.Or", list.Or},
	"unit": {"list.Unit", list.Unit},
}

var listWidths = [...]struct {
	name  string
	width list.Width
}{
	{"list.Wide", list.Wide},
	{"list.Short", list.Short},
	{"list.Narrow", list.Narrow},
}

type listRow struct {
	Tag, Dir, Err string
	Lists         [len(listWidths)]string
}

type listView struct {
	Lines []CodeLine
	Rows  []listRow
	Err   string
}

func renderList(s State) templ.Component {
	var v listView
	typ, ok := listTypes[s["type"]]
	if !ok {
		v.Err = quote(s["type"]) + " isn't and, or or unit"
		return listResult(v)
	}
	items := splitList(s["items"])
	args := make([]string, len(items))
	for i, item := range items {
		args[i] = quote(item)
	}
	format := ").Format(" + strings.Join(args, ", ") + ")"
	for _, in := range splitList(s["locales"]) {
		tag, err := parseTag(in)
		if err != nil {
			v.Rows = append(v.Rows, listRow{Tag: in, Err: err.Error()})
			continue
		}
		r := listRow{Tag: tag.String(), Dir: dir(tag)}
		for i, w := range listWidths {
			r.Lists[i] = typ.f(tag, w.width).Format(items...)
		}
		if v.Lines == nil {
			v.Lines = []CodeLine{{Code: "tag := locale.MustParse(" + quote(r.Tag) + ")"}}
			for i, w := range listWidths {
				v.Lines = append(v.Lines, CodeLine{
					Code:   typ.name + "(tag, " + w.name + format,
					Result: r.Lists[i],
				})
			}
		}
		v.Rows = append(v.Rows, r)
	}
	return listResult(v)
}
