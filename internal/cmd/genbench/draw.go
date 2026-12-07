package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// theme holds the colors of a chart in a theme of GitHub, the categorical palette
// of the data-viz method stepped for the surface of the page, which rings the markers.
type theme struct {
	suffix                     string // Of the file.
	surface                    string
	ink, secondary, grid, axis string
	series                     [3]string
}

var themes = [...]theme{
	{
		suffix: "", surface: "#ffffff",
		ink: "#191919", secondary: "#666666", grid: "#e7e7e7", axis: "#c2c2c2",
		series: [...]string{"#257de0", "#f47230", "#00b894"},
	},
	{
		suffix: "-dark", surface: "#0d1117",
		ink: "#efefef", secondary: "#9c9c9c", grid: "#303030", axis: "#474747",
		series: [...]string{"#338ced", "#e76624", "#00a888"},
	},
}

// The layout in pixels.
const (
	width      = 840
	fontSize   = 13
	rowHeight  = 28
	legendBand = 36 // Above the rows.
	axisBand   = 48 // Below the rows, with the ticks and the axis title.
	gutter     = 16 // Between the labels and the plot.
	margin     = 28 // Right of the plot, for half the last tick.
	markerSize = 12 // The width of the space a marker takes.
	dodgeStep  = 9  // Between markers that would overlap.
	sans       = `-apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif`
	mono       = `ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`
)

// draw returns the SVG chart of t in theme th: a row per row of t with a marker
// per library on a scale of its quantity, the shape and color of the marker telling
// the library, as the legend does.
func draw(t table, th *theme) string {
	labelWidth := 0.0
	for _, r := range t.rows {
		labelWidth = max(labelWidth, textWidth(r.label))
	}
	left, right := math.Ceil(labelWidth)+gutter, float64(width-margin)
	lo, hi := math.Inf(1), math.Inf(-1)
	var libraries []int // Those with values, as the others take no place in the legend.
	for i := range t.libraries {
		for _, r := range t.rows {
			if v := r.values[i]; !math.IsNaN(v) {
				lo, hi = min(lo, v), max(hi, v)
				if !slices.Contains(libraries, i) {
					libraries = append(libraries, i)
				}
			}
		}
	}
	s := newScale(lo, hi, t.quantity)
	x := func(v float64) float64 { return left + s.at(v)*(right-left) }
	bottom := float64(legendBand + rowHeight*len(t.rows))
	height := int(bottom) + axisBand

	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d"`, width, height)
	w(` viewBox="0 0 %d %d"`, width, height)
	w(` role="img" aria-labelledby="title desc" font-family='%s' font-size="%d">`+"\n",
		sans, fontSize)
	var names []string
	for _, i := range libraries {
		names = append(names, t.libraries[i])
	}
	w("<title id=\"title\">%s of %s</title>\n",
		t.quantity.what, escape(strings.Join(names, ", ")))
	w("<desc id=\"desc\">A marker per library and row. %s.</desc>\n", s.title)

	// The legend, over the plot as far as it fits.
	legendWidth := -24.0
	for _, i := range libraries {
		legendWidth += 16 + textWidth(t.libraries[i]) + 24
	}
	lx := min(left, right-legendWidth)
	for _, i := range libraries {
		w("%s\n", marker(i, lx+6, legendBand/2, th))
		w(`<text x="%.1f" y="%d" dy="0.35em" fill="%s">%s</text>`+"\n",
			lx+16, legendBand/2, th.ink, escape(t.libraries[i]))
		lx += 16 + textWidth(t.libraries[i]) + 24
	}

	// The grid and the axis.
	for k, v := range s.ticks {
		gx := x(v)
		w(`<line x1="%.1f" y1="%d" x2="%.1f" y2="%.1f" stroke="%s"/>`+"\n",
			gx, legendBand, gx, bottom, th.grid)
		w(`<text x="%.1f" y="%.1f" text-anchor="middle" fill="%s">%s</text>`+"\n",
			gx, bottom+18, th.secondary, s.labels[k])
	}
	w(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`+"\n",
		left, bottom, right, bottom, th.axis)
	w(`<text x="%.1f" y="%.1f" text-anchor="end" fill="%s">%s</text>`+"\n",
		right, bottom+38, th.secondary, s.title)

	// The rows, their markers joined by a hairline.
	for i, r := range t.rows {
		y := float64(legendBand) + rowHeight*(float64(i)+0.5)
		w(`<text x="%.1f" y="%.1f" dy="0.35em" text-anchor="end" fill="%s">`,
			left-gutter, y, th.ink)
		w("%s</text>\n", label(r.label))
		first, last := math.Inf(1), math.Inf(-1)
		for _, v := range r.values {
			if !math.IsNaN(v) {
				first, last = min(first, x(v)), max(last, x(v))
			}
		}
		if first < last {
			w(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`+"\n",
				first, y, last, y, th.axis)
		}
		xs := make([]float64, len(r.values))
		for j, v := range r.values {
			xs[j] = x(v)
		}
		for j, dy := range dodge(xs) {
			if !math.IsNaN(xs[j]) {
				w("%s\n", marker(j, xs[j], y+dy, th))
			}
		}
	}
	w("</svg>\n")
	return b.String()
}

