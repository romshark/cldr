// Package translator holds the translators of go-playground/locales
// for size.Locales, since go-playground needs a package for each locale.
package translator

import (
	"github.com/go-playground/locales"
	"github.com/go-playground/locales/ar"
	"github.com/go-playground/locales/de"
	"github.com/go-playground/locales/en"
	"github.com/go-playground/locales/es"
	"github.com/go-playground/locales/fa"
	"github.com/go-playground/locales/fr"
	"github.com/go-playground/locales/hi"
	"github.com/go-playground/locales/id"
	"github.com/go-playground/locales/it"
	"github.com/go-playground/locales/ja"
	"github.com/go-playground/locales/ko"
	"github.com/go-playground/locales/nl"
	"github.com/go-playground/locales/pl"
	"github.com/go-playground/locales/pt"
	"github.com/go-playground/locales/ru"
	"github.com/go-playground/locales/th"
	"github.com/go-playground/locales/tr"
	"github.com/go-playground/locales/uk"
	"github.com/go-playground/locales/vi"
	"github.com/go-playground/locales/zh"
)

// New returns the translator of locale, or nil if locale isn't one of size.Locales.
func New(locale string) locales.Translator {
	if f := translators[locale]; f != nil {
		return f()
	}
	return nil
}

var translators = map[string]func() locales.Translator{
	"ar": ar.New,
	"de": de.New,
	"en": en.New,
	"es": es.New,
	"fa": fa.New,
	"fr": fr.New,
	"hi": hi.New,
	"id": id.New,
	"it": it.New,
	"ja": ja.New,
	"ko": ko.New,
	"nl": nl.New,
	"pl": pl.New,
	"pt": pt.New,
	"ru": ru.New,
	"th": th.New,
	"tr": tr.New,
	"uk": uk.New,
	"vi": vi.New,
	"zh": zh.New,
}
