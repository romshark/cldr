// Command site generates the GitHub Pages site of github.com/romshark/cldr.
// The page ships prerendered demo results, which the packages, compiled to
// WebAssembly, keep up to date once they load.
//
//	go generate
//	go run . -o dst
//	go run . -http localhost:8080
//
// git ignores the code that go generate writes with templ, so run it after
// cloning and after editing a .templ file.
//
// The page loads a bundle of only the [morpheus] components it uses, built at
// the version in go.mod.
//
// [morpheus]: https://github.com/romshark/morpheus
package main

//go:generate go tool templ generate

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/romshark/morpheus/neo"

	"github.com/romshark/cldr/site/page"
)

//go:embed static
var static embed.FS

// components are the morpheus components that the page uses.
var components = []string{
	"button", "buttongroup", "clipcopy", "datalist", "icon", "scroller",
	"select", "tabs", "textarea", "textinput",
}

func main() {
	out := flag.String("o", "dst", "write the site to this directory")
	addr := flag.String("http", "", "serve the site at this address after generating it")
	flag.Parse()
	if err := generate(*out, true); err != nil {
		log.Fatal(err)
	}
	if *addr != "" {
		log.Printf("serving %s at http://%s", *out, *addr)
		log.Fatal(http.ListenAndServe(*addr, http.FileServer(http.Dir(*out))))
	}
}

// generate writes the site to dir, with the WebAssembly module if withWASM.
func generate(dir string, withWASM bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := goList("-m", "-f", "{{.Dir}}", "github.com/romshark/cldr")
	if err != nil {
		return err
	}
	changelog, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return err
	}
	release, ok := latestRelease(string(changelog))
	if !ok {
		return errors.New("CHANGELOG.md has no release")
	}
	// [neo.Icon] inlines these SVGs. The page fetches them again unless the
	// base matches --neo-icon-base in site.css.
	icons, err := fs.Sub(static, "static/icons")
	if err != nil {
		return err
	}
	neo.SetIconFS(icons)
	neo.SetIconBase("icons")
	var b bytes.Buffer
	err = page.Page(page.Data{Version: release}).Render(context.Background(), &b)
	if err != nil {
		return fmt.Errorf("rendering the page: %w", err)
	}
	err = os.WriteFile(filepath.Join(dir, "index.html"), b.Bytes(), 0o644)
	if err != nil {
		return err
	}

	err = fs.WalkDir(static, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := static.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, strings.TrimPrefix(path, "static/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
	if err != nil {
		return err
	}

	charts, err := filepath.Glob(filepath.Join(root, "bench", "charts", "*.svg"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "charts"), 0o755); err != nil {
		return err
	}
	for _, src := range charts {
		dst := filepath.Join(dir, "charts", filepath.Base(src))
		if err := copyFile(dst, src); err != nil {
			return err
		}
	}

	_, err = goCmd("tool", "morpheus", "bundle",
		"-components", strings.Join(components, ","), "-themes", "none", "-o", dir)
	if err != nil {
		return err
	}
	// The selects, steppers, scrub handles, chips and nav arrows of morpheus
	// load these from --neo-icon-base.
	mdir, err := goList("-m", "-f", "{{.Dir}}", "github.com/romshark/morpheus")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "icons"), 0o755); err != nil {
		return err
	}
	for _, name := range []string{
		"chevrons-up-down", "chevron-left", "chevron-right", "plus", "minus", "x",
	} {
		icon := "icons/" + name + ".svg"
		src := filepath.Join(mdir, "internal/site/static", icon)
		if err := copyFile(filepath.Join(dir, icon), src); err != nil {
			return err
		}
	}

	if !withWASM {
		return nil
	}
	goroot, err := goCmd("env", "GOROOT")
	if err != nil {
		return err
	}
	err = copyFile(
		filepath.Join(dir, "wasm_exec.js"),
		filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return err
	}
	return buildWASM(filepath.Join(dir, "cldr.wasm.gz"))
}

// buildWASM writes package wasm to dst, gzipped. GitHub Pages serves the file
// as is and the page inflates it, which cuts 17 MB to 6 MB on the wire.
func buildWASM(dst string) error {
	tmp, err := os.MkdirTemp("", "cldr-site-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	bin := filepath.Join(tmp, "cldr.wasm")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin,
		"github.com/romshark/cldr/site/wasm")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building the WebAssembly module: %w", err)
	}
	wasm, err := os.ReadFile(bin)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	zw, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write(wasm); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(dst, b.Bytes(), 0o644)
}

// latestRelease returns the tag of the first release in changelog, which
// lists the newest first.
func latestRelease(changelog string) (tag string, ok bool) {
	for line := range strings.Lines(changelog) {
		rest, ok := strings.CutPrefix(line, "## [")
		if !ok {
			continue
		}
		version, _, ok := strings.Cut(rest, "]")
		if ok && version != "Unreleased" {
			return "v" + version, true
		}
	}
	return "", false
}

func copyFile(dst, src string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func goList(args ...string) (string, error) {
	return goCmd(append([]string{"list"}, args...)...)
}

func goCmd(args ...string) (string, error) {
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		cmd := "go " + strings.Join(args, " ")
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", fmt.Errorf("%s: %w: %s", cmd, err, ee.Stderr)
		}
		return "", fmt.Errorf("%s: %w", cmd, err)
	}
	return strings.TrimSpace(string(out)), nil
}
