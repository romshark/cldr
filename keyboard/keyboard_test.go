package keyboard

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// keyboardTest holds a test file of CLDR, which the [test data format]
// describes.
//
// [test data format]: https://github.com/unicode-org/cldr/blob/main/keyboards/test/README.md
type keyboardTest struct {
	Info struct {
		Keyboard string `xml:"keyboard,attr"`
	} `xml:"info"`
	Tests []struct {
		Tests []struct {
			Name  string `xml:"name,attr"`
			Steps []struct {
				XMLName   xml.Name
				To        string `xml:"to,attr"`
				Key       string `xml:"key,attr"`
				Flick     string `xml:"flick,attr"`
				LongPress string `xml:"longPress,attr"`
				TapCount  string `xml:"tapCount,attr"`
				Result    string `xml:"result,attr"`
			} `xml:",any"`
		} `xml:"test"`
	} `xml:"tests"`
}

// unescape replaces the escapes \u{…} in s.
func unescape(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	for {
		i := strings.Index(s, `\u{`)
		if i < 0 {
			return b.String() + s
		}
		b.WriteString(s[:i])
		end := strings.IndexByte(s[i:], '}')
		for f := range strings.FieldsSeq(s[i+3 : i+end]) {
			c, err := strconv.ParseUint(f, 16, 32)
			if err != nil {
				t.Fatalf("bad escape in %q", s)
			}
			b.WriteRune(rune(c))
		}
		s = s[i+end+1:]
	}
}

// TestCLDR ensures that the keyboards pass the tests of CLDR.
func TestCLDR(t *testing.T) {
	files, err := filepath.Glob("testdata/*-test.xml")
	test.RequireNoErr(t, err)
	test.RequireTrue(t, len(files) > 0)
	for _, file := range files {
		data, err := os.ReadFile(file)
		test.RequireNoErr(t, err)
		var kt keyboardTest
		test.RequireNoErr(t, xml.Unmarshal(data, &kt))
		id := strings.TrimSuffix(kt.Info.Keyboard, ".xml")
		kb, ok := New(locale.MustParse(id))
		test.RequireTrue(t, ok, "no keyboard %s", id)
		for _, suite := range kt.Tests {
			for _, tc := range suite.Tests {
				t.Run(id+"/"+tc.Name, func(t *testing.T) {
					in := kb.NewInput("")
					for _, s := range tc.Steps {
						switch s.XMLName.Local {
						case "startContext":
							in = kb.NewInput(unescape(t, s.To))
						case "emit":
							in.Emit(unescape(t, s.To))
						case "backspace":
							in.Backspace()
						case "keystroke":
							var ok bool
							switch {
							case s.Flick != "":
								var path []Direction
								for d := range strings.FieldsSeq(s.Flick) {
									path = append(path, direction(t, d))
								}
								ok = in.Flick(s.Key, path...)
							case s.LongPress != "":
								n, err := strconv.Atoi(s.LongPress)
								test.RequireNoErr(t, err)
								ok = in.LongPress(s.Key, n)
							case s.TapCount != "":
								n, err := strconv.Atoi(s.TapCount)
								test.RequireNoErr(t, err)
								ok = in.MultiTap(s.Key, n)
							default:
								ok = in.Press(s.Key)
							}
							test.RequireTrue(t, ok, "no key %s", s.Key)
						case "check":
							want := kb.NewInput(unescape(t, s.Result)).String()
							test.RequireEqual(t, want, in.String())
						default:
							t.Fatalf("unknown step %s", s.XMLName.Local)
						}
					}
				})
			}
		}
	}
}

func direction(t *testing.T, name string) Direction {
	t.Helper()
	for d := North; d <= NorthWest; d++ {
		if d.String() == name {
			return d
		}
	}
	t.Fatalf("unknown direction %q", name)
	return 0
}

// TestIDs ensures that IDs lists the keyboards of CLDR, which New finds.
func TestIDs(t *testing.T) {
	ids := IDs()
	test.RequireEqual(t, 13, len(ids))
	test.RequireEqual(t, "bn", ids[0].String())
	for _, id := range ids {
		kb, ok := New(id)
		test.RequireTrue(t, ok, "no keyboard %s", id)
		test.RequireEqual(t, id, kb.ID())
		test.RequireTrue(t, kb.Info().Name != "", "%s has no name", id)
		again, _ := New(id)
		test.RequireTrue(t, kb == again, "%s decoded twice", id)
	}
	_, ok := New(locale.MustParse("fr-t-k0-azerty"))
	test.RequireFalse(t, ok)
}

