package translit_test

import (
	"fmt"

	"github.com/romshark/cldr/translit"
)

func ExampleNew() {
	t, err := translit.New("Any-Latin; Latin-ASCII; Lower")
	if err != nil {
		panic(err)
	}
	for _, s := range []string{"Αθήνα", "Москва", "東京", "서울", "Crème brûlée"} {
		fmt.Println(t.Apply(s))
	}
	// Output:
	// athena
	// moskva
	// dong jing
	// seoul
	// creme brulee
}

func ExampleNew_variants() {
	for _, id := range []string{
		"Cyrillic-Latin", "Russian-Latin/BGN", "ru-Latin", "Cyrl-Latn",
	} {
		t, err := translit.New(id)
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s: %s\n", id, t.Apply("Щёлково"))
	}
	// Output:
	// Cyrillic-Latin: Ŝëlkovo
	// Russian-Latin/BGN: Shchëlkovo
	// ru-Latin: Ŝëlkovo
	// Cyrl-Latn: Ŝëlkovo
}

func ExampleNew_filter() {
	t, err := translit.New("[:Greek:] Any-Upper")
	if err != nil {
		panic(err)
	}
	fmt.Println(t.Apply("Αθήνα is Athens"))
	_, err = translit.New("Greek-Klingon")
	fmt.Println(err)
	// Output:
	// ΑΘΉΝΑ is Athens
	// translit: unknown ID "Greek-Klingon"
}

func ExampleCompile() {
	t, err := translit.Compile(`
		ä > ae; ö > oe; ü > ue; ß > ss;
		:: Latin-ASCII;
	`)
	if err != nil {
		panic(err)
	}
	fmt.Println(t.Apply("Grüße aus Köln, Besançon"))
	// Output:
	// Gruesse aus Koeln, Besancon
}

func ExampleTransform_Append() {
	t, err := translit.New("Hiragana-Katakana")
	if err != nil {
		panic(err)
	}
	var b []byte
	for _, s := range []string{"ひらがな", "と", "カタカナ"} {
		b = t.Append(b, s)
	}
	fmt.Println(string(b))
	// Output:
	// ヒラガナトカタカナ
}

func ExampleIDs() {
	fmt.Println(translit.IDs()[:4])
	// Output:
	// [ASCII-Latin Accents-Any Amharic-Amharic/Geminate Amharic-Latin/BGN]
}
