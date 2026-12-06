package main

import (
	"encoding/xml"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// cldrCollations holds the collations of the XML files of CLDR.
type cldrCollations struct {
	// rules maps locales such as zh_Hant to their collation types and rules.
	rules map[string]map[string]string
	// defaults maps locales to their defaultCollation.
	defaults map[string]string
}

type ldmlCollations struct {
	Collations struct {
		Default    string `xml:"defaultCollation"`
		Collations []struct {
			Type  string `xml:"type,attr"`
			Alt   string `xml:"alt,attr"`
			Draft string `xml:"draft,attr"`
			Rules string `xml:"cr"`
		} `xml:"collation"`
	} `xml:"collations"`
}

// loadCLDR reads the XML files of dir in fsys. Like ICU, it skips the
// collations with alt="proposed" and those with draft="provisional" or
// draft="unconfirmed", and prefers those with alt="short".
func loadCLDR(fsys fs.FS, dir string) (*cldrCollations, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	c := &cldrCollations{
		rules:    make(map[string]map[string]string),
		defaults: make(map[string]string),
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var ldml ldmlCollations
		if err := xml.Unmarshal(data, &ldml); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		locale := strings.TrimSuffix(name, ".xml")
		if d := ldml.Collations.Default; d != "" {
			c.defaults[locale] = d
		}
		types := make(map[string]string)
		short := make(map[string]bool)
		for _, col := range ldml.Collations.Collations {
			switch {
			case col.Alt != "" && col.Alt != "short",
				col.Draft == "provisional", col.Draft == "unconfirmed",
				short[col.Type] && col.Alt == "":
				continue
			}
			rules, err := unescapeRules(col.Rules)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", name, col.Type, err)
			}
			types[col.Type] = rules
			short[col.Type] = col.Alt == "short"
		}
		if len(types) > 0 {
			c.rules[locale] = types
		}
	}
	return c, nil
}

// unescapeRules replaces the escapes \uXXXX, \UXXXXXXXX and \\ of CLDR,
// as ICU's conversion of CLDR does.
func unescapeRules(s string) (string, error) {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '\\')
		if i < 0 || i+1 == len(s) {
			b.WriteString(s)
			return b.String(), nil
		}
		b.WriteString(s[:i])
		n := 0
		switch s[i+1] {
		case 'u':
			n = 4
		case 'U':
			n = 8
		case '\\':
			b.WriteByte('\\')
			s = s[i+2:]
			continue
		default:
			b.WriteByte('\\')
			s = s[i+1:]
			continue
		}
		if i+2+n > len(s) {
			return "", fmt.Errorf("invalid escape %q", s[i:])
		}
		v, err := strconv.ParseUint(s[i+2:i+2+n], 16, 32)
		if err != nil {
			return "", fmt.Errorf("invalid escape %q", s[i:i+2+n])
		}
		b.WriteRune(rune(v))
		s = s[i+2+n:]
	}
}

// collationParent returns the parent of a locale for collation, or "" for root.
func collationParent(locale string) string {
	switch locale {
	case "root":
		return ""
	case "nb", "nn":
		// The explicit parent locales of CLDR apply to the locales that have
		// collation files, as in ICU.
		return "no"
	case "yue", "yue_Hant":
		return "zh_Hant"
	case "yue_CN", "yue_Hans", "yue_Hans_CN":
		return "zh_Hans"
	}
	if parent, _, ok := strings.CutLast(locale, "_"); ok {
		return parent
	}
	return "root"
}

// lookupRules returns the rules of a collation type of a locale or its
// parents, as CollationLoader::loadRules does.
func (c *cldrCollations) lookupRules(locale, typ string) (string, error) {
	for l := locale; l != ""; l = collationParent(l) {
		if rules, ok := c.rules[l][typ]; ok {
			return rules, nil
		}
	}
	return "", fmt.Errorf("no collation %s for %s", typ, locale)
}
