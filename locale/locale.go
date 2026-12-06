package locale

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/romshark/cldr/internal/phash"
)

//go:generate go run ../internal/cmd/genlocale

// Tag is a Unicode locale identifier in canonical form,
// such as en-US, sr-Latn or de-u-co-phonebk. The zero value is [Root].
// Equal tags have the same canonical form.
type Tag struct {
	id languageID
	// The canonical extensions, with the private use subtags last,
	// without a leading "-".
	extensions string
}

// Root is the root locale, whose language subtag is [und].
//
// [und]: https://www.unicode.org/reports/tr35/#Unknown_or_Invalid_Identifiers
var Root Tag

// languageID holds the subtags of a Unicode language identifier in canonical case:
// its language, which is "" for und, its script, its region,
// and its variants, sorted and joined by "-".
type languageID struct {
	language, script, region, variants string
}

// String returns t as a Unicode BCP 47 locale identifier, such as en-US.
func (t Tag) String() string {
	var buf [64]byte
	b, _ := t.AppendText(buf[:0])
	return string(b)
}

// AppendText appends t, as [Tag.String] returns it, to b.
// It implements [encoding.TextAppender] and returns no error.
func (t Tag) AppendText(b []byte) ([]byte, error) {
	b = t.id.appendText(b)
	if t.extensions != "" {
		b = append(append(b, '-'), t.extensions...)
	}
	return b, nil
}

// Language returns the language subtag of t, which is und for [Root].
func (t Tag) Language() string {
	if t.id.language == "" {
		return "und"
	}
	return t.id.language
}

// Script returns the script subtag of t, such as Latn, or "" if t has none.
func (t Tag) Script() string { return t.id.script }

// Region returns the region subtag of t, such as US or 419, or "" if t has none.
func (t Tag) Region() string { return t.id.region }

// Variants returns the variant subtags of t in alphabetical order.
func (t Tag) Variants() []string {
	if t.id.variants == "" {
		return nil
	}
	return strings.Split(t.id.variants, "-")
}

// Keyword returns the value of the [keyword] key in the u extension of t,
// such as h23 for hc in en-u-hc-h23, or "" if t lacks the keyword.
// The value of a keyword without one is true, as in en-u-kn.
//
// [keyword]: https://www.unicode.org/reports/tr35/#Key_And_Type_Definitions_
func (t Tag) Keyword(key string) string {
	// Inlining saves most tags, which lack extensions, a call.
	if t.extensions == "" {
		return ""
	}
	return keyword(t.extensions, key)
}

func keyword(extensions, key string) string {
	inU := false
	for s := extensions; s != ""; {
		var subtag string
		subtag, s, _ = strings.Cut(s, "-")
		switch {
		case len(subtag) == 1:
			// Extensions start with a subtag of one character,
			// and the private use subtags come last.
			if inU || subtag == "x" {
				return ""
			}
			inU = subtag == "u"
		case inU && len(subtag) == 2 && subtag == key:
			// The value ends before the next key or extension.
			for i := 0; i < len(s); {
				n := strings.IndexByte(s[i:], '-')
				if n < 0 {
					n = len(s) - i
				}
				if n <= 2 {
					s = s[:max(i-1, 0)]
					break
				}
				i += n + 1
			}
			if s == "" {
				return "true"
			}
			return s
		}
	}
	return ""
}

// appendText appends id to b, with und as the language if it has none.
func (id languageID) appendText(b []byte) []byte {
	if id.language == "" {
		b = append(b, "und"...)
	} else {
		b = append(b, id.language...)
	}
	for _, s := range [...]string{id.script, id.region, id.variants} {
		if s != "" {
			b = append(append(b, '-'), s...)
		}
	}
	return b
}

