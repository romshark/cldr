package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/translit"
)

// TranslitPreset is a transform with a text it suits.
type TranslitPreset struct {
	Label, ID, Text string
}

var TranslitPresets = []TranslitPreset{
	{
		"Any script to ASCII", "Any-Latin; Latin-ASCII",
		"Αθήνα, Москва, 東京, 서울, القاهرة, दिल्ली",
	},
	{"Russian by BGN/PCGN", "Russian-Latin/BGN", "Щёлково, Хабаровск, Чебоксары"},
	{"Chinese in pinyin", "Han-Latin", "北京欢迎你"},
	{"Greek by UNGEGN", "Greek-Latin/UNGEGN", "Θεσσαλονίκη"},
	{"Only Greek in capitals", "[:Greek:] Any-Upper", "Αθήνα is Athens"},
	{"Typography", "Any-Publishing", `"Don't" -- he said...`},
	{"Spanish in IPA", "es-es_FONIPA", "Buenos Aires"},
	{"Escapes", "Any-Hex/Unicode", "Grüße 👋"},
}

var translitDemo = Demo{
	ID: "translit",
	Default: State{
		"id":   TranslitPresets[0].ID,
		"text": TranslitPresets[0].Text,
	},
	render: renderTranslit,
}

type translitStep struct {
	ID, Out string
}

type translitView struct {
	Errs  []string
	Lines []CodeLine
	Steps []translitStep
}

func renderTranslit(s State) templ.Component {
	var v translitView
	id, text := strings.TrimSpace(s["id"]), s["text"]
	t, err := translit.New(id)
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return translitResult(v)
	}
	v.Lines = []CodeLine{
		{Code: "t, err := translit.New(" + quote(id) + ")"},
		{Code: "t.Apply(" + quote(text) + ")", Result: t.Apply(text)},
	}
	v.Steps = translitSteps(id, text)
	return translitResult(v)
}

// translitSteps returns text after each transform of a compound ID, or nil
// unless id has several that New takes alone, as a global filter it doesn't.
func translitSteps(id, text string) []translitStep {
	var steps []translitStep
	for part := range strings.SplitSeq(id, ";") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		t, err := translit.New(part)
		if err != nil {
			return nil
		}
		text = t.Apply(text)
		steps = append(steps, translitStep{ID: part, Out: text})
	}
	if len(steps) < 2 {
		return nil
	}
	return steps
}

// TranslitRulePreset is a set of rules with a text it suits.
type TranslitRulePreset struct {
	Label, Rules, Text string
}

var TranslitRulePresets = []TranslitRulePreset{
	{
		"URL slugs",
		":: Any-Latin;\n:: Latin-ASCII;\n:: Lower;\n" +
			"# Drop what precedes the first letter or digit and follows the last.\n" +
			"^ [^a-z0-9]+ > ;\n" +
			"[^a-z0-9]+ } [a-z0-9] > '-';\n" +
			"[^a-z0-9] > ;",
		"¡Crème Brûlée à Zürich, 2026!",
	},
	{
		"German umlauts",
		"ä > ae; ö > oe; ü > ue; ß > ss;\nÄ > Ae; Ö > Oe; Ü > Ue;\n:: Latin-ASCII;",
		"Grüße aus Köln, Besançon",
	},
	{
		"Spanish sounds",
		"$front = [eéií];\nc } $front > s;\nc > k;\nqu } $front > k;\n" +
			"z > s;\nll > y;\nh > ;",
		"cielo, casa, queso, zapato, llama, hola",
	},
}

var translitRulesDemo = Demo{
	ID: "translitrules",
	Default: State{
		"rules": TranslitRulePresets[0].Rules,
		"text":  TranslitRulePresets[0].Text,
	},
	render: renderTranslitRules,
}

func renderTranslitRules(s State) templ.Component {
	var v translitView
	rules, text := s["rules"], s["text"]
	t, err := translit.Compile(rules)
	if err != nil {
		v.Errs = append(v.Errs, err.Error())
		return translitResult(v)
	}
	v.Lines = []CodeLine{
		{Code: "t, err := translit.Compile(" + rawString(rules) + ")"},
		{Code: "t.Apply(" + quote(text) + ")", Result: t.Apply(text)},
	}
	return translitResult(v)
}

// rawString returns s as a Go raw string literal, or else as a quoted one.
func rawString(s string) string {
	if strings.Contains(s, "`") || strings.Contains(s, "\r") {
		return strconv.Quote(s)
	}
	return "`" + s + "`"
}
