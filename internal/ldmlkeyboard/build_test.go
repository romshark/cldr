package ldmlkeyboard

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/test"
)

// testFS returns the imports of CLDR, those in imports and test.xml,
// a keyboard with body.
func testFS(t *testing.T, body string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{"test.xml": {Data: []byte(
		`<keyboard3 locale="und" conformsTo="49"><info name="Test"/>` +
			body + `</keyboard3>`)}}
	names, err := filepath.Glob("../cmd/genkeyboard/keyboards/import/*.xml")
	test.RequireNoErr(t, err)
	for _, name := range names {
		data, err := os.ReadFile(name)
		test.RequireNoErr(t, err)
		fsys["import/"+filepath.Base(name)] = &fstest.MapFile{Data: data}
	}
	for name, data := range imports {
		fsys["import/"+name] = &fstest.MapFile{Data: []byte(data)}
	}
	return fsys
}

// imports holds imports that aren't those of CLDR.
var imports = map[string]string{
	"vars.xml": `<variables><string id="s" value="x"/></variables>`,
	"flicks.xml": `<flicks><flick id="f">
		<flickSegment directions="n" keyId="b"/></flick></flicks>`,
	"layers.xml":   `<layers><layer id="base"><row keys="a"/></layer></layers>`,
	"displays.xml": `<displays><display keyId="a" display="A"/></displays>`,
	"transforms.xml": `<transforms>
		<transformGroup><transform from="a" to="b"/></transformGroup></transforms>`,
	"group.xml":     `<transformGroup><transform from="c" to="d"/></transformGroup>`,
	"badvars.xml":   `<variables><string id="-" value="x"/></variables>`,
	"badkeys.xml":   `<keys><key id="a b"/></keys>`,
	"badflicks.xml": `<flicks><import base="cldr" path="49/missing.xml"/></flicks>`,
	"badxml.xml":    `<keys>`,
}

func build(t *testing.T, body string) (*Keyboard, error) {
	t.Helper()
	return Build(testFS(t, body), "test.xml", slices.Clone)
}

// TestBuild ensures that [Build] resolves keys, gestures, layers and displays.
func TestBuild(t *testing.T) {
	kb, err := build(t, `
	<locales><locale id="fr"/></locales>
	<settings normalization="disabled"/>
	<variables><string id="e" value="\u{e9}"/></variables>
	<displays>
		<display keyId="x" display="X"/>
		<display output="${e}" display="◌́"/>
		<displayOptions baseCharacter="o"/>
	</displays>
	<keys>
		<key id="x" output="x" longPressKeyIds="y z" longPressDefaultKeyId="z"
			multiTapKeyIds="y" flickId="f" width="1.5"/>
		<key id="y" output="${e}"/>
		<key id="z" output="\m{m}" layerId="shift"/>
		<key id="g" gap="true" stretch="true"/>
	</keys>
	<flicks><flick id="f"><flickSegment directions="n e" keyId="y"/></flick></flicks>
	<layers formId="touch" minDeviceWidth="300">
		<layer id="base"><row keys="x g"/></layer>
	</layers>
	<layers formId="us">
		<layer modifiers="none, shift caps"><row keys="x"/></layer>
	</layers>`)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, "test", kb.ID)
	test.RequireDeepEqual(t, []string{"fr"}, kb.locales)
	test.RequireTrue(t, kb.raw)
	test.RequireDeepEqual(t, []key{
		{id: "g", gap: true, stretch: true, width: 100, longPressDefault: -1},
		{
			id: "x", output: []rune("x"), display: "X", width: 150,
			longPress: []int{2, 3}, longPressDefault: 3, multiTap: []int{2},
			flicks: []flick{{directions: []int{0, 2}, key: 2}},
		},
		{
			id: "y", output: []rune{0xe9}, display: "o\u0301", width: 100,
			longPressDefault: -1,
		},
		{
			id: "z", output: []rune{markerBase}, width: 100, layerID: "shift",
			longPressDefault: -1,
		},
	}, kb.keys)
	test.RequireDeepEqual(t, []layer{
		{id: "base", minWidth: 300, rows: [][]int{{1, 0}}},
		{form: 5, modifiers: []int{0, modShift | modCaps}, rows: [][]int{{1}}},
	}, kb.layers)
}