// Parse returns the Unicode locale identifier of s in canonical form.
// The subtags of s are case-insensitive and separated by "-" or "_".
// s may be a BCP 47 language tag, which Parse converts according to TR35:
// zh-cmn-TW is zh-TW, and the irregular legacy tag i-enochian is und-x-i-enochian.
// s may also be a Unicode CLDR locale identifier: root is und,
// and en_US_POSIX, with the legacy variant POSIX, is en-US-u-va-posix.
// Parse doesn't accept the old syntax with "@", such as de@collation=phonebook.
//
// To avoid allocating the error, use [ParseTag].
func Parse(s string) (Tag, error) {
	t, err := ParseTag(s)
	if !err.IsZero() {
		return Tag{}, err
	}
	return t, nil
}

// MustParse is like [Parse] but panics if s is ill-formed.
func MustParse(s string) Tag {
	t, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return t
}

// ParseTag is like [Parse], but doesn't allocate the error.
// It returns the zero [SyntaxError] if s is well-formed:
//
//	tag, err := locale.ParseTag(s)
//	if !err.IsZero() {
//		fmt.Println(err) // locale: parsing "en-": invalid syntax: subtag ""
//	}
//
// Don't return it as an error without checking [SyntaxError.IsZero],
// since its zero value isn't nil:
//
//	func parse(s string) (locale.Tag, error) {
//		return locale.ParseTag(s) // Wrong: never nil, even if s is well-formed.
//	}
func ParseTag(s string) (Tag, SyntaxError) {
	var t Tag
	if err := parse(&t, s); !err.IsZero() {
		err.input = s
		return Tag{}, err
	}
	return t, SyntaxError{}
}

// SyntaxError names the part of a string that [ParseTag] rejects.
// Zero value means that the string is well-formed.
type SyntaxError struct {
	input string
	// subtag is the rejected subtag, or the rejected character.
	subtag string
	kind   syntaxKind
	// lower reports whether the message has subtag in lowercase.
	lower bool
}

// syntaxKind is the kind of part that a SyntaxError names.
// It's smaller than its name, which SyntaxError would copy along.
type syntaxKind uint8

const (
	_ syntaxKind = iota
	syntaxCharacter
	syntaxSubtag
	syntaxLanguage
	syntaxRepeatedVariant
	syntaxRepeatedExtension
	syntaxEmptyExtension
	syntaxUKey
	syntaxTKey
	syntaxRepeatedKey
	syntaxKeyWithoutValue
)

// syntaxKinds holds the name of each syntaxKind in messages.
var syntaxKinds = [...]string{
	syntaxCharacter:         "character",
	syntaxSubtag:            "subtag",
	syntaxLanguage:          "language",
	syntaxRepeatedVariant:   "repeated variant",
	syntaxRepeatedExtension: "repeated extension",
	syntaxEmptyExtension:    "empty extension",
	syntaxUKey:              "u extension key",
	syntaxTKey:              "t extension key",
	syntaxRepeatedKey:       "repeated key",
	syntaxKeyWithoutValue:   "key without value",
}

// IsZero reports whether e is zero, which means that the string is well-formed.
func (e SyntaxError) IsZero() bool { return e.kind == 0 }

// Error constructs and returns the message of e.
func (e SyntaxError) Error() string {
	if e.IsZero() {
		return "locale: well-formed"
	}
	subtag := e.subtag
	if e.lower {
		subtag = strings.ToLower(subtag)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "locale: parsing %q: invalid syntax: ", e.input)
	switch e.kind {
	case syntaxCharacter:
		fmt.Fprintf(&b, "character %q", subtag[0])
	case syntaxKeyWithoutValue:
		fmt.Fprintf(&b, "key %q without value", subtag)
	default:
		fmt.Fprintf(&b, "%s %q", syntaxKinds[e.kind], subtag)
	}
	return b.String()
}

// parse parses s into t, which is zero. Like the parser, it fills t
// instead of returning it, which would copy it along.
// parse avoids allocations: the strings of t are substrings of s
// or of the data of CLDR, unless neither holds them.
func parse(t *Tag, s string) SyntaxError {
	var buf [32]string
	subtags, err := split(buf[:0], s)
	if !err.IsZero() {
		return err
	}
	var p parser
	s, p.subtags = convert(s, subtags)
	p.src = &s
	if err := p.languageID(&t.id); !err.IsZero() {
		return err
	}
	// TR35 replaces the legacy variant POSIX with the keyword va-posix.
	posix := t.id.variants != "" && hasVariant(t.id.variants, "posix")
	if posix {
		t.id.variants = replaceVariants(t.id.variants, "posix", "")
	}
	canonicalizeID(&t.id)
	if p.i < len(p.subtags) || posix {
		t.extensions, err = p.extensions(posix)
	}
	return err
}

