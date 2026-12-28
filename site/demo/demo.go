// Package demo renders the demo results of the cldr site, into the generated
// page and, compiled to WebAssembly, in the browser.
package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"maps"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // For time.LoadLocation in the browser.

	"github.com/a-h/templ"

	"github.com/romshark/cldr/display"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/number"
	"github.com/romshark/cldr/plural"
)

// State maps the data-k keys of the controls of a demo to their values.
type State map[string]string

// Demo is a section of the site.
type Demo struct {
	ID string
	// Default is the state the page opens with.
	Default State
	render  func(State) templ.Component
}

// Render renders s, taking the keys it lacks from d.Default.
func (d Demo) Render(s State) templ.Component {
	m := maps.Clone(d.Default)
	maps.Copy(m, s)
	return d.render(m)
}

var demos = []Demo{
	ledgerDemo,
	tagDemo,
	matchDemo,
	regionDemo,
	pluralDemo,
	pluralGridDemo,
	pluralRangeDemo,
	numberDemo,
	currencyDemo,
	dateDemo,
	dateSkeletonDemo,
	weekDemo,
	relTimeDemo,
	unitDemo,
	unitPluralDemo,
	preferDemo,
	systemDemo,
	convertDemo,
	ordinalDemo,
	spelloutDemo,
	displayDemo,
	codesDemo,
	casingDemo,
	quoteDemo,
	listDemo,
	collateDemo,
	translitDemo,
	translitRulesDemo,
}

// All returns the demos in page order.
func All() []Demo { return demos }

// ByID looks up a demo.
func ByID(id string) (Demo, bool) {
	for _, d := range demos {
		if d.ID == id {
			return d, true
		}
	}
	return Demo{}, false
}

// RenderJSON is [Demo.Render] for a [State] in JSON.
func RenderJSON(w io.Writer, id, stateJSON string) error {
	d, ok := ByID(id)
	if !ok {
		return fmt.Errorf("demo: unknown demo %q", id)
	}
	var s State
	if err := json.Unmarshal([]byte(stateJSON), &s); err != nil {
		return fmt.Errorf("demo: decoding state: %w", err)
	}
	return d.Render(s).Render(context.Background(), w)
}

var english = display.In(locale.MustParse("en"))

func parseTag(s string) (locale.Tag, error) {
	return locale.Parse(strings.TrimSpace(s))
}

// withKeyword adds -u-key-value to s, ahead of any private use subtags,
// unless value is empty or s sets key.
func withKeyword(s, key, value string) string {
	s = strings.TrimSpace(s)
	if value == "" {
		return s
	}
	if t, err := locale.Parse(s); err == nil && t.Keyword(key) != "" {
		return s
	}
	kv := key + "-" + value
	lower := singletons.Replace(s)
	if strings.HasPrefix(lower, "x-") {
		s, lower = "und-"+s, "und-"+lower
	}
	private := strings.Index(lower, "-x-")
	if private < 0 {
		private = len(s)
	}
	if i := strings.Index(lower[:private], "-u-"); i >= 0 {
		return s[:i+3] + kv + "-" + s[i+3:]
	}
	return s[:private] + "-u-" + kv + s[private:]
}

// singletons puts the separators and singletons that withKeyword looks for
// in canonical form. Unlike [strings.ToLower], it keeps the length of any text.
var singletons = strings.NewReplacer("_", "-", "U", "u", "X", "x")

// splitList splits s at commas and line breaks, dropping blank items.
func splitList(s string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	})
	out := f[:0]
	for _, x := range f {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// num keeps integers exact, which float64 can't past 2^53,
// and lets the demos call FormatInt for them.
type num struct {
	Int     int64
	Float   float64
	IsFloat bool
}

func parseNumber(s string) (num, error) {
	s = strings.TrimSpace(s)
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return num{Int: i}, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return num{}, fmt.Errorf("%q isn't a number", s)
	}
	return num{Float: f, IsFloat: true}, nil
}

func (n num) Float64() float64 {
	if n.IsFloat {
		return n.Float
	}
	return float64(n.Int)
}

func formatNumber(f number.Format, n num) (string, plural.Operands) {
	if n.IsFloat {
		return f.FormatFloat(n.Float)
	}
	return f.FormatInt(n.Int)
}

