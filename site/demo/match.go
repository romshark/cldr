package demo

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/romshark/cldr/locale"
)

var matchDemo = Demo{
	ID: "match",
	Default: State{
		"supported": "en, de, es-419, fr, pt-BR, zh-Hant",
		"header":    "es-AR, en;q=0.8",
	},
	render: renderMatch,
}

// HeaderPresets are Accept-Language headers to match
// against the default supported locales.
var HeaderPresets = []string{
	"es-AR, en;q=0.8", "de-CH", "pt-PT", "zh-TW", "fr-CA;q=0.5, en-GB",
	"nb, sv;q=0.5", "sr-Latn",
}

type matchRow struct {
	Desired, Supported, Conf string
	// Invalid is the error of [locale.Tag.Validate], which matching ignores.
	Invalid string
}

// skipped is a header entry that [locale.ParseAcceptLanguage] skips.
type skipped struct {
	Entry, Reason string
	// IllFormed tells an ill-formed entry from a wildcard or a weight of 0.
	IllFormed bool
}

type matchView struct {
	Header    string
	Supported []string
	Desired   []string
	Errs      []string
	// Pick is the index in Supported of the match, and Conf its confidence.
	Pick    int
	PickFor string
	Conf    string
	Matched bool
	PerTag  []matchRow
	Skipped []skipped
	// Result is what the code line shows Match returning.
	Result string
}

func renderMatch(s State) templ.Component {
	v := matchView{Header: strings.TrimSpace(s["header"])}
	var supported []locale.Tag
	for _, in := range splitList(s["supported"]) {
		t, err := parseTag(in)
		if err != nil {
			v.Errs = append(v.Errs, err.Error())
			continue
		}
		supported = append(supported, t)
		v.Supported = append(v.Supported, t.String())
	}
	if len(supported) == 0 {
		v.Errs = append(v.Errs, "The matcher needs a supported locale.")
		return matchResult(v)
	}
	m := locale.NewMatcher(supported...)
	desired := locale.ParseAcceptLanguage(v.Header)
	for _, d := range desired {
		v.Desired = append(v.Desired, d.String())
	}
	i, j, conf := m.Match(desired...)
	v.Result = strconv.Itoa(i) + ", " + strconv.Itoa(j) + ", " + conf.String()
	v.Pick, v.Conf, v.Matched = i, conf.String(), conf != locale.No
	if j >= 0 {
		v.PickFor = desired[j].String()
	}
	for _, d := range desired {
		i, _, conf := m.Match(d)
		r := matchRow{Desired: d.String(), Conf: conf.String()}
		if conf != locale.No {
			r.Supported = v.Supported[i]
		}
		if err := d.Validate(); err != nil {
			r.Invalid = err.Error()
		}
		v.PerTag = append(v.PerTag, r)
	}
	v.Skipped = skippedEntries(v.Header)
	return matchResult(v)
}

// skippedEntries returns the entries of header that
// [locale.ParseAcceptLanguage] skips, and why.
func skippedEntries(header string) []skipped {
	var out []skipped
	for e := range strings.SplitSeq(header, ",") {
		e = strings.TrimSpace(e)
		if e == "" || len(locale.ParseAcceptLanguage(e)) == 1 {
			continue
		}
		r, q, _ := strings.Cut(e, ";")
		r, q = strings.TrimSpace(r), strings.TrimSpace(q)
		s := skipped{Entry: e}
		if r == "*" {
			s.Reason = "the wildcard, which the default of the matcher covers"
		} else if _, err := locale.Parse(r); err != nil {
			s.Reason, s.IllFormed = err.Error(), true
		} else if isWeight0(q) {
			s.Reason = "a weight of 0 makes it unacceptable"
		} else {
			s.Reason, s.IllFormed = "ill-formed weight "+quote(q), true
		}
		out = append(out, s)
	}
	return out
}

// isWeight0 reports whether q is a [weight] of 0, such as q=0.000.
//
// [weight]: https://www.rfc-editor.org/rfc/rfc9110#name-quality-values
func isWeight0(q string) bool {
	v, ok := strings.CutPrefix(strings.ToLower(q), "q=")
	return ok && (v == "0" ||
		strings.HasPrefix(v, "0.") && len(v) <= 5 && strings.Trim(v[2:], "0") == "")
}

func (v matchView) code() string {
	return "m.Match(locale.ParseAcceptLanguage(" + quote(v.Header) + ")...)"
}
