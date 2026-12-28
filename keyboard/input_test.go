package keyboard

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/romshark/cldr/internal/ldmlkeyboard"
	"github.com/romshark/cldr/internal/phash"
	"github.com/romshark/cldr/internal/test"
	"github.com/romshark/cldr/locale"
)

// compile builds a keyboard whose keyboard3 element holds body.
func compile(t *testing.T, body string) *Keyboard {
	t.Helper()
	kb, err := build(body)
	test.RequireNoErr(t, err)
	return kb
}

func build(body string) (*Keyboard, error) {
	fsys := fstest.MapFS{"test.xml": {Data: []byte(
		`<keyboard3 locale="und" conformsTo="49"><info name="Test"/>` +
			body + `</keyboard3>`)}}
	imports, err := filepath.Glob("../internal/cmd/genkeyboard/keyboards/import/*.xml")
	if err != nil {
		return nil, err
	}
	for _, name := range imports {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		fsys["import/"+filepath.Base(name)] = &fstest.MapFile{Data: data}
	}
	kb, err := ldmlkeyboard.Build(fsys, "test.xml", func(e []rune) []rune {
		var n normalizer
		return n.normalize(slices.Clone(e), 0)
	})
	if err != nil {
		return nil, err
	}
	return decode(locale.Root, string(ldmlkeyboard.Encode(kb))), nil
}

// run applies steps to in: < backspaces, =s emits s, id/n/se flicks the key id,
// id@1 long-presses it, id*2 taps it twice, and others press the key of that ID.
func run(t *testing.T, in *Input, steps ...string) {
	t.Helper()
	for _, s := range steps {
		ok := true
		switch {
		case s == "<":
			in.Backspace()
		case strings.HasPrefix(s, "="):
			in.Emit(s[1:])
		case strings.Contains(s, "/"):
			f := strings.Split(s, "/")
			var path []Direction
			for _, d := range f[1:] {
				path = append(path, direction(t, d))
			}
			ok = in.Flick(f[0], path...)
		case strings.Contains(s, "@"):
			id, n, _ := strings.Cut(s, "@")
			i, err := strconv.Atoi(n)
			test.RequireNoErr(t, err)
			ok = in.LongPress(id, i)
		case strings.Contains(s, "*") && len(s) > 1:
			id, n, _ := strings.Cut(s, "*")
			i, err := strconv.Atoi(n)
			test.RequireNoErr(t, err)
			ok = in.MultiTap(id, i)
		default:
			ok = in.Press(s)
		}
		test.RequireTrue(t, ok, "step %s failed", s)
	}
}

