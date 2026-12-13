package keyboard_test

import (
	"fmt"
	"strings"

	"github.com/romshark/cldr/keyboard"
	"github.com/romshark/cldr/locale"
)

func Example() {
	kb, _ := keyboard.New(locale.MustParse("fr"))
	in := kb.NewInput("")
	in.Press("mark-caret")
	in.Press("e")
	in.Press("t")
	in.Press("e")
	fmt.Println(in.String())
	in.Backspace()
	fmt.Println(in.String())
	// Output:
	// ête
	// êt
}

func ExampleInput_Flick() {
	kb, _ := keyboard.New(locale.MustParse("ja-Hira-t-k0-flicks"))
	in := kb.NewInput("")
	in.Flick("h-ka", keyboard.West)
	in.Press("h-a")
	fmt.Println(in.String())
	// Output: きあ
}

func ExampleKeyboard_KeyAt() {
	kb, _ := keyboard.New(locale.MustParse("fr"))
	for _, down := range []keyboard.Modifiers{
		0, keyboard.Shift, keyboard.CtrlL | keyboard.AltL,
	} {
		k, _ := kb.KeyAt(keyboard.ISO, 0x10, down)
		fmt.Println(k.ID, k.Output)
	}
	// Output:
	// a a
	// A A
	// ae æ
}

func ExampleKeyboard_Layers() {
	kb, _ := keyboard.New(locale.MustParse("ja-Hira-t-k0-flicks"))
	for _, l := range kb.Layers() {
		var keys []string
		for _, k := range l.Rows[0] {
			keys = append(keys, k.Display)
		}
		fmt.Println(l.ID, strings.Join(keys, " "))
	}
	// Output:
	// base あ か さ
	// sym ! " #
	// num 1 2 3
}