// split appends the subtags of s to subtags. It accepts "-" and "_" as separators.
func split(subtags []string, s string) ([]string, SyntaxError) {
	// A rejected character comes before a rejected subtag.
	for i := range len(s) {
		// c|0x20 is a lowercase letter if c is a letter.
		if c := s[i]; (c|0x20 < 'a' || 'z' < c|0x20) && (c < '0' || '9' < c) &&
			c != '-' && c != '_' {
			return nil, SyntaxError{kind: syntaxCharacter, subtag: s[i : i+1]}
		}
	}
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && s[i] != '-' && s[i] != '_' {
			continue
		}
		subtag := s[start:i]
		if len(subtag) < 1 || len(subtag) > 8 {
			return nil, SyntaxError{kind: syntaxSubtag, subtag: subtag}
		}
		subtags = append(subtags, subtag)
		start = i + 1
	}
	return subtags, SyntaxError{}
}

// convert converts the subtags of a BCP 47 language tag or a Unicode CLDR
// locale identifier to the syntax of a Unicode BCP 47 locale identifier
// according to Annex C of TR35 and its section Unicode Locale Identifier:
// CLDR to BCP 47. The latter replaces root with und.
// convert returns the string that the subtags come from: s,
// or the replacement of a legacy tag.
func convert(s string, subtags []string) (string, []string) {
	if r, ok := legacyAlias(subtags); ok {
		// genlocale checks that the replacements are well-formed.
		s = r
		subtags, _ = split(subtags[:0], r)
	} else if len(subtags) > 1 && isLanguage(subtags[0]) && len(subtags[0]) <= 3 &&
		isAlpha(subtags[1]) && len(subtags[1]) == 3 {
		// An extlang subtag replaces the language subtag, as in BCP 47.
		subtags = subtags[1:]
	}
	switch {
	case len(subtags[0]) == 4 && strings.EqualFold(subtags[0], "root") &&
		(len(subtags) == 1 || len(subtags[1]) == 1):
		// root is a language identifier of its own, which extensions can follow.
		// Otherwise, as in root-US, it is a script subtag.
		subtags[0] = "und"
	case subtags[0] == "x" || subtags[0] == "X" ||
		len(subtags[0]) == 4 && isAlpha(subtags[0]):
		// Private use and a script need a language subtag.
		subtags = slices.Insert(subtags, 0, "und")
	}
	return s, subtags
}

// legacyAlias returns the replacement of subtags if they are a legacy alias.
func legacyAlias(subtags []string) (string, bool) {
	if legacyShapes&shape(subtags) == 0 {
		return "", false
	}
	var buf [64]byte
	return replacement(&legacyAliases, appendJoined(buf[:0], subtags))
}

// legacyShapes has the bit that shape returns for each of legacyAliases,
// so that legacyAlias looks up only the subtags that may be one.
var legacyShapes = func() uint64 {
	var shapes uint64
	for i := range legacyAliases.aliases.Len() {
		var buf [8]string
		subtags, _ := split(buf[:0], legacyAliases.aliases.Key(i))
		shapes |= shape(subtags)
	}
	return shapes
}()

// shape returns a bit for the number of subtags and the length of the second,
// each up to 7.
func shape(subtags []string) uint64 {
	second := 0
	if len(subtags) > 1 {
		second = min(len(subtags[1]), 7)
	}
	return 1 << (min(len(subtags), 7)<<3 | second)
}

// field is a key of an extension and its value, with the subtags joined by "-".
type field struct{ key, value string }

// parser parses subtags, which keep the case they have in *src.
// src is a pointer because the compiler doesn't tell the fields of parser apart:
// when a substring of a string field goes to the heap, as parser lets it,
// the compiler moves subtags there too.
type parser struct {
	src     *string
	subtags []string
	i       int
}