func (n num) String() string {
	if n.IsFloat {
		return strconv.FormatFloat(n.Float, 'f', -1, 64)
	}
	return strconv.FormatInt(n.Int, 10)
}

// Zones are the zones that the zone fields suggest, one or more for each
// standard offset in use today. site.js starts the fields at the zone
// of the visitor.
var Zones = []string{
	"UTC",
	"Pacific/Pago_Pago", "Pacific/Honolulu", "Pacific/Marquesas", "America/Anchorage",
	"America/Los_Angeles", "America/Denver", "America/Phoenix", "America/Chicago",
	"America/Mexico_City", "America/New_York", "America/Bogota", "America/Halifax",
	"America/Santiago", "America/St_Johns", "America/Sao_Paulo",
	"America/Argentina/Buenos_Aires", "America/Noronha", "Atlantic/Azores",
	"Europe/London", "Europe/Dublin", "Africa/Lagos", "Europe/Paris", "Europe/Berlin",
	"Africa/Cairo", "Africa/Johannesburg", "Europe/Athens", "Europe/Istanbul",
	"Europe/Moscow", "Asia/Riyadh", "Asia/Tehran", "Asia/Dubai", "Asia/Kabul",
	"Asia/Karachi", "Asia/Kolkata", "Asia/Kathmandu", "Asia/Dhaka", "Asia/Yangon",
	"Asia/Bangkok", "Asia/Jakarta", "Asia/Shanghai", "Asia/Singapore", "Australia/Perth",
	"Australia/Eucla", "Asia/Tokyo", "Asia/Seoul", "Australia/Darwin",
	"Australia/Adelaide", "Australia/Sydney", "Australia/Lord_Howe", "Pacific/Noumea",
	"Pacific/Auckland", "Pacific/Chatham", "Pacific/Tongatapu", "Pacific/Kiritimati",
}

// parseZone returns the zone of an ID, such as Europe/Paris, or of an offset,
// such as +01:00, which has no name.
func parseZone(zone string) (*time.Location, error) {
	zone = strings.TrimSpace(zone)
	if len(zone) == 6 && (zone[0] == '+' || zone[0] == '-') && zone[3] == ':' {
		h, err1 := strconv.Atoi(zone[1:3])
		m, err2 := strconv.Atoi(zone[4:])
		if err1 == nil && err2 == nil {
			offset := h*3600 + m*60
			if zone[0] == '-' {
				offset = -offset
			}
			return time.FixedZone("", offset), nil
		}
	}
	// "" is UTC to time.LoadLocation, and Local the zone of the machine that
	// generates the page.
	if zone != "" && zone != "Local" {
		if loc, err := time.LoadLocation(zone); err == nil {
			return loc, nil
		}
	}
	return nil, fmt.Errorf("%q isn't a zone like Europe/Paris or +01:00", zone)
}

func parseTime(s, zone string) (time.Time, error) {
	loc, err := parseZone(zone)
	if err != nil {
		return time.Time{}, err
	}
	// datetime-local fields write 2026-12-05T15:04.
	s = strings.Replace(strings.TrimSpace(s), "T", " ", 1)
	layouts := []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q isn't a time like 2026-12-05T15:04", s)
}

// CodeLine is a line of Go code with an optional result.
type CodeLine struct{ Code, Result string }

// Code renders lines with their results as trailing comments. It writes the
// HTML itself because templ would put spaces between the parts of a line.
func Code(lines ...CodeLine) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		var b strings.Builder
		b.WriteString(`<pre class="call"><code>`)
		for i, l := range lines {
			if i > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(html.EscapeString(l.Code))
			if l.Result != "" {
				b.WriteString(`<span class="ret"> // `)
				b.WriteString(html.EscapeString(l.Result))
				b.WriteString(`</span>`)
			}
		}
		b.WriteString(`</code></pre>`)
		_, err := io.WriteString(w, b.String())
		return err
	})
}

func call(src, result string) templ.Component {
	return Code(CodeLine{Code: src, Result: result})
}

func quote(s string) string { return strconv.Quote(s) }

// dir returns the value of the HTML dir attribute for t.
func dir(t locale.Tag) string {
	if t.Direction() == locale.RightToLeft {
		return "rtl"
	}
	return "ltr"
}
