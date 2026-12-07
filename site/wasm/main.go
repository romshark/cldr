//go:build js && wasm

// Command wasm defines the JavaScript function cldrRender(id, state),
// which is [demo.RenderJSON] returning HTML, and then calls cldrReady.
package main

import (
	"fmt"
	"strings"
	"syscall/js"

	"github.com/romshark/cldr/site/demo"
)

func render(_ js.Value, args []js.Value) (result any) {
	// A panic would end the program and every later call.
	defer func() {
		if r := recover(); r != nil {
			result = errorHTML(fmt.Sprint(r))
		}
	}()
	if len(args) != 2 {
		return errorHTML("cldrRender takes an id and a state")
	}
	var b strings.Builder
	if err := demo.RenderJSON(&b, args[0].String(), args[1].String()); err != nil {
		return errorHTML(err.Error())
	}
	return b.String()
}

func errorHTML(msg string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return `<p class="err">` + r.Replace(msg) + `</p>`
}

func main() {
	js.Global().Set("cldrRender", js.FuncOf(render))
	if ready := js.Global().Get("cldrReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}