// dodge returns the vertical offset of each marker at xs, NaN for none,
// that keeps markers apart where they would overlap: those that overlap
// another spread over the row in the order of their libraries.
func dodge(xs []float64) []float64 {
	var overlapping []int
	for i, a := range xs {
		for j, b := range xs {
			if i != j && math.Abs(a-b) < markerSize {
				overlapping = append(overlapping, i)
				break
			}
		}
	}
	dys := make([]float64, len(xs))
	for k, i := range overlapping {
		dys[i] = (float64(k) - float64(len(overlapping)-1)/2) * dodgeStep
	}
	return dys
}

// marker returns the marker of library i at x, y: a square, a diamond or a circle,
// 10 pixels wide, ringed by the surface where markers overlap.
func marker(i int, x, y float64, th *theme) string {
	style := fmt.Sprintf(`fill="%s" stroke="%s" stroke-width="4" paint-order="stroke"`,
		th.series[i], th.surface)
	switch i {
	case 0:
		return fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="9" height="9" rx="1.5" %s/>`,
			x-4.5, y-4.5, style)
	case 1:
		return fmt.Sprintf(`<path d="M%.1f %.1fl6 6-6 6-6-6z" %s/>`, x, y-6, style)
	}
	return fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="5" %s/>`, x, y, style)
}

// scale places values on the axis of a chart.
type scale struct {
	at     func(v float64) float64 // From 0 at the left to 1 at the right.
	ticks  []float64
	labels []string // Of the ticks.
	title  string   // Of the axis.
}

// newScale returns the scale of q from lo to hi: linear from zero, with 3 to 6
// steps of 1, 2 or 5 times a power of ten, or log, with a tick per decade,
// where the values span more than a hundredfold.
func newScale(lo, hi float64, q *quantity) scale {
	var s scale
	if hi > 100*lo {
		lo, hi = math.Floor(math.Log10(lo)), math.Ceil(math.Log10(hi))
		s.at = func(v float64) float64 { return (math.Log10(v) - lo) / (hi - lo) }
		for d := lo; d <= hi; d++ {
			v := math.Pow(10, d)
			u := unitOf(q.units, v)
			s.ticks = append(s.ticks, v)
			s.labels = append(s.labels, fmt.Sprintf("%g %s", v/u.length, u.name))
		}
		s.title = fmt.Sprintf("%s, log scale: %s", q.what, q.better)
		return s
	}
	step := math.Pow(10, math.Floor(math.Log10(hi))-1)
	for m := 0; math.Ceil(hi/step) > 6; m++ {
		step *= [...]float64{2, 2.5, 2}[m%3] // From 1 to 2, 5 and 10.
	}
	n := math.Ceil(hi / step)
	s.at = func(v float64) float64 { return v / (n * step) }
	u := unitOf(q.units, step)
	for k := range int(n) + 1 {
		v := float64(k) * step
		s.ticks = append(s.ticks, v)
		s.labels = append(s.labels, fmt.Sprintf("%.4g", v/u.length))
	}
	s.title = fmt.Sprintf("%s in %s: %s", q.what, u.name, q.better)
	return s
}

// label returns the label s of a row as SVG text, with its code spans,
// such as `en-US`, in a monospace font.
func label(s string) string {
	var b strings.Builder
	for i, part := range strings.Split(s, "`") {
		if i%2 == 1 {
			fmt.Fprintf(&b, `<tspan font-family='%s'>%s</tspan>`, mono, escape(part))
		} else {
			b.WriteString(escape(part))
		}
	}
	return b.String()
}

// textWidth estimates the width in pixels of the label s in the font size,
// generously, as the chart can't measure it: 0.6 em a character of code spans,
// such as `en-US`, 0.55 em one of other text, and 1 em a wide character.
func textWidth(s string) float64 {
	width := 0.0
	for i, part := range strings.Split(s, "`") {
		for _, r := range part {
			switch {
			case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana,
				unicode.Hangul):
				width += fontSize
			case i%2 == 1:
				width += 0.6 * fontSize
			default:
				width += 0.55 * fontSize
			}
		}
	}
	return width
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func escape(s string) string { return escaper.Replace(s) }