func (p *parser) peek() string {
	if p.i < len(p.subtags) {
		return p.subtags[p.i]
	}
	return ""
}

// next returns the next subtag in lowercase.
func (p *parser) next() string {
	s := lower(p.peek())
	p.i++
	return s
}

// join returns subtags in lowercase, joined by "-".
func (p *parser) join(subtags []string) string {
	var buf [64]byte
	return stringFrom(*p.src, appendJoined(buf[:0], subtags))
}

// languageID parses a Unicode language identifier into id, which is zero.
// The identifier starts with a language subtag.
func (p *parser) languageID(id *languageID) SyntaxError {
	err := p.languageSubtags(id)
	id.script = scripts.canonical(id.script)
	id.region = regions.canonical(id.region)
	return err
}

// languageSubtags is like languageID, but keeps the case of the script
// and the region, to avoid allocating those that CLDR doesn't list.
func (p *parser) languageSubtags(id *languageID) SyntaxError {
	language := p.peek()
	if !isLanguage(language) {
		return SyntaxError{kind: syntaxLanguage, subtag: language, lower: true}
	}
	p.i++
	if language = languages.canonical(language); language != "und" {
		id.language = language
	}
	if s := p.peek(); len(s) == 4 && isAlpha(s) {
		id.script = s
		p.i++
	}
	if s := p.peek(); len(s) == 2 && isAlpha(s) || len(s) == 3 && isDigit(s) {
		id.region = s
		p.i++
	}
	var buf [8]string
	list := buf[:0]
	for isVariant(p.peek()) {
		// The validity data lacks the legacy variant posix, which parse replaces.
		v := "posix"
		if !strings.EqualFold(p.peek(), v) {
			v = variants.canonical(p.peek())
		}
		p.i++
		if slices.Contains(list, v) {
			return SyntaxError{kind: syntaxRepeatedVariant, subtag: v}
		}
		list = append(list, v)
	}
	switch len(list) {
	case 0:
	case 1:
		id.variants = list[0]
	default:
		slices.Sort(list)
		id.variants = p.join(list)
	}
	return SyntaxError{}
}

// extensions parses the extensions and the private use subtags,
// and returns them in canonical form. If posix is true, it adds the keyword
// va-posix to the u extension, unless the u extension has a va keyword.
func (p *parser) extensions(posix bool) (string, SyntaxError) {
	// text holds the canonical extensions other than private use,
	// and extensions holds where each of them is, starting with its singleton.
	type span struct{ start, end int }
	var textBuf [128]byte
	var extensionsBuf [8]span
	text, extensions := textBuf[:0], extensionsBuf[:0]
	has := func(singleton byte) bool {
		return slices.ContainsFunc(extensions, func(e span) bool {
			return text[e.start] == singleton
		})
	}
	private := len(p.subtags)
	for p.i < len(p.subtags) {
		start, textStart := p.i, len(text)
		if len(p.peek()) != 1 {
			return "", SyntaxError{kind: syntaxSubtag, subtag: p.peek(), lower: true}
		}
		singleton := p.next()
		if has(singleton[0]) {
			return "", SyntaxError{kind: syntaxRepeatedExtension, subtag: singleton}
		}
		var err SyntaxError
		switch singleton {
		case "x":
			private = start
			p.i = len(p.subtags)
		case "u":
			text, err = p.uExtension(text, posix)
		case "t":
			text, err = p.tExtension(text)
		default:
			for len(p.peek()) >= 2 {
				p.i++
			}
			text = appendJoined(text, p.subtags[start:p.i])
		}
		if !err.IsZero() {
			return "", err
		}
		if p.i == start+1 {
			return "", SyntaxError{kind: syntaxEmptyExtension, subtag: singleton}
		}
		if singleton != "x" {
			extensions = append(extensions, span{textStart, len(text)})
		}
	}
	if posix && !has('u') {
		start := len(text)
		text = append(text, "u-va-posix"...)
		extensions = append(extensions, span{start, len(text)})
	}
	slices.SortFunc(extensions, func(a, b span) int {
		return cmp.Compare(text[a.start], text[b.start])
	})
	var buf [128]byte
	b := buf[:0]
	for _, e := range extensions {
		if len(b) > 0 {
			b = append(b, '-')
		}
		b = append(b, text[e.start:e.end]...)
	}
	if private < len(p.subtags) {
		if len(b) > 0 {
			b = append(b, '-')
		}
		b = appendJoined(b, p.subtags[private:])
	}
	// The extensions of en_US_POSIX aren't in the input.
	if string(b) == "u-va-posix" {
		return "u-va-posix", SyntaxError{}
	}
	return stringFrom(*p.src, b), SyntaxError{}
}