// TestBuildImports ensures that [Build] puts imports before the children
// of their element.
func TestBuildImports(t *testing.T) {
	kb, err := build(t, `
	<variables><import base="cldr" path="49/vars.xml"/></variables>
	<displays><import base="cldr" path="49/displays.xml"/></displays>
	<keys><key id="a" output="${s}" flickId="f"/></keys>
	<flicks><import base="cldr" path="49/flicks.xml"/></flicks>
	<layers formId="touch"><import base="cldr" path="49/layers.xml"/></layers>
	<transforms type="simple">
		<import base="cldr" path="49/transforms.xml"/>
		<transformGroup>
			<import base="cldr" path="49/group.xml"/>
			<transform from="e" to="f"/>
		</transformGroup>
	</transforms>`)
	test.RequireNoErr(t, err)
	test.RequireEqual(t, 2, len(kb.keys))
	test.RequireDeepEqual(t, []rune("x"), kb.keys[0].output)
	test.RequireEqual(t, "A", kb.keys[0].display)
	// b of keys-Latn-implied.xml.
	test.RequireDeepEqual(t, []rune("b"), kb.keys[1].output)
	test.RequireEqual(t, 2, len(kb.transforms[0]))
	var froms []string
	for _, g := range kb.transforms[0] {
		for _, tr := range g.transforms {
			lit, ok := literal(tr.from.prog)
			test.RequireTrue(t, ok)
			froms = append(froms, string(lit))
		}
	}
	test.RequireDeepEqual(t, []string{"a", "c", "e"}, froms)
}

// TestBuildTransforms ensures that [Build] compiles transforms and reorders.
func TestBuildTransforms(t *testing.T) {
	kb, err := build(t, `
	<variables>
		<set id="v" value="a ab"/>
		<set id="w" value="b c"/>
		<uset id="u" value="[a-c]"/>
	</variables>
	<transforms type="simple">
		<transformGroup>
			<transform from="a" to="b"/>
			<transform from="($[v])" to="$[1:w]"/>
			<transform from="(x)y?" to="$1"/>
			<transform from="q"/>
		</transformGroup>
		<transformGroup/>
		<transformGroup>
			<reorder from="[a-c]$[u]x" order="1 2" preBase="1"/>
		</transformGroup>
	</transforms>
	<transforms type="backspace">
		<transformGroup><transform from="\m{m}" to=""/></transformGroup>
	</transforms>`)
	test.RequireNoErr(t, err)
	simple := kb.transforms[0]
	test.RequireEqual(t, 2, len(simple))
	var tos [][]rune
	for _, tr := range simple[0].transforms {
		tos = append(tos, tr.to)
	}
	test.RequireDeepEqual(t, [][]rune{{'b'}, {toMap}, {toGroup + 1}, nil}, tos)
	test.RequireDeepEqual(t, []mapping{{1, 0, 1}}, kb.maps)
	test.RequireDeepEqual(t, [][][]rune{{{'a'}, {'a', 'b'}}, {{'b'}, {'c'}}}, kb.sets)
	test.RequireDeepEqual(t, []reorder{{
		from:    []rune{classBase, classBase, 'x'},
		order:   []int8{1, 2, 2},
		preBase: []bool{true, true, true},
	}}, simple[1].reorders)
	test.RequireDeepEqual(t, []class{{ranges: ranges{'a', 'c'}}}, kb.classes)
	test.RequireEqual(t, 1, len(kb.transforms[1]))
}

