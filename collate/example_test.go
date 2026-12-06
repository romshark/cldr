package collate_test

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/romshark/cldr/collate"
	"github.com/romshark/cldr/locale"
)

func ExampleNew() {
	words := []string{"Ähre", "Affe", "zebra", "Abend"}
	for _, s := range []string{"de", "de-u-co-phonebk", "sv"} {
		c := collate.New(locale.MustParse(s))
		slices.SortFunc(words, c.Compare)
		fmt.Println(s, words)
	}
	// Output:
	// de [Abend Affe Ähre zebra]
	// de-u-co-phonebk [Abend Ähre Affe zebra]
	// sv [Abend Affe zebra Ähre]
}

func ExampleNew_settings() {
	for _, s := range []string{"en", "en-u-kn", "en-u-kf-upper", "en-u-ks-level1"} {
		c := collate.New(locale.MustParse(s))
		fmt.Println(s, c.Compare("a10", "a9"), c.Compare("a", "A"))
	}
	// Output:
	// en -1 -1
	// en-u-kn 1 -1
	// en-u-kf-upper -1 1
	// en-u-ks-level1 -1 0
}

func ExampleCollator_Key() {
	// Canadian French compares accents from the end.
	for _, s := range []string{"fr", "fr-CA"} {
		c := collate.New(locale.MustParse(s))
		a, b := c.Key(nil, "côte"), c.Key(nil, "coté")
		fmt.Printf("%s %x %x %d\n", s, a, b, bytes.Compare(a, b))
	}
	// Output:
	// fr 2f47513301448e060109 2f4751330142880109 1
	// fr-CA 2f47513301448e060109 2f4751330188080109 -1
}
