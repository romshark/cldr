package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	changelog, err := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	test.RequireNoErr(t, err)
	release, ok := latestRelease(string(changelog))
	test.RequireTrue(t, ok)
	for _, s := range []string{
		"<code>go get github.com/romshark/cldr@" + release + "</code>",
		"/releases/tag/" + release + `">` + release + "</a>",
		`class="lucide lucide-ruler"`,
	} {
		test.RequireTrue(t, strings.Contains(html, s), s)
	}
	for _, f := range []string{
		"site.css", "site.js", "morpheus.min.css", "morpheus.min.js",
		"charts/summary.svg", "charts/summary-dark.svg",
		"icons/chevrons-up-down.svg", "icons/chevron-left.svg",
		"icons/chevron-right.svg", "icons/plus.svg", "icons/minus.svg",
		"icons/x.svg", "icons/ruler.svg",
	} {
		_, err := os.Stat(filepath.Join(dir, f))
		test.RequireNoErr(t, err, f)
	}
}

// TestIDs ensures that no two elements of the page share an id, which would
// hide a datalist from the fields that list it.
func TestIDs(t *testing.T) {
	dir := t.TempDir()
	test.RequireNoErr(t, generate(dir, false))
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	test.RequireNoErr(t, err)
	id := regexp.MustCompile(`\sid="([^"]+)"`)
	seen := map[string]bool{}
	for _, m := range id.FindAllStringSubmatch(string(b), -1) {
		test.RequireFalse(t, seen[m[1]], m[1])
		seen[m[1]] = true
	}
}

// TestComponents ensures that the morpheus bundle has the elements of the
// page and no component that the page doesn't use.
func TestComponents(t *testing.T) {
	dir := t.TempDir()
	test.RequireNoErr(t, generate(dir, false))
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	test.RequireNoErr(t, err)
	tag := regexp.MustCompile(`<(neo-[a-z-]+)`)
	used := map[string]bool{}
	for _, m := range tag.FindAllStringSubmatch(string(b), -1) {
		used[m[1]] = true
	}

	out, err := goCmd("tool", "morpheus", "components", "-json")
	test.RequireNoErr(t, err)
	var all struct {
		Components []struct {
			Name     string   `json:"name"`
			Includes []string `json:"includes"`
		} `json:"components"`
	}
	test.RequireNoErr(t, json.Unmarshal([]byte(out), &all))
	bundled := map[string]bool{}
	for _, c := range all.Components {
		if !slices.Contains(components, c.Name) {
			continue
		}
		test.RequireTrue(t, used["neo-"+c.Name], "unused: "+c.Name)
		bundled["neo-"+c.Name] = true
		for _, s := range c.Includes {
			bundled["neo-"+s] = true
		}
	}
	for name := range used {
		test.RequireTrue(t, bundled[name], "not bundled: "+name)
	}
}

// TestLatestRelease ensures that latestRelease skips Unreleased and picks
// the newest release.
func TestLatestRelease(t *testing.T) {
	for _, tc := range []struct {
		name, changelog, tag string
		ok                   bool
	}{
		{"none", "# Changelog\n\n## [Unreleased]\n\n- Add x.\n", "", false},
		{
			"several",
			"## [Unreleased]\n\n## [0.2.0-rc.1] - 2027-01-02\n\n" +
				"## [0.1.0] - 2026-12-07\n",
			"v0.2.0-rc.1", true,
		},
	} {
		tag, ok := latestRelease(tc.changelog)
		test.RequireEqual(t, tc.tag, tag, tc.name)
		test.RequireEqual(t, tc.ok, ok, tc.name)
	}
}