// TestBuildErr ensures that [Build] fails on keyboards that it can't build.
func TestBuildErr(t *testing.T) {
	f := func(t *testing.T, body, expect string) {
		t.Helper()
		_, err := build(t, body)
		test.RequireErrContains(t, err, expect)
	}
	key := func(attrs string) string {
		return `<keys><key id="k" ` + attrs + `/><key id="a"/><key id="b"/></keys>
			<layers formId="touch"><layer id="base"><row keys="k"/></layer></layers>`
	}

	_, err := Build(testFS(t, ""), "missing.xml", slices.Clone)
	test.RequireErrContains(t, err, "open missing.xml")
	f(t, "<keys>", "test.xml: XML syntax error")
	f(t, `<info name=""/>`, "test.xml: no info name")
	f(t, `<settings normalization="nfc"/>`, `unknown normalization "nfc"`)

	// Imports.
	f(t, `<variables><import base="cldr" path="50/vars.xml"/></variables>`,
		"import cldr 50/vars.xml isn't one of CLDR 49")
	f(t, `<variables><import base="x" path="49/vars.xml"/></variables>`,
		"import x 49/vars.xml isn't one of CLDR 49")
	f(t, `<variables><import base="cldr" path="49/a/vars.xml"/></variables>`,
		"isn't one of CLDR 49")
	f(t, `<variables><import base="cldr" path="vars.xml"/></variables>`,
		"isn't one of CLDR 49")
	f(t, `<variables><import base="cldr" path="49/missing.xml"/></variables>`,
		"open import/missing.xml")
	f(t, `<variables><import base="cldr" path="49/badxml.xml"/></variables>`,
		"import/badxml.xml: XML syntax error")
	f(t, `<variables><import base="cldr" path="49/badvars.xml"/></variables>`,
		`bad variable id "-"`)
	f(t, `<keys><import base="cldr" path="49/missing.xml"/></keys>`, "missing.xml")
	f(t, `<keys><import base="cldr" path="49/badkeys.xml"/></keys>`, `bad key id "a b"`)
	f(t, `<flicks><import base="cldr" path="49/missing.xml"/></flicks>`, "missing.xml")
	f(t, `<flicks><import base="cldr" path="49/badflicks.xml"/></flicks>`, "missing.xml")
	f(t, `<layers><import base="cldr" path="49/missing.xml"/></layers>`, "missing.xml")
	f(t, `<displays><import base="cldr" path="49/missing.xml"/></displays>`,
		"missing.xml")
	f(t, `<transforms type="simple"><import base="cldr" path="49/missing.xml"/>
		</transforms>`, "missing.xml")
	f(t, `<transforms type="simple"><transformGroup>
		<import base="cldr" path="49/missing.xml"/></transformGroup></transforms>`,
		"missing.xml")

	// Variables.
	f(t, `<variables><string id="a-b" value="x"/></variables>`, `bad variable id "a-b"`)
	f(t, `<variables><string id="s" value="${x}"/></variables>`,
		"variable s: unknown string ${x}")
	f(t, `<variables><set id="s" value=" "/></variables>`, `variable s: empty set " "`)
	f(t, `<variables><set id="s" value="$[x]"/></variables>`, "unknown set $[x]")
	f(t, `<variables><set id="s" value="\u{zz}"/></variables>`, `bad escape \u{zz}`)
	f(t, `<variables><uset id="u" value="[a] b"/></variables>`, `uset u: trailing " b"`)
	f(t, `<variables><uset id="u" value="a"/></variables>`, "doesn't start with [")
	f(t, `<variables><other id="o"/></variables>`, "unknown variable other")

	// Keys and flicks.
	f(t, `<keys><key id="a b"/></keys>`, `bad key id "a b"`)
	f(t, `<keys><key id="k" output="${x}"/></keys>`, "key k: unknown string ${x}")
	f(t, key(`width="0"`), `key k: bad width "0"`)
	f(t, key(`width="101"`), `bad width "101"`)
	f(t, key(`width="1.234"`), `bad width "1.234"`)
	f(t, key(`width="x"`), `bad width "x"`)
	f(t, key(`gap="true" output="x"`), "key k: gap with output")
	f(t, key(`gap="true" layerId="shift"`), "gap with output")
	f(t, key(`longPressKeyIds="a" longPressDefaultKeyId="b"`),
		`long press default "b" isn't a long press key`)
	f(t, key(`multiTapKeyIds="k"`), "multi-tap key of itself")
	f(t, key(`longPressKeyIds="no"`), `layer base: unknown key "no"`)
	f(t, key(`flickId="x"`), `key k: unknown flick "x"`)
	flick := func(dirs string) string {
		return key(`flickId="f"`) + `<flicks><flick id="f">
			<flickSegment directions="` + dirs + `" keyId="a"/></flick></flicks>`
	}
	f(t, flick("up"), `unknown flick direction "up"`)
	f(t, flick(""), "flick without directions")

	// Forms and layers.
	f(t, `<forms><form id="x"/></forms>`, "forms other than the implied ones")
	f(t, `<layers formId="touch"><layer id="base"><row keys="no"/></layer></layers>`,
		`layer base: unknown key "no"`)
	f(t, `<layers formId="xx"><layer id="base"><row keys="a"/></layer></layers>`,
		`unknown form "xx"`)
	f(t, `<layers formId="touch" minDeviceWidth="0"><layer id="base"/></layers>`,
		`bad minDeviceWidth "0"`)
	f(t, `<layers formId="touch" minDeviceWidth="x"><layer id="base"/></layers>`,
		`bad minDeviceWidth "x"`)
	f(t, `<layers formId="touch"><layer/></layers>`, "touch layer without id")
	f(t, `<layers formId="us"><layer modifiers="x"/></layers>`, `unknown modifier "x"`)
	f(t, `<layers formId="us"><layer id="l"/></layers>`,
		"hardware layer l without modifiers")

	// Displays.
	f(t, `<displays><displayOptions baseCharacter="${x}"/></displays>`,
		"unknown string ${x}")
	f(t, `<displays><display keyId="a" display="${x}"/></displays>`,
		`display "${x}": unknown string ${x}`)
	f(t, `<displays><display output="${x}" display="d"/></displays>`,
		`display "d": unknown string ${x}`)
	f(t, `<displays><display display="d"/></displays>`,
		`display "d" needs either output or keyId`)
	f(t, `<displays><display keyId="a" output="a" display="d"/></displays>`,
		`display "d" needs either output or keyId`)

	// Transforms.
	f(t, `<transforms type="x"/>`, `unknown transforms type "x"`)
	f(t, `<transforms type="simple"><transformGroup><transform from="a"/></transformGroup>
		</transforms><transforms type="simple"/>`, "transforms simple twice")
	f(t, `<transforms type="simple"><transformGroup>
		<transform from="a"/><reorder from="a"/></transformGroup></transforms>`,
		"transformGroup with transforms and reorders")
	f(t, `<transforms type="simple"><transformGroup><transform from="a*"/>
		</transformGroup></transforms>`, `pattern "a*" has an unbounded quantifier`)
	f(t, `<transforms type="simple"><transformGroup><transform from="a" to="$1"/>
		</transformGroup></transforms>`,
		`transform from "a": replacement "$1": no group $1`)
	f(t, `<transforms type="simple"><transformGroup><reorder from=""/>
		</transformGroup></transforms>`, `reorder from "": empty from`)
}

