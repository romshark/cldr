// Command x-text names tags with x/text. See package size.
//
// It uses the dictionaries of size.Locales, with which x/text links fewer names
// than with display.Tags.
package main

import (
	"fmt"
	"os"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

var dictionaries = map[string]*display.Dictionary{
	"ar": display.Arabic,
	"de": display.German,
	"en": display.English,
	"es": display.Spanish,
	"fa": display.Persian,
	"fr": display.French,
	"hi": display.Hindi,
	"id": display.Indonesian,
	"it": display.Italian,
	"ja": display.Japanese,
	"ko": display.Korean,
	"nl": display.Dutch,
	"pl": display.Polish,
	"pt": display.Portuguese,
	"ru": display.Russian,
	"th": display.Thai,
	"tr": display.Turkish,
	"uk": display.Ukrainian,
	"vi": display.Vietnamese,
	"zh": display.Chinese,
}

func main() {
	var d *display.Dictionary
	if len(os.Args) == 3 {
		d = dictionaries[os.Args[1]]
	}
	if d == nil {
		fmt.Fprintln(os.Stderr, "usage: x-text locale tag")
		os.Exit(2)
	}
	tag, err := language.Parse(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println(d.Tags().Name(tag))
}