// uExtension parses the attributes and keywords of a u extension
// and appends the extension to b in canonical form. If posix is true,
// it adds the keyword va-posix, unless the extension has a va keyword.
func (p *parser) uExtension(b []byte, posix bool) ([]byte, SyntaxError) {
	var attributesBuf [8]string
	attributes := attributesBuf[:0]
	for len(p.peek()) >= 3 {
		attributes = append(attributes, p.next())
	}
	var keywordsBuf [8]field
	keywords := keywordsBuf[:0]
	for len(p.peek()) == 2 {
		key := p.peek()
		if !isAlpha(key[1:]) {
			return nil, SyntaxError{kind: syntaxUKey, subtag: key, lower: true}
		}
		p.i++
		key = keyCodes.canonical(key)
		if hasKey(keywords, key) {
			return nil, SyntaxError{kind: syntaxRepeatedKey, subtag: key}
		}
		keywords = append(keywords, field{key, p.value(key)})
	}
	if posix && !hasKey(keywords, "va") {
		keywords = append(keywords, field{"va", "posix"})
	}
	b = append(b, 'u')
	slices.Sort(attributes)
	for _, a := range attributes {
		b = append(append(b, '-'), a...)
	}
	for i, f := range keywords {
		f.value = canonicalValue(&uValueAliases, f)
		if f.key == "rg" || f.key == "sd" {
			if r, ok := replacement(&subdivisionAliases, f.value); ok {
				f.value = r
			}
		}
		if f.value == "true" {
			f.value = ""
		}
		keywords[i] = f
	}
	return appendFields(b, keywords), SyntaxError{}
}

// tExtension parses the language and fields of a t extension
// and appends the extension to b in canonical form.
// TR35 prints the syntax of a field value as alphanum{3,8} (sep alphanum{3,8})+,
// but its examples, such as en-t-hi-h0-hybrid, follow RFC 6497,
// which defines a value as one or more subtags.
func (p *parser) tExtension(b []byte) ([]byte, SyntaxError) {
	b = append(b, 't')
	if isLanguage(p.peek()) {
		var id languageID
		if err := p.languageID(&id); !err.IsZero() {
			return nil, err
		}
		canonicalizeID(&id)
		b = append(b, '-')
		start := len(b)
		b = id.appendText(b)
		// A t extension has no uppercase subtags.
		for i := start; i < len(b); i++ {
			if 'A' <= b[i] && b[i] <= 'Z' {
				b[i] += 'a' - 'A'
			}
		}
	}
	var fieldsBuf [8]field
	fields := fieldsBuf[:0]
	for len(p.peek()) == 2 {
		key := p.peek()
		if !isAlpha(key[:1]) || !isDigit(key[1:]) {
			return nil, SyntaxError{kind: syntaxTKey, subtag: key, lower: true}
		}
		p.i++
		key = keyCodes.canonical(key)
		if hasKey(fields, key) {
			return nil, SyntaxError{kind: syntaxRepeatedKey, subtag: key}
		}
		f := field{key, p.value(key)}
		if f.value == "" {
			return nil, SyntaxError{kind: syntaxKeyWithoutValue, subtag: key}
		}
		f.value = canonicalValue(&tValueAliases, f)
		fields = append(fields, f)
	}
	return appendFields(b, fields), SyntaxError{}
}

