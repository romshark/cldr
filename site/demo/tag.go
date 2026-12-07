package demo

import (
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
)

var tagDemo = Demo{
	ID:      "tag",
	Default: State{"tag": "iw_IL"},
	render:  renderTag,
}

// TagPresets are inputs that each show something [locale.Parse] does.
var TagPresets = []string{
	"iw_IL", "uk-UA", "sh", "cmn-TW", "en-SU", "zh-min-nan", "art-lojban",
	"pa-PK", "und-Arab", "de-1901", "de-DE-u-co-phonebk", "en-YY", "en--US",
}

type tagRow struct {
	Call, Value string
	// Lang and Dir mark a Value written in the locale, such as its name.
	Lang, Dir string
	// Err marks Value as an error message.
	Err bool
	// Chain renders in place of Value, with dimmed arrows.
	Chain []string
}

type tagView struct {
	Input, Tag string
	Err        string
	Rows       []tagRow
}

// keywords are the -u- keys that the packages of cldr read.
var keywords = []string{"ca", "co", "hc", "ka", "kf", "kn", "nu", "rg"}

func renderTag(s State) templ.Component {
	v := tagView{Input: strings.TrimSpace(s["tag"])}
	t, err := locale.Parse(v.Input)
	v.Tag = t.String()
	if err != nil {
		v.Err = err.Error()
		return tagTable(v)
	}
	valid := tagRow{Call: "t.Validate()", Value: "nil"}
	if err := t.Validate(); err != nil {
		valid.Value, valid.Err = err.Error(), true
	}
	chain := []string{t.String()}
	for p := t.Parent(); ; p = p.Parent() {
		chain = append(chain, p.String())
		if p == locale.Root {
			break
		}
	}
	v.Rows = []tagRow{
		valid,
		{Call: "t.Language()", Value: quote(t.Language())},
		{Call: "t.Script()", Value: quote(t.Script())},
		{Call: "t.Region()", Value: quote(t.Region())},
	}
	if vs := t.Variants(); len(vs) > 0 {
		v.Rows = append(v.Rows, tagRow{
			Call: "t.Variants()", Value: strings.Join(vs, ", "),
		})
	}
	for _, k := range keywords {
		if kv := t.Keyword(k); kv != "" {
			v.Rows = append(v.Rows, tagRow{
				Call: "t.Keyword(" + quote(k) + ")", Value: quote(kv),
			})
		}
	}
	v.Rows = append(v.Rows,
		tagRow{Call: "t.Maximize()", Value: t.Maximize().String()},
		tagRow{Call: "t.Minimize()", Value: t.Minimize().String()},
		tagRow{Call: "t.Parent()…", Value: strings.Join(chain, " → "), Chain: chain},
		tagRow{Call: "t.Direction()", Value: t.Direction().String()},
		tagRow{Call: "display.In(en).Name(t)", Value: english.Name(t)},
		tagRow{
			Call: "display.Self(t)", Value: display.Self(t),
			Lang: t.String(), Dir: dir(t),
		},
	)
	return tagTable(v)
}