// TestInput ensures that keystrokes on the keyboards of CLDR edit text
// as their transforms and reorders tell.
func TestInput(t *testing.T) {
	for _, tc := range []struct {
		id, context string
		steps       []string
		want        string
	}{
		{"fr", "", []string{"mark-caret", "e"}, "ê"},
		{"fr", "", []string{"mark-caret", "E"}, "Ê"},
		{"fr", "", []string{"mark-currency", "e"}, "₠"},
		{"fr", "", []string{"mark-greek", "mark-greek"}, "µ"},
		{"fr", "", []string{"mark-greek", "b"}, "β"},
		{"fr", "", []string{"mark-euro", "mark-euro"}, ""},
		{"fr", "", []string{"mark-caret", "space"}, " "},
		{"fr", "", []string{"mark-breve", "2"}, "²"},
		{"fr", "", []string{"mark-dotabove", "i"}, "ı"},
		{"fr", "", []string{"mark-ogonek", "a"}, "ą"},
		{"fr", "xy", []string{"mark-caret", "<"}, "x"},
		{"fr", "", []string{"e-acute", "<"}, "e"},
		{"fr", "", []string{"mark-acute", "e", "<"}, "e"},
		{"pcm", "", []string{"e", "apos", "apos"}, "ẹ"},
		{"pcm", "", []string{"e", "apos", "apos", "<"}, "e"},
		{"pcm", "", []string{"e", "grave"}, "è"},
		{"pcm", "è", []string{"apos", "apos"}, "ẹ̀"},
		{"pcm", "", []string{"e", "apos", "apos", "grave"}, "ẹ̀"},
		{"sa-Deva-t-k0-qwerty", "", []string{"k", "a"}, "क"},
		{"sa-Deva-t-k0-qwerty", "", []string{"k", "a", "a"}, "का"},
		{"sa-Deva-t-k0-qwerty", "", []string{"k", "h", "a"}, "ख"},
		{"sa-Deva-t-k0-qwerty", "", []string{"k", "i"}, "कि"},
		{"sa-Deva-t-k0-qwerty", "", []string{"pipe", "pipe"}, "॥"},
		{"bn", "", []string{"ka", "e", "nukta"}, "ক়ে"},
		{"bn", "", []string{"ka", "hasant", "ka"}, "ক্ক"},
		{"bn", "", []string{"more", "ḍa"}, "ড়"},
		{"bn", "", []string{"more", "vis-hasant"}, "\u09cd\u200c"},
		{"fr-t-k0-test", "", []string{"a/nw/se"}, "á"},
		{"fr-t-k0-test", "", []string{"a/nw"}, "à"},
		{"fr-t-k0-test", "", []string{"a@0"}, "â"},
		{"fr-t-k0-test", "", []string{"a@1"}, "à"},
		{"fr-t-k0-test", "", []string{"A@5"}, "ã"},
		{"fr-t-k0-test", "", []string{"super-2*1"}, "²"},
		{"fr-t-k0-test", "", []string{"super-2*2"}, "₂"},
		{"fr-t-k0-test", "", []string{"super-2*3"}, "2"},
		{"fr-t-k0-test", "", []string{"=`", "=a"}, "à"},
		{"fr-t-k0-test", "", []string{"=^", "=E"}, "Ê"},
		{"fr-t-k0-test", "", []string{"=~", "=n"}, "ñ"},
		{"fr-t-k0-test", "", []string{"=¨", "=y"}, "ÿ"},
		{"fr-t-k0-test", "", []string{"=^", "space"}, "^"},
		{"fr-t-k0-test", "", []string{"=ᨡ", "=᩠", "=ᩫ"}, "ᨡᩫ᩠"},
		{"ja-Hira-t-k0-flicks", "", []string{"h-ka", "h-period/w"}, "が"},
		{"ja-Hira-t-k0-flicks", "", []string{"h-ta/se"}, "っ"},
		{"ja-Hira-t-k0-flicks", "", []string{"h-a/sw"}, "え"},
		{"egy-Egyp-t-k0-qwerty", "", []string{"a", "1", "convert"}, "\U00013000"},
		{
			"egy-Egyp-t-k0-qwerty", "",
			[]string{"a", "1", "convert", "nexth"},
			"\U00013001",
		},
		{"egy-Egyp-t-k0-qwerty", "", []string{"a", "1", "convert", "reconvert"}, "A1"},
	} {
		t.Run(tc.id+"/"+strings.Join(tc.steps, ","), func(t *testing.T) {
			kb, ok := New(locale.MustParse(tc.id))
			test.RequireTrue(t, ok)
			in := kb.NewInput(tc.context)
			run(t, in, tc.steps...)
			test.RequireEqual(t, tc.want, in.String())
		})
	}
}

// TestInputFail ensures that gestures that keys lack emit nothing.
func TestInputFail(t *testing.T) {
	kb, ok := New(locale.MustParse("fr-t-k0-test"))
	test.RequireTrue(t, ok)
	in := kb.NewInput("x")
	test.RequireFalse(t, in.Press("nonexistent"))
	test.RequireFalse(t, in.LongPress("nonexistent", 0))
	test.RequireFalse(t, in.LongPress("a", 8))
	test.RequireFalse(t, in.LongPress("a", -1))
	test.RequireFalse(t, in.LongPress("z", 0))
	test.RequireFalse(t, in.MultiTap("nonexistent", 2))
	test.RequireFalse(t, in.MultiTap("super-2", 4))
	test.RequireFalse(t, in.MultiTap("super-2", 0))
	test.RequireFalse(t, in.Flick("nonexistent", North))
	test.RequireFalse(t, in.Flick("a", North))
	test.RequireTrue(t, in.Press("shift"))
	test.RequireEqual(t, "x", in.String())
	in = kb.NewInput("")
	in.Backspace()
	test.RequireEqual(t, "", in.String())
}