// value parses the subtags of a value of key, which have 3 to 8 characters,
// and returns them in lowercase, joined by "-".
func (p *parser) value(key string) string {
	start := p.i
	for len(p.peek()) >= 3 {
		p.i++
	}
	var buf [64]byte
	b := appendJoined(buf[:0], p.subtags[start:p.i])
	if s, ok := substring(*p.src, b); ok {
		return s
	}
	// The value isn't in the input in lowercase, joined by "-".
	if k, ok := phash.Find(&keyIDs, key); ok {
		if i, ok := keys[k].find(string(b)); ok {
			return keys[k].value(i)
		}
	}
	return string(b)
}

// hasKey and appendFields don't call slices.ContainsFunc and slices.SortFunc:
// the compiler can't tell that the functions they call don't keep their fields,
// so it would allocate the subtags that parse holds on the heap.

func hasKey(fields []field, key string) bool {
	for _, f := range fields {
		if f.key == key {
			return true
		}
	}
	return false
}

// canonicalValue returns the canonical value of f. aliases maps a key
// and an alias or a deprecated value, joined by "-", to the canonical value.
func canonicalValue(aliases *aliasTable, f field) string {
	var buf [64]byte
	alias := append(append(append(buf[:0], f.key...), '-'), f.value...)
	if r, ok := replacement(aliases, alias); ok {
		return r
	}
	return f.value
}

// appendFields appends the fields to b, sorted by their keys.
func appendFields(b []byte, fields []field) []byte {
	for i := 1; i < len(fields); i++ {
		for j := i; j > 0 && fields[j].key < fields[j-1].key; j-- {
			fields[j], fields[j-1] = fields[j-1], fields[j]
		}
	}
	for _, f := range fields {
		b = append(append(b, '-'), f.key...)
		if f.value != "" {
			b = append(append(b, '-'), f.value...)
		}
	}
	return b
}

// appendJoined appends subtags to b in lowercase, joined by "-".
func appendJoined(b []byte, subtags []string) []byte {
	for i, s := range subtags {
		if i > 0 {
			b = append(b, '-')
		}
		for j := range len(s) {
			c := s[j]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			b = append(b, c)
		}
	}
	return b
}

// stringFrom returns b as a string. If s contains b, it returns a substring of s
// and doesn't allocate.
func stringFrom(s string, b []byte) string {
	if sub, ok := substring(s, b); ok {
		return sub
	}
	return string(b)
}

// substring returns the substring of s that equals b and reports whether s contains b.
func substring(s string, b []byte) (string, bool) {
	for i := 0; i+len(b) <= len(s); i++ {
		if s[i:i+len(b)] == string(b) {
			return s[i : i+len(b)], true
		}
	}
	return "", false
}

// lower returns s in lowercase. It allocates only if s has uppercase letters
// and more than one byte: Go has a static string for each byte.
func lower(s string) string {
	var buf [8]byte
	b := appendJoined(buf[:0], []string{s})
	if string(b) == s {
		return s
	}
	return string(b)
}

// title returns s with its first letter in uppercase and the others in lowercase,
// as in the script subtag Latn.
func title(s string) string {
	first, rest := strings.ToUpper(s[:1]), strings.ToLower(s[1:])
	if first == s[:1] && rest == s[1:] {
		return s
	}
	return first + rest
}

// isLanguage reports whether s is a language subtag: 2, 3 or 5 to 8 letters.
func isLanguage(s string) bool {
	return isAlpha(s) && (2 <= len(s) && len(s) <= 3 || 5 <= len(s) && len(s) <= 8)
}

// isVariant reports whether the subtag s is a variant subtag:
// 5 to 8 characters, or a digit followed by 3 characters.
func isVariant(s string) bool {
	return 5 <= len(s) && len(s) <= 8 || len(s) == 4 && isDigit(s[:1])
}

// isAlpha reports whether s has only letters, in either case.
func isAlpha(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < 'a' || 'z' < c) && (c < 'A' || 'Z' < c) {
			return false
		}
	}
	return s != ""
}

func isDigit(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || '9' < s[i] {
			return false
		}
	}
	return s != ""
}
