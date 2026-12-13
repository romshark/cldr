package list_test

import (
	"fmt"

	"github.com/romshark/cldr/list"
	"github.com/romshark/cldr/locale"
	"github.com/romshark/cldr/unit"
)

func ExampleAnd() {
	for _, tag := range []string{"en", "en-GB", "de", "es", "ja", "ar", "zh-Hant-HK"} {
		f := list.And(locale.MustParse(tag), list.Wide)
		fmt.Printf("%s: %s\n", tag, f.Format("A", "B", "C"))
	}
	// Output:
	// en: A, B, and C
	// en-GB: A, B and C
	// de: A, B und C
	// es: A, B y C
	// ja: A、B、C
	// ar: A وB وC
	// zh-Hant-HK: A、B及C
}

func ExampleAnd_contextual() {
	es := list.And(locale.MustParse("es"), list.Wide)
	fmt.Println(es.Format("Pedro", "Juan"))
	fmt.Println(es.Format("Pedro", "Inés"))
	fmt.Println(list.Or(locale.MustParse("es"), list.Wide).Format("siete", "ocho"))
	he := list.And(locale.MustParse("he"), list.Wide)
	fmt.Println(he.Format("Anna", "יוסי"))
	fmt.Println(he.Format("יוסי", "Anna"))
	// Output:
	// Pedro y Juan
	// Pedro e Inés
	// siete u ocho
	// Anna ויוסי
	// יוסי ו-Anna
}

func ExampleOr() {
	for _, tag := range []string{"en", "fr", "ru", "mn"} {
		f := list.Or(locale.MustParse(tag), list.Wide)
		fmt.Printf("%s: %s\n", tag, f.Format("A", "B", "C"))
	}
	// Output:
	// en: A, B, or C
	// fr: A, B ou C
	// ru: A, B или C
	// mn: A, B, C зэргийн аль нэг
}

func ExampleUnit() {
	en := locale.MustParse("en")
	feet, _ := unit.Narrow(en, unit.Foot).Format(5)
	inches, _ := unit.Narrow(en, unit.Inch).Format(11)
	fmt.Println(list.Unit(en, list.Narrow).Format(feet, inches))
	// Output:
	// 5′ 11″
}

func ExampleWidth() {
	en := locale.MustParse("en")
	for _, w := range []list.Width{list.Wide, list.Short, list.Narrow} {
		fmt.Println(list.And(en, w).Format("Anna", "Ben", "Carl"))
	}
	// Output:
	// Anna, Ben, and Carl
	// Anna, Ben, & Carl
	// Anna, Ben, Carl
}

func ExampleFormat_Append() {
	f := list.And(locale.MustParse("de"), list.Wide)
	b := []byte("Gäste: ")
	b = f.Append(b, "Anna", "Ben", "Carl")
	fmt.Println(string(b))
	// Output:
	// Gäste: Anna, Ben und Carl
}