// TestTransforms ensures that transforms match and replace as the syntax
// of transforms tells.
func TestTransforms(t *testing.T) {
	keys := `<keys>
		<key id="ma" output="\m{a}"/>
		<key id="mb" output="\m{b}"/>
		<key id="mx" output="\m{x}"/>
	</keys>
	<layers formId="touch"><layer id="base"><row keys="ma mb mx"/></layer></layers>`
	for _, tc := range []struct {
		name, xml, context string
		steps              []string
		want               string
	}{
		{
			"repeat", `<transform from="a(b|cd){1,2}" to="[$1]"/>`, "",
			[]string{"=abcd"},
			"[cd]",
		},
		{
			"repeat-once", `<transform from="a(b|cd){1,2}" to="[$1]"/>`, "",
			[]string{"=ab"},
			"[b]",
		},
		{"start", `<transform from="^x" to="X"/>`, "", []string{"=x"}, "X"},
		{"not-start", `<transform from="^x" to="X"/>`, "a", []string{"=x"}, "ax"},
		{
			"negated", `<transform from="[^aeiou]y" to="$0!"/>`, "",
			[]string{"=by"},
			"by!",
		},
		{
			"negated-miss", `<transform from="[^aeiou]y" to="$0!"/>`, "",
			[]string{"=ay"},
			"ay",
		},
		{"optional", `<transform from="ab?c" to="X"/>`, "", []string{"=ac"}, "X"},
		{
			"optional-present", `<transform from="ab?c" to="X"/>`, "",
			[]string{"=abc"},
			"X",
		},
		{"digits", `<transform from="\d\d" to="#"/>`, "", []string{"=12"}, "#"},
		{"words", `<transform from="\w\W" to="#"/>`, "", []string{"=a-"}, "#"},
		{
			"spaces", `<transform from="\s\S" to="#"/>`, "",
			[]string{"= x"},
			"#",
		},
		{
			"escapes", `<transform from="\(\)\[\]\{\}\.\?\*\+\|\$\^\\\/" to="ok"/>`, "",
			[]string{`=()[]{}.?*+|$^\/`},
			"ok",
		},
		{
			"replacement-escapes", `<transform from="q" to="$$\$\\-()"/>`, "",
			[]string{"=q"},
			`$$\-()`,
		},
		{
			"string", `<transform from="${caret}e" to="ê${caret}"/>`, "",
			[]string{"=^e"},
			"ê^",
		},
		{
			"mapped", `<transform from="($[upper])" to="$[1:lower]"/>`, "",
			[]string{"=CC"},
			"c",
		},
		{
			"mapped-other", `<transform from="x($[upper])" to="$[1:lower]"/>`, "",
			[]string{"=xB"},
			"b",
		},
		{"uset", `<transform from="$[notC]" to="*"/>`, "", []string{"=d"}, "*"},
		{"uset-minus", `<transform from="$[notC]" to="*"/>`, "", []string{"=c"}, "c"},
		{"delete", `<transform from="xx"/>`, "", []string{"=axx"}, "a"},
		{
			"pattern-first", `<transform from=".b" to="1"/><transform from="ab" to="2"/>`,
			"",
			[]string{"=ab"},
			"1",
		},
		{
			"literal-first", `<transform from="ab" to="2"/><transform from=".b" to="1"/>`,
			"",
			[]string{"=ab"},
			"2",
		},
		{
			"longer-literal", `<transform from="b" to="1"/><transform from="ab" to="2"/>`,
			"",
			[]string{"=ab"},
			"a1",
		},
		{"leftmost", `<transform from="a?a" to="[$0]"/>`, "", []string{"=aa"}, "[aa]"},
		{
			"nfc-pattern", `<transform from="\u{00E8}\u{0320}" to="X"/>`, "",
			[]string{"=è̠"},
			"X",
		},
		{
			"unordered-pattern", `<transform from="e\u{0300}\u{0320}" to="X"/>`, "",
			[]string{"=è̠"},
			"X",
		},
		{
			"nfc-context", `<transform from="e\u{0300}" to="X"/>`, "è",
			[]string{"=̠"},
			"è̠",
		},
		{"marker", `<transform from="\m{a}x" to="A"/>`, "", []string{"ma", "=x"}, "A"},
		{
			"marker-class", `<transform from="[\m{a}\m{b}]x" to="AB"/>`, "",
			[]string{"mb", "=x"},
			"AB",
		},
		{
			"any-marker", `<transform from="\m{.}x" to="M"/>`, "",
			[]string{"mx", "=x"},
			"M",
		},
		{
			"any-marker-class", `<transform from="[\m{.}]x" to="M"/>`, "",
			[]string{"mx", "=x"},
			"M",
		},
		{"dot-no-marker", `<transform from=".x" to="M"/>`, "", []string{"mx", "=x"}, "x"},
		{
			"marker-glue", `<transform from="e\m{x}\u{0320}\u{0300}" to="OK"/>`, "",
			[]string{"=è", "mx", "=̠"},
			"OK",
		},
		{
			"marker-glue-many",
			`<transform from="e\m{b}\u{0320}\m{a}\u{0300}\m{x}" to="OK"/>`,
			"",
			[]string{"=e", "ma", "=̀", "mb", "=̠", "mx"},
			"OK",
		},
		{
			"marker-out",
			`<transform from="y" to="\m{a}"/><transform from="\m{a}z" to="Z"/>`,
			"",
			[]string{"=y", "=z"},
			"Z",
		},
		{"groups", `<transform from="a" to="b"/></transformGroup><transformGroup>` +
			`<transform from="b" to="c"/>`, "", []string{"=a"}, "c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kb := compile(t, keys+`<variables>
				<string id="caret" value="^"/>
				<set id="upper" value="A B CC"/>
				<set id="lower" value="a b c"/>
				<uset id="ae" value="[a-e]"/>
				<uset id="notC" value="[$[ae]-[c]]"/>
			</variables>
			<transforms type="simple"><transformGroup>`+tc.xml+
				`</transformGroup></transforms>`)
			in := kb.NewInput(tc.context)
			run(t, in, tc.steps...)
			test.RequireEqual(t, tc.want, in.String())
		})
	}
}

// TestBackspace ensures that backspace applies the backspace transforms,
// or else deletes a code point with the markers around it.
func TestBackspace(t *testing.T) {
	kb := compile(t, `<keys><key id="ma" output="\m{a}"/></keys>
	<layers formId="touch"><layer id="base"><row keys="ma"/></layer></layers>
	<transforms type="simple"><transformGroup>
		<transform from="\m{a}z" to="Z"/>
	</transformGroup></transforms>
	<transforms type="backspace"><transformGroup>
		<transform from="\u{0915}\u{094D}\u{0936}"/>
		<transform from="ab" to="x"/>
	</transformGroup></transforms>`)
	for _, tc := range []struct {
		context string
		steps   []string
		want    string
	}{
		{"aक्श", []string{"<"}, "a"},
		{"cab", []string{"<"}, "cx"},
		{"cab", []string{"<", "<"}, "c"},
		{"", []string{"=y", "ma", "=x", "<", "=z"}, "yz"},
		{"", []string{"=y", "ma", "<", "=z"}, "z"},
		{"", []string{"ma", "<", "=z"}, "z"},
		{"", []string{"=Dü", "<"}, "Du"},
		{"", []string{"<"}, ""},
	} {
		t.Run(tc.context+strings.Join(tc.steps, ","), func(t *testing.T) {
			in := kb.NewInput(tc.context)
			run(t, in, tc.steps...)
			test.RequireEqual(t, tc.want, in.String())
		})
	}
}

// TestReorder ensures that reorders sort the runs of characters
// by their sort keys, with the example of Tai Tham of the spec.
func TestReorder(t *testing.T) {
	kb := compile(t, `<keys>
		<key id="mo" output="\m{m}\u{1A6B}"/>
		<key id="ka" output="\u{1000}"/>
	</keys>
	<layers formId="touch"><layer id="base"><row keys="mo ka"/></layer></layers>
	<transforms type="simple"><transformGroup>
		<reorder from="\u{1A60}" order="127"/>
		<reorder from="\u{1A6B}" order="42"/>
		<reorder from="[\u{1A75}-\u{1A79}]" order="55"/>
		<reorder before="\u{1A6B}" from="\u{1A60}\u{1A45}" order="10"/>
		<reorder before="\u{1A6B}[\u{1A75}-\u{1A79}]" from="\u{1A60}\u{1A45}" order="10"/>
		<reorder before="\u{1A6B}" from="\u{1A60}[\u{1A75}-\u{1A79}]\u{1A45}"
			order="10 55 10"/>
		<reorder from="\u{1031}" order="30" preBase="true"/>
		<reorder from="\u{1037}" tertiary="5"/>
		<reorder from="\u{1036}" order="20"/>
		<reorder from="\u{1036}" tertiaryBase="true"/>
	</transformGroup><transformGroup>
		<transform from="\m{m}\u{1A6B}\u{1A60}" to="OK"/>
	</transformGroup></transforms>`)
	want := "ᨡ᩠ᩅᩫ᩶"
	for _, tc := range []struct {
		steps []string
		want  string
	}{
		{[]string{"=ᨡ", "=᩠", "=ᩅ", "=ᩫ", "=᩶"}, want},
		{[]string{"=ᨡ", "=ᩫ", "=᩶", "=᩠", "=ᩅ"}, want},
		{[]string{"=ᨡ", "=ᩫ", "=᩠", "=ᩅ", "=᩶"}, want},
		{[]string{"=ᨡᩫ᩠᩶ᩅ"}, want},
		{[]string{"=ᨡ", "=᩠", "mo"}, "ᨡOK"},
		{[]string{"=ေ", "ka"}, "ကေ"},
		{[]string{"ka", "=ေ"}, "ကေ"},
		{[]string{"ka", "=ေ", "ka"}, "ကကေ"},
		{[]string{"ka", "=့ံ"}, "က့ံ"},
		{[]string{"ka", "=ံ့"}, "ကံ့"},
		{[]string{"ka", "=ံေ့"}, "ကံ့ေ"},
	} {
		t.Run(strings.Join(tc.steps, ","), func(t *testing.T) {
			in := kb.NewInput("")
			run(t, in, tc.steps...)
			test.RequireEqual(t, tc.want, in.String())
		})
	}
}

// TestRaw ensures that keyboards that disable normalization keep text as is.
func TestRaw(t *testing.T) {
	kb := compile(t, `<settings normalization="disabled"/>
	<transforms type="simple"><transformGroup>
		<transform from="e\u{0300}" to="X"/>
	</transformGroup></transforms>`)
	in := kb.NewInput("é")
	in.Emit("è")
	in.Emit("è")
	test.RequireEqual(t, "éXè", in.String())
}

// TestLongMarks ensures that an Input sorts long runs of combining marks stably
// and in less than quadratic time, which would exceed the timeout of go test.
func TestLongMarks(t *testing.T) {
	const n = 750_000
	kb, _ := New(locale.MustParse("mt"))
	above, below := strings.Repeat("\u0301\u0300", n), strings.Repeat("\u0323\u0316", n)
	got := kb.NewInput("x" + above + below).String()
	test.RequireTrue(t, got == "x"+below+above)
}

// BenchmarkNew measures decoding the largest keyboard.
func BenchmarkNew(b *testing.B) {
	id := locale.MustParse("egy-Egyp-t-k0-qwerty")
	i, _ := phash.Find(&keyboardIDs, id.String())
	data := data(i)
	b.ReportAllocs()
	for b.Loop() {
		decode(id, data)
	}
}

// BenchmarkPress measures keystrokes with transforms and backspaces.
func BenchmarkPress(b *testing.B) {
	for _, bc := range []struct {
		id   string
		keys []string
	}{
		{"fr", []string{"mark-caret", "e"}},
		{"pcm", []string{"e", "apos", "apos"}},
		{"bn", []string{"ka", "e", "nukta"}},
		{"egy-Egyp-t-k0-qwerty", []string{"a", "1", "convert"}},
	} {
		b.Run(bc.id, func(b *testing.B) {
			kb, _ := New(locale.MustParse(bc.id))
			in := kb.NewInput("Lorem ipsum ")
			b.ReportAllocs()
			for b.Loop() {
				for _, k := range bc.keys {
					in.Press(k)
				}
				for len(in.b) > 12 {
					in.Backspace()
				}
			}
		})
	}
}

// BenchmarkString measures composing the text of an Input.
func BenchmarkString(b *testing.B) {
	kb, _ := New(locale.MustParse("fr"))
	in := kb.NewInput("Les élèves français écrivent à l'école.")
	b.ReportAllocs()
	for b.Loop() {
		_ = in.String()
	}
}
