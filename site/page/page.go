// Package page renders the page of the cldr site, with morpheus controls
// around the results of package [demo].
package page

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/romshark/morpheus/neo"

	"github.com/romshark/cldr/currency"
	"github.com/romshark/cldr/datetime"
	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/site/demo"
)

// Data is what the page needs besides the demos.
type Data struct {
	// Version is the tag of the latest release, such as v0.1.0.
	Version string

	// MorpheusVersion selects the morpheus scripts and styles on jsDelivr.
	// It must match go.mod, since they upgrade the markup of its templ components.
	MorpheusVersion string
}

func (d Data) morpheus(file string) string {
	const cdn = "https://cdn.jsdelivr.net/gh/romshark/morpheus@"
	return cdn + d.MorpheusVersion + "/min/" + file
}

func (d Data) goGet() string {
	return "go get github.com/romshark/cldr@" + d.Version
}

func (d Data) releaseURL() templ.SafeURL {
	return templ.SafeURL("https://github.com/romshark/cldr/releases/tag/" + d.Version)
}

// localeSuggestions are suggestions only. The fields take any tag.
var localeSuggestions = []string{
	"af", "am", "ar", "ar-EG", "ar-SA", "az", "be", "bg", "bn", "bs", "ca", "cs",
	"cy", "da", "de", "de-AT", "de-CH", "el", "en", "en-GB", "en-IN", "en-US",
	"es", "es-419", "es-MX", "et", "eu", "fa", "fi", "fil", "fr", "fr-CA",
	"fr-CH", "ga", "gl", "gu", "he", "hi", "hr", "hu", "hy", "id", "is", "it",
	"ja", "ka", "kk", "km", "kn", "ko", "lo", "lt", "lv", "mk", "ml", "mn",
	"mr", "ms", "my", "nb", "ne", "nl", "pa", "pl", "pt", "pt-BR", "pt-PT",
	"ro", "ru", "si", "sk", "sl", "sq", "sr", "sr-Latn", "sv", "sw", "ta",
	"te", "th", "tr", "uk", "ur", "uz", "vi", "yue", "zh", "zh-Hant",
	"zh-Hant-TW", "zu",
}

// nameInPresets are the languages that the Names parts offer to name in.
var nameInPresets = []string{"en", "de", "ja", "ar", "ru", "hi", "zh-Hant", "sw"}

type suggestion struct {
	Tag, Name, Dir string
}

func suggestions() []suggestion {
	out := make([]suggestion, len(localeSuggestions))
	for i, s := range localeSuggestions {
		t := locale.MustParse(s)
		dir := "ltr"
		if t.Direction() == locale.RightToLeft {
			dir = "rtl"
		}
		out[i] = suggestion{Tag: s, Name: display.Self(t), Dir: dir}
	}
	return out
}

type zoneSuggestion struct{ ID, Name string }

// zoneSuggestions names [demo.Zones] by their generic names in English,
// such as Pacific Time.
func zoneSuggestions() []zoneSuggestion {
	en := locale.MustParse("en")
	generic, err1 := datetime.Skeleton(en, "vvvv")
	specific, err2 := datetime.Skeleton(en, "zzzz")
	if err := errors.Join(err1, err2); err != nil {
		panic(err)
	}
	t := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)
	out := make([]zoneSuggestion, len(demo.Zones))
	for i, id := range demo.Zones {
		loc, err := time.LoadLocation(id)
		if err != nil {
			panic(err)
		}
		f := generic
		if loc == time.UTC {
			f = specific // The generic name of UTC is GMT+00:00.
		}
		out[i] = zoneSuggestion{ID: id, Name: f.Format(t.In(loc))}
	}
	return out
}

type regionSuggestion struct{ Code, Name string }

// regionSuggestions names [demo.Regions] in English.
func regionSuggestions() []regionSuggestion {
	en := display.In(locale.MustParse("en"))
	out := make([]regionSuggestion, len(demo.Regions))
	for i, r := range demo.Regions {
		out[i] = regionSuggestion{Code: r, Name: en.Region(r)}
	}
	return out
}

var currencies = []currency.Code{
	currency.EUR, currency.USD, currency.JPY, currency.GBP, currency.CHF,
	currency.INR, currency.CNY, currency.BRL, currency.RUB, currency.SAR,
	currency.ILS, currency.KRW, currency.MXN, currency.TRY, currency.SEK,
	currency.PLN, currency.EGP, currency.THB, currency.KWD, currency.CLP,
}

type option struct{ Value, Label string }

func currencyOptions() []option {
	en := locale.MustParse("en")
	out := make([]option, len(currencies))
	for i, c := range currencies {
		label := c.String()
		if sym := c.NarrowSymbol(en); sym != label {
			label += " " + sym
		}
		out[i] = option{Value: c.String(), Label: label}
	}
	return out
}

func options(values []string, empty string) []option {
	var out []option
	if empty != "" {
		out = append(out, option{Value: "", Label: empty})
	}
	for _, v := range values {
		out = append(out, option{Value: v, Label: v})
	}
	return out
}