// TestInfo ensures that keyboards describe themselves.
func TestInfo(t *testing.T) {
	kb, _ := New(locale.MustParse("pcm"))
	test.RequireEqual(t, Info{Name: "Naijíriá Píjin"}, kb.Info())
	kb, _ = New(locale.MustParse("fr"))
	test.RequireEqual(t, "Team Keyboard", kb.Info().Author)
	test.RequireEqual(t, "AZERTY", kb.Info().Layout)
	test.RequireEqual(t, "FR", kb.Info().Indicator)
	test.RequireEqual(t, 0, len(kb.Locales()))
	kb, _ = New(locale.MustParse("sa-Deva-t-k0-qwerty"))
	test.RequireEqual(t, "सं", kb.Info().Indicator)
	kb, _ = New(locale.MustParse("mt"))
	test.RequireEqual(t, "Malta Standards Authority", kb.Info().Attribution)
	kb, _ = New(locale.MustParse("bn"))
	test.RequireDeepEqual(t,
		[]locale.Tag{locale.MustParse("as"), locale.MustParse("syl")},
		kb.Locales())
}

// TestKey ensures that keys hold their outputs, displays and gestures.
func TestKey(t *testing.T) {
	kb, _ := New(locale.MustParse("fr-t-k0-test"))
	a, ok := kb.Key("a")
	test.RequireTrue(t, ok)
	test.RequireDeepEqual(t, Key{
		ID:      "a",
		Output:  "a",
		Display: "a",
		Width:   1,
		LongPress: []string{
			"a-grave", "a-caret", "a-acute", "a-umlaut", "a-tilde", "a-ring", "a-caron",
		},
		LongPressDefault: "a-caret",
		Flicks: []Flick{
			{[]Direction{NorthWest}, "a-grave"},
			{[]Direction{NorthWest, SouthEast}, "a-acute"},
			{[]Direction{East}, "a-caron"},
		},
	}, a)
	sym, _ := kb.Key("symbol")
	test.RequireEqual(t, "@", sym.Display)
	test.RequireEqual(t, "symbol", sym.LayerID)
	two, _ := kb.Key("super-2")
	test.RequireDeepEqual(t, []string{"sub-2", "2"}, two.MultiTap)
	extra, _ := kb.Key("extra")
	test.RequireTrue(t, extra.Gap)
	space, _ := kb.Key("space")
	test.RequireTrue(t, space.Stretch)
	test.RequireEqual(t, " ", space.Output)
	_, ok = kb.Key("nonexistent")
	test.RequireFalse(t, ok)

	kb, _ = New(locale.MustParse("fr"))
	caret, _ := kb.Key("mark-caret")
	test.RequireEqual(t, "", caret.Output)
	test.RequireEqual(t, "^", caret.Display)
	euro, _ := kb.Key("mark-euro")
	test.RequireEqual(t, "Eu", euro.Display)

	test.RequireEqual(t, "nw", NorthWest.String())
	test.RequireEqual(t, "unknown", Direction(8).String())
	test.RequireEqual(t, "abnt2", ABNT2.String())
	test.RequireEqual(t, "unknown", Form(6).String())
}

// TestDisplays ensures that displays apply by key ID, then by output,
// with the base character in place of U+25CC.
func TestDisplays(t *testing.T) {
	kb := compile(t, `<displays>
		<display output="\u{0301}" display="\u{25CC}\u{0301}"/>
		<display output="\m{m}" display="M"/>
		<display keyId="both" display="ID"/>
		<displayOptions baseCharacter="x"/>
	</displays>
	<keys>
		<key id="acute" output="\u{301}"/>
		<key id="m" output="\m{m}"/>
		<key id="both" output="\m{m}"/>
		<key id="wide" output="w" width="1.5"/>
	</keys>
	<layers formId="touch">
		<layer id="base"><row keys="acute m both wide"/></layer>
	</layers>`)
	for id, want := range map[string]string{
		"acute": "x́", "m": "M", "both": "ID", "wide": "w",
	} {
		k, ok := kb.Key(id)
		test.RequireTrue(t, ok)
		test.RequireEqual(t, want, k.Display)
	}
	wide, _ := kb.Key("wide")
	test.RequireEqual(t, 1.5, wide.Width)
}

