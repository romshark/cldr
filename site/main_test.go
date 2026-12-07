package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/site/demo"
)

// TestGenerate ensures that the site has a section per demo and the files it loads.
func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	test.RequireNoErr(t, generate(dir, false))
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	test.RequireNoErr(t, err)
	html := string(b)
	for _, d := range demo.All() {
		test.RequireTrue(t, strings.Contains(html, `data-demo="`+d.ID+`"`), d.ID)
	}
	version, err := goList("-m", "-f", "{{.Version}}", "github.com/romshark/morpheus")
	test.RequireNoErr(t, err)
	test.RequireTrue(t, strings.Contains(html, "/morpheus@"+version+"/min/bundle.js"))
	for _, f := range []string{
		"site.css", "site.js", "charts/summary.svg", "charts/summary-dark.svg",
		"icons/chevrons-up-down.svg", "icons/chevron-down.svg",
	} {
		_, err := os.Stat(filepath.Join(dir, f))
		test.RequireNoErr(t, err, f)
	}
}
