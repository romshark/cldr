# site

The GitHub Pages site of cldr. To build it into `dst` and serve it:

```sh
go generate
go run . -http localhost:8080
```

git ignores the code that `go generate` writes with templ, so run it after
cloning and after editing a `.templ` file.

## Dev mode

[templier](https://github.com/romshark/templier) rebuilds the site and reloads
the page after every change. It runs the [templ](https://templ.guide) of go.mod.

```sh
go install github.com/romshark/templier@latest
```

Then run this here and open http://localhost:8080:

```sh
TEMPL_DEV_MODE_WATCH_ROOT=$PWD templier
```

In templ's dev mode, which templier turns on, templates read their text from
files that templ writes only for this module. `TEMPL_DEV_MODE_WATCH_ROOT`
limits dev mode to this module, so the templates of morpheus keep working.

An edit to the text of a demo reloads the page twice, first with the old
WebAssembly module.