// TestLayers ensures that layers hold their rows of keys.
func TestLayers(t *testing.T) {
	kb, _ := New(locale.MustParse("fr-t-k0-test"))
	layers := kb.Layers()
	test.RequireEqual(t, 6, len(layers))
	test.RequireEqual(t, ISO, layers[0].Form)
	test.RequireDeepEqual(t, []Modifiers{0}, layers[0].Modifiers)
	test.RequireDeepEqual(t, []Modifiers{Shift}, layers[1].Modifiers)
	base := layers[2]
	test.RequireEqual(t, "base", base.ID)
	test.RequireEqual(t, Touch, base.Form)
	test.RequireEqual(t, 150, base.MinDeviceWidth)
	test.RequireEqual(t, 4, len(base.Rows))
	test.RequireEqual(t, "shift", base.Rows[2][0].LayerID)
	test.RequireEqual(t, "space", base.Rows[3][2].ID)
}

// TestKeyAt ensures that scan codes and modifiers select the keys of
// hardware layouts, as layers match modifiers exactly.
func TestKeyAt(t *testing.T) {
	for _, tc := range []struct {
		id   string
		form Form
		code byte
		mods Modifiers
		want string // "" for none
	}{
		{"fr", ISO, 0x10, 0, "a"},
		{"fr", ISO, 0x10, Shift, "A"},
		{"fr", ISO, 0x10, CtrlL | AltL, "ae"},
		{"fr", ISO, 0x10, CtrlR | AltR, "ae"},
		{"fr", ISO, 0x10, Ctrl | Alt, "ae"},
		{"fr", ISO, 0x10, CtrlL | AltL | Shift, "Ae"},
		{"fr", ISO, 0x10, Caps, ""},
		{"fr", ISO, 0x10, AltR, ""},
		{"fr", US, 0x10, 0, ""},
		{"fr", ISO, 0x56, 0, "open-angle"},
		{"fr", ISO, 0x39, 0, "space"},
		{"fr", ISO, 0x01, 0, ""},
		{"fr", ISO, 0, 0, ""},
		{"fr", Touch, 0x10, 0, ""},
		{"mt", ISO, 0x12, AltR, "e-grave"},
		{"mt", ISO, 0x12, AltR | Shift, "E-grave"},
		{"mt", ISO, 0x12, AltL, ""},
		{"mt", ISO, 0x03, AltR, ""}, // A gap.
		{"pt-t-k0-abnt2", ABNT2, 0x73, 0, "slash"},
		{"ja-Latn", JIS, 0x2b, 0, "close-square"},
		{"pcm", ISO, 0x10, Caps, "Q"},
	} {
		kb, _ := New(locale.MustParse(tc.id))
		k, ok := kb.KeyAt(tc.form, tc.code, tc.mods)
		test.RequireEqual(t, tc.want != "", ok, "%s %#x %d", tc.id, tc.code, tc.mods)
		test.RequireEqual(t, tc.want, k.ID)
	}
}

// TestLayerOther ensures that the layer of other matches the modifiers
// that no other layer matches.
func TestLayerOther(t *testing.T) {
	kb := compile(t, `<layers formId="us">
		<layer modifiers="none"><row keys="a"/></layer>
		<layer modifiers="shift, caps"><row keys="A"/></layer>
		<layer modifiers="other"><row keys="b"/></layer>
	</layers>`)
	for mods, want := range map[Modifiers]string{
		0: "a", Shift: "A", Caps: "A", Shift | Caps: "b", CtrlL: "b",
	} {
		l, ok := kb.Layer(US, mods)
		test.RequireTrue(t, ok)
		test.RequireEqual(t, want, l.Rows[0][0].ID)
	}
	_, ok := kb.Layer(ISO, 0)
	test.RequireFalse(t, ok)
}
