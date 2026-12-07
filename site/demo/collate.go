package demo

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/collate"
)

var collateDemo = Demo{
	ID: "collate",
	Default: State{
		"locale": CollatePresets[0].Locale,
		"words":  CollatePresets[0].Words,
	},
	render: renderCollate,
}

// CollatePreset is a list of words that a locale sorts in its own way.
type CollatePreset struct {
	Label, Locale, Words string
}

var CollatePresets = []CollatePreset{
	{
		"Swedish å, ä and ö", "sv",
		"zebra, ångström, apple, ärlig, öl, ost, Åsa, orm, Örebro",
	},
	{
		"German phone book", "de-u-co-phonebk",
		"Müller, Mueller, Muller, Mülheim, Mader, Mäder, Maier",
	},
	{
		"Numbers by value", "en-u-kn",
		"file10.txt, file2.txt, File1.txt, file1.txt, file20.txt, file3.txt",
	},
	{
		"Traditional Spanish", "es-u-co-trad",
		"chico, cosa, cuna, llama, luz, lago, ñu, nube, centro",
	},
	{"Danish aa", "da", "Aalborg, Aarhus, Odense, Århus, Ærø, Østerbro, Zealand, Abild"},
	{"Lithuanian y", "lt", "yra, ir, kas, jis, ąžuolas, ylakiai, iki"},
	{"Japanese kana", "ja", "カタカナ, かたかな, 漢字, ひらがな, ヒラガナ, ローマ字, あい"},
	{
		"Ignore punctuation", "en-u-ka-shifted",
		"co-op, coop, co op, coöp, Coop, cooperate",
	},
	{"Uppercase first", "en-u-kf-upper", "apple, Apple, APPLE, banana, Banana, bAnana"},
}

// collateRow is the row height in px of .slope li in site.css,
// which the lines between the lists are drawn to.
const collateRow = 30

type collateLink struct {
	Y1, Y2 int
	Moved  bool
}

type collateView struct {
	Tag, Dir     string
	Errs         []string
	Bytes, Order []string
	Links        []collateLink
	Height       int
	Key          string
}

func renderCollate(s State) templ.Component {
	var v collateView
	tag, err := parseTag(s["locale"])
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
	}
	v.Tag, v.Dir = tag.String(), dir(tag)
	c := collate.New(tag)
	words := splitList(s["words"])
	v.Bytes = slices.Sorted(slices.Values(words))
	v.Order = slices.Clone(words)
	slices.SortStableFunc(v.Order, c.Compare)

	// Link duplicates in order, so no two lines end at one row.
	used := make([]bool, len(v.Order))
	for i, w := range v.Bytes {
		for j, x := range v.Order {
			if !used[j] && x == w {
				used[j] = true
				v.Links = append(v.Links, collateLink{
					Y1: i*collateRow + collateRow/2, Y2: j*collateRow + collateRow/2,
					Moved: i != j,
				})
				break
			}
		}
	}
	v.Height = len(words) * collateRow
	if len(v.Order) > 0 {
		key := c.Key(nil, v.Order[0])
		var b strings.Builder
		for i, x := range key {
			if i == 12 {
				b.WriteString(" …")
				break
			}
			if i > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%02x", x)
		}
		v.Key = b.String()
	}
	return collateResult(v)
}

func (l collateLink) path() string {
	y1, y2 := strconv.Itoa(l.Y1), strconv.Itoa(l.Y2)
	return "M0 " + y1 + "C50 " + y1 + " 50 " + y2 + " 100 " + y2
}