// TestParseModifiers ensures that [parseModifiers] returns the bits of each
// modifier set and fails on sets that mix sides or combine none or other.
func TestParseModifiers(t *testing.T) {
	f := func(t *testing.T, s string, expect []int) {
		t.Helper()
		bits, err := parseModifiers(s)
		test.RequireNoErr(t, err)
		test.RequireDeepEqual(t, expect, bits)
	}
	f(t, "none", []int{0})
	f(t, "shift", []int{modShift})
	f(t, "alt", []int{modAlt})
	f(t, "ctrlL altL, altR", []int{modCtrlL | modAltL, modAltR})
	f(t, "other", []int{modOther})

	fErr := func(t *testing.T, s, expect string) {
		t.Helper()
		_, err := parseModifiers(s)
		test.RequireErrContains(t, err, expect)
	}
	fErr(t, "meta", `unknown modifier "meta"`)
	fErr(t, "alt altL", `modifiers "alt altL" mix sides`)
	fErr(t, "shift shift", "mix sides")
	fErr(t, "", `bad modifiers ""`)
	fErr(t, "shift,", `bad modifiers "shift,"`)
	fErr(t, "other shift", `bad modifiers "other shift"`)
	fErr(t, "none shift", `bad modifiers "none shift"`)
}

// TestReorder ensures that [builder.reorder] repeats the last value of each
// list and fails on bad elements, values and combinations.
func TestReorder(t *testing.T) {
	b := newBuilder(nil, "test", slices.Clone)
	b.vars.usets["u"] = ranges{'0', '9'}
	r, err := b.reorder(ModelReorder{
		From: "a [b-c] $[u]", Before: `\u{300}`,
		Tertiary: "0 1", TertiaryBase: "true false",
	})
	test.RequireNoErr(t, err)
	test.RequireDeepEqual(t, reorder{
		from:         []rune{'a', classBase, classBase + 1},
		before:       []rune{0x300},
		tertiary:     []int8{0, 1, 1},
		tertiaryBase: []bool{true, false, false},
	}, r)

	f := func(t *testing.T, m ModelReorder, expect string) {
		t.Helper()
		_, err := b.reorder(m)
		test.RequireErrContains(t, err, expect)
	}
	f(t, ModelReorder{From: " "}, "empty from")
	f(t, ModelReorder{From: "[a"}, "lacks ]")
	f(t, ModelReorder{From: "$[x]"}, "unknown uset $[x]")
	f(t, ModelReorder{From: `\m{m}`}, "marker in a reorder")
	f(t, ModelReorder{From: "${x}"}, "unknown string ${x}")
	f(t, ModelReorder{From: "a", Before: "["}, "lacks ]")
	f(t, ModelReorder{From: "a", Order: "x"}, `bad weight "x"`)
	f(t, ModelReorder{From: "a", Order: "1 2"}, "2 values for 1 elements")
	f(t, ModelReorder{From: "a", Tertiary: "128"}, `bad weight "128"`)
	f(t, ModelReorder{From: "a", TertiaryBase: "x"}, `bad boolean "x"`)
	f(t, ModelReorder{From: "a", PreBase: "yes"}, `bad boolean "yes"`)
	f(t, ModelReorder{From: "a", Order: "1", Tertiary: "1"}, "tertiary with order")
	f(t, ModelReorder{From: "a", Tertiary: "1", TertiaryBase: "1"},
		"tertiary with tertiaryBase")
	f(t, ModelReorder{From: "a", Tertiary: "1", PreBase: "1"}, "tertiary with preBase")
}

// TestEncode ensures that [Encode] starts with the numbers of elements and
// instructions.
func TestEncode(t *testing.T) {
	kb, err := build(t, `<keys><key id="k" output="ab"/></keys>
	<layers formId="touch"><layer id="base"><row keys="k"/></layer></layers>
	<transforms type="simple">
		<transformGroup><transform from="a(b)" to="c"/></transformGroup>
	</transforms>`)
	test.RequireNoErr(t, err)
	data := Encode(kb)
	elems, n := binary.Uvarint(data)
	insts, _ := binary.Uvarint(data[n:])
	// ab and c, and the instructions char a, save 2, char b, save 3 and match.
	test.RequireEqual(t, 3, elems)
	test.RequireEqual(t, 5, insts)
}
