package translit

import (
	"slices"
	"strings"
)

// likelyScript returns the likely script of a language and region, as
// ICU's ulocimp_addLikelySubtags, or false if CLDR doesn't know the
// language.
func likelyScript(lang, region string) (string, bool) {
	if lang == "" {
		lang = "und"
	}
	i := 0
	for _, c := range []byte(lang) {
		if c < 'a' || c > 'z' {
			return "", false
		}
		i = i*26 + int(c-'a')
	}
	switch len(lang) {
	case 2:
	case 3:
		i += 26 * 26
	default:
		return "", false
	}
	if likelyLanguages[i/8]&(1<<(i%8)) == 0 {
		return "", false
	}
	return defaultScript(lang, region), true
}

// defaultScript returns the likely script of a language and region, or
// Latn, as ICU's getDefaultScript.
func defaultScript(lang, region string) string {
	l, ok := packLanguage(lang)
	if !ok {
		return "Latn"
	}
	if r, ok := packRegion(region); ok {
		if i, ok := slices.BinarySearch(likelyKeys[:], l<<15|r); ok {
			return likelyCodes[likelyScripts[i]]
		}
	}
	if i, ok := slices.BinarySearch(likelyKeys[:], l<<15); ok {
		return likelyCodes[likelyScripts[i]]
	}
	return "Latn"
}

// packLanguage packs a language of 2 or 3 lowercase letters in 5 bits per
// letter, as package locale does.
func packLanguage(s string) (uint32, bool) {
	return pack(s, 'a', 'z')
}

// packRegion packs a region of 2 uppercase letters or 3 digits in 5 bits
// per character, as package locale does.
func packRegion(s string) (uint32, bool) {
	if len(s) == 3 {
		return pack(s, '0', '9')
	}
	return pack(s, 'A', 'Z')
}

// pack packs 2 or 3 characters from lo to hi in the low 5 bits of each,
// the last 0 for 2.
func pack(s string, lo, hi byte) (uint32, bool) {
	if len(s) < 2 || len(s) > 3 {
		return 0, false
	}
	var k uint32
	for i := range 3 {
		k <<= 5
		if i < len(s) {
			if s[i] < lo || s[i] > hi {
				return 0, false
			}
			k |= uint32(s[i] & 31)
		}
	}
	return k, true
}

// scriptCode returns the script of the name of a script, such as Greek or
// Grek, or of a locale, such as el, as ICU's uscript_getCode.
func scriptCode(name string) (uint8, bool) {
	triedNames := false
	if !strings.ContainsAny(name, "-_") {
		if v, ok := scriptValue(name); ok {
			return v, true
		}
		triedNames = true
	}
	lang, script, region, _ := parseLocale(name)
	switch {
	case len(lang) >= 8:
		// ICU fails to read such languages.
	case lang == "ja":
		return scriptValue("Kana")
	case lang == "ko":
		return scriptValue("Hang")
	case script != "":
		if v, ok := localeScript(script); ok {
			return v, true
		}
	}
	if s, ok := likelyScript(lang, region); ok {
		if v, ok := localeScript(s); ok {
			return v, true
		}
	}
	if !triedNames {
		if v, ok := scriptValue(name); ok {
			return v, true
		}
	}
	return 0, false
}

// localeScript returns the script of the script subtag of a locale, for
// which Hans and Hant are Hani.
func localeScript(script string) (uint8, bool) {
	if strings.EqualFold(script, "Hans") || strings.EqualFold(script, "Hant") {
		script = "Hani"
	}
	return scriptValue(script)
}

// parseLocale returns the language, script and region of a locale ID, such
// as el_Grek_GR, as ICU reads them: in lowercase, titlecase and
// uppercase, and its variants.
func parseLocale(id string) (lang, script, region string, variants []string) {
	if i := strings.IndexByte(id, '@'); i >= 0 {
		id = id[:i]
	}
	tags := strings.FieldsFunc(id, func(c rune) bool { return c == '-' || c == '_' })
	if len(id) > 0 && (id[0] == '-' || id[0] == '_') {
		tags = append([]string{""}, tags...)
	}
	if len(tags) == 0 {
		return "", "", "", nil
	}
	lang = strings.ToLower(tags[0])
	tags = tags[1:]
	if len(tags) > 0 && len(tags[0]) == 4 && isAlpha(tags[0]) {
		script = strings.ToUpper(tags[0][:1]) + strings.ToLower(tags[0][1:])
		tags = tags[1:]
	}
	if len(tags) > 0 && (len(tags[0]) == 2 && isAlpha(tags[0]) ||
		len(tags[0]) == 3 && isDigits(tags[0])) {
		region = strings.ToUpper(tags[0])
		tags = tags[1:]
	}
	for _, t := range tags {
		variants = append(variants, strings.ToUpper(t))
	}
	return lang, script, region, variants
}

// localeName returns the canonical name of a locale ID, as ICU's
// Locale::getName, such as el_GR for EL-gr.
func localeName(id string) string {
	lang, script, region, variants := parseLocale(id)
	parts := []string{lang}
	if script != "" {
		parts = append(parts, script)
	}
	if region != "" || len(variants) > 0 {
		parts = append(parts, region)
	}
	return strings.Join(append(parts, variants...), "_")
}

// hasBundle reports whether ICU finds its transform data for the locale
// name, as ICU's ResourceBundle in the tree translit, which holds the
// locales el, en and root. The locales of a locale ID fall back to their
// parents, as ICU's getParentLocaleID: those of the parent root, those
// with the default script of their region or language, and those with
// variants by truncation.
func hasBundle(name string) bool {
	orig := name
	for range 10 {
		switch name {
		case "el", "en", "root":
			return true
		}
		lang, script, region, variants := parseLocale(name)
		switch {
		case name == "" || strings.HasSuffix(name, "_") || len(variants) > 0:
			i := strings.LastIndexByte(name, '_')
			if i < 0 {
				return false
			}
			name = name[:i]
		case isRootChild(name):
			name = "root"
		case script != "" && region != "":
			if defaultScript(lang, region) == script {
				name = lang + "_" + region
			} else {
				name = lang + "_" + script
			}
		case region != "":
			_, s, _, _ := parseLocale(orig)
			if s == "" {
				s = defaultScript(lang, region)
			}
			name = lang + "_" + s
		case script != "" && defaultScript(lang, "") == script:
			name = lang
		default:
			return false
		}
		if name == "" {
			name = "und"
		}
	}
	return false
}

// isRootChild reports whether the parent of the locale name is root.
func isRootChild(name string) bool {
	_, ok := slices.BinarySearch(rootChildren[:], name)
	return ok
}

func isAlpha(s string) bool {
	for _, c := range []byte(s) {
		if c|0x20 < 'a' || c|0x20 > 'z' {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for _, c := range []byte(s) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