// usageIcons are the Lucide icons of [demo.Usages], in static/icons.
var usageIcons = map[string]string{
	"default":       "circle-dot",
	"baromtrc":      "gauge",
	"blood-glucose": "syringe",
	"engine":        "cog",
	"floor":         "house",
	"fluid":         "glass-water",
	"focal-length":  "camera",
	"food":          "utensils",
	"geograph":      "map",
	"land":          "land-plot",
	"media":         "film",
	"oil":           "droplet",
	"person":        "person-standing",
	"person-age":    "cake",
	"person-height": "ruler",
	"rainfall":      "cloud-rain",
	"road":          "route",
	"snowfall":      "cloud-snow",
	"vehicle":       "car",
	"vehicle-fuel":  "fuel",
	"visiblty":      "eye",
	"weather":       "cloud-sun",
	"wind":          "wind",
}

// preset encodes key-value pairs as the data-preset that site.js applies.
func preset(kv ...string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func defaults(id string) demo.State {
	d, ok := demo.ByID(id)
	if !ok {
		panic("page: no demo " + id)
	}
	return d.Default
}

func result(id string) templ.Component {
	d, _ := demo.ByID(id)
	return d.Render(nil)
}

const pkg = "https://pkg.go.dev/github.com/romshark/cldr/"

// dateTimeOpts configures the date and time picker of the browser,
// where a step of 1 adds seconds.
func dateTimeOpts(value string, seconds bool) neo.TextInputOpts {
	opts := neo.TextInputOpts{
		Type:  neo.Set(neo.TextInputType("datetime-local")),
		Value: neo.Set(value),
	}
	if seconds {
		opts.Step = neo.Set(1.0)
	}
	return opts
}

// tagsOpts takes locale tags as chips, with the suggestions of localeInput.
// Unless they wrap, the chips stay on one row, which scrolls sideways.
func tagsOpts(value string, wrap bool) neo.TextInputOpts {
	opts := neo.TextInputOpts{
		Value:       neo.Set(value),
		List:        neo.Set("locales"),
		Placeholder: neo.Set("Add a tag"),
		Chips:       neo.Set(","),
	}
	if !wrap {
		opts.ChipsWrap = neo.Set(false)
	}
	return opts
}

// benchChart names bench/charts/Name.svg and its -dark twin.
type benchChart struct {
	Name, Label, Alt string
}

// benchCharts are the Performance tabs. The first opens selected.
var benchCharts = []benchChart{
	{
		"summary", "Summary",
		"The time per operation of x/text, go-playground and romshark/cldr" +
			" on a log scale, for 10 operations.",
	},
	{
		"binary-size", "Binary size",
		"The size in MB of 5 programs built with x/text, go-playground" +
			" and romshark/cldr.",
	},
	{
		"locales", "Locales",
		"The time per operation of x/text and romshark/cldr for parsing tags" +
			" and Accept-Language headers and for matching locales.",
	},
	{
		"plurals", "Plurals",
		"The time per operation of x/text, go-playground and romshark/cldr" +
			" for selecting plural categories.",
	},
	{
		"numbers", "Numbers",
		"The time per operation of x/text, go-playground and romshark/cldr" +
			" for formatting numbers and currency amounts.",
	},
	{
		"dates-and-times", "Dates",
		"The time per operation of go-playground and romshark/cldr" +
			" for formatting dates and times.",
	},
	{
		"display-names", "Names",
		"The time per operation of x/text and romshark/cldr for naming locales.",
	},
	{
		"collation", "Collation",
		"The time per operation of x/text and romshark/cldr for comparing" +
			" strings and computing sort keys.",
	},
}

func integerOpts(value string, nonNegative bool) neo.TextInputOpts {
	opts := neo.TextInputOpts{
		Format:           neo.Set(neo.TextInputFormatNumber),
		DecimalPlaces:    neo.Set(0),
		Inputmode:        neo.Set(neo.TextInputInputmodeNumeric),
		Value:            neo.Set(value),
		Stepper:          neo.Set(true),
		IncrementIcon:    neo.Set("plus"),
		DecrementIcon:    neo.Set("minus"),
		Scrub:            neo.Set(neo.TextInputScrubHorizontal),
		ScrubSensitivity: neo.Set(0.1),
	}
	if nonNegative {
		opts.Min = neo.Set(0.0)
		opts.Placeholder = neo.Set("0")
	}
	return opts
}

// headOf returns title without its last word.
func headOf(title string) string {
	return title[:max(strings.LastIndexByte(title, ' '), 0)]
}

// lastWord returns the last word of title.
func lastWord(title string) string {
	return title[strings.LastIndexByte(title, ' ')+1:]
}

// appendExample shows Format methods beside their Append counterparts.
// TestAppendExample checks its alloc comments.
func appendExample() templ.Component {
	return demo.Code(
		demo.CodeLine{Code: `tag := locale.MustParse("de-CH")`},
		demo.CodeLine{Code: "n := number.Currency(tag, currency.CHF)"},
		demo.CodeLine{Code: "s, _ := n.FormatFloat(1234.5)", Result: "1 alloc"},
		demo.CodeLine{Code: "b, _ = n.AppendFloat(b[:0], 1234.5)", Result: "0 allocs"},
		demo.CodeLine{Code: "d := datetime.Date(tag, datetime.Full)"},
		demo.CodeLine{Code: "s = d.Format(t)", Result: "1 alloc"},
		demo.CodeLine{Code: "b = d.Append(b[:0], t)", Result: "0 allocs"},
	)
}
