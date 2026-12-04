package locale

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/romshark/cldr/internal/test"
)

// TestValidate ensures that Validate accepts valid tags.
func TestValidate(t *testing.T) {
	f := func(t *testing.T, input string) {
		t.Helper()
		test.RequireNoErr(t, MustParse(input).Validate(), "%s", input)
	}

	f(t, "und")
	f(t, "en")
	f(t, "en-US")
	f(t, "es-419")
	f(t, "zh-Hant-TW")
	f(t, "sl-rozaj-biske-1994")
	f(t, "und-Latn")

	// Every status of the validity data is valid: special, unknown, macroregion,
	// deprecated, private_use and reserved.
	f(t, "mul")
	f(t, "en-Zzzz-ZZ")
	f(t, "en-EU")
	f(t, "en-Qaai")
	f(t, "qaa-Qaaa-XC")
	f(t, "en-AA")
	f(t, "hy-arevela")

	// The examples of TR35.
	f(t, "en-u-ca-islamic-umalqura")
	f(t, "en-US-u-sd-usca")
	f(t, "en-u-sd-usca")
	f(t, "en-u-sd-gbsct")
	f(t, "en-GB-u-rg-uszzzz")
	f(t, "en-u-vt-00a0")
	f(t, "en-u-vt-300b")
	f(t, "en-u-vt-10d40c")
	f(t, "en-u-vt-00c1-00e1")
	f(t, "en-u-vt-0061-0061")
	f(t, "en-u-dx-thai-laoo")
	f(t, "en-u-kr-latn-digit")
	f(t, "en-u-kr-others-digit")
	f(t, "en-u-kr-arab-cyrl-others-symbol")
	f(t, "en-u-kr-zzzz")
	f(t, "hi-t-en-h0-hybrid")
	f(t, "und-Latn-t-und-cyrl-m0-ungegn")

	// Keys and their values.
	f(t, "de-u-co-phonebk")
	f(t, "en-u-ca-islamic")
	f(t, "en-u-ca-gregory-nu-latn")
	f(t, "en-u-cu-usd-tz-usnyc")
	f(t, "en-u-kn")
	f(t, "en-u-kn-false")
	f(t, "en-u-kh")
	f(t, "en-US-u-va-posix")
	f(t, "en-u-rg-usca")
	f(t, "en-u-sd-cz110")
	f(t, "en-u-rg-axzzzz")
	f(t, "en-t-k0-windows")
	f(t, "en-t-x0-any-private-use")
	f(t, "en-t-x0-abc-abc")
	f(t, "en-t-sr-latn-rs-1994")

	// Private use.
	f(t, "en-x-abc")
	f(t, "i-enochian")
	f(t, "en-t-ja-u-ca-gregory-x-u-a")
}

// TestValidateErr ensures that Validate and ValidityError reject invalid tags
// and name the invalid subtag.
func TestValidateErr(t *testing.T) {
	f := func(t *testing.T, input, expect string) {
		t.Helper()
		tag := MustParse(input)
		expect = `locale: validating "` + tag.String() + `": ` + expect
		err := tag.Validate()
		var validityErr ValidityError
		test.RequireTrue(t, errors.As(err, &validityErr), "%s", input)
		test.RequireEqual(t, expect, err.Error(), "%s", input)
		validityErr = tag.ValidityError()
		test.RequireFalse(t, validityErr.IsZero(), "%s", input)
		test.RequireEqual(t, expect, validityErr.Error(), "%s", input)
	}

	f(t, "xx", `invalid language "xx"`)
	f(t, "en-Abcd", `invalid script "Abcd"`)
	f(t, "en-YY", `invalid region "YY"`)
	f(t, "en-123", `invalid region "123"`)
	f(t, "en-1994-abcde", `invalid variant "abcde"`)

	// The examples of TR35.
	f(t, "en-u-ca-gregory-japanese", `invalid value "gregory-japanese" of key "ca"`)
	f(t, "en-u-sd-ussct", `invalid value "ussct" of key "sd"`)
	f(t, "en-CA-u-sd-gbsct", `invalid value "gbsct" of key "sd" for region "CA"`)
	f(t, "en-u-vt-0a0", `invalid value "0a0" of key "vt"`)
	f(t, "en-u-vt-u060c", `invalid value "u060c" of key "vt"`)
	f(t, "en-u-vt-110000", `invalid value "110000" of key "vt"`)

	// The t extension.
	f(t, "en-t-xx", `invalid language "xx" in the t extension`)
	f(t, "en-t-en-Abcd", `invalid script "Abcd" in the t extension`)
	f(t, "en-t-k0-osx-extended", `invalid value "osx-extended" of key "k0"`)
	f(t, "en-t-k0-true", `invalid value "true" of key "k0"`)
	f(t, "en-t-a0-abc", `invalid key "a0"`)

	// The u extension.
	f(t, "en-u-attr", `invalid attribute "attr"`)
	f(t, "en-u-zz-abc", `invalid key "zz"`)
	f(t, "en-u-ca", `invalid empty value of key "ca"`)
	f(t, "en-u-ca-umalqura", `invalid value "umalqura" of key "ca"`)
	f(t, "en-u-ca-islamic-civil-tbla", `invalid value "islamic-civil-tbla" of key "ca"`)
	f(t, "en-u-co-phonebk-pinyin", `invalid value "phonebk-pinyin" of key "co"`)
	f(t, "en-u-kr-latn-latn", `invalid value "latn-latn" of key "kr"`)
	f(t, "en-u-kr-zzzz-others", `invalid value "zzzz-others" of key "kr"`)
	f(t, "en-u-kr-zyyy", `invalid value "zyyy" of key "kr"`)
	f(t, "en-u-kr-zinh", `invalid value "zinh" of key "kr"`)
	f(t, "en-u-dx-abcd", `invalid value "abcd" of key "dx"`)
	f(t, "en-u-dx-thai-thai", `invalid value "thai-thai" of key "dx"`)
	f(t, "en-u-rg-gbzzzz-usca", `invalid value "gbzzzz-usca" of key "rg"`)
	// The deprecated cz110 is a value of sd, but not of rg.
	f(t, "en-u-rg-cz110", `invalid value "cz110" of key "rg"`)
	f(t, "en-u-sd-uszzzz", `invalid value "uszzzz" of key "sd"`)
	f(t, "en-419-u-sd-usca", `invalid value "usca" of key "sd" for region "419"`)
	// Parse replaces the deprecated fi01 with axzzzz, which isn't a value of sd.
	f(t, "en-u-sd-fi01", `invalid value "axzzzz" of key "sd"`)

	// Other extensions.
	f(t, "en-a-aa", `invalid extension "a"`)
	f(t, "en-a-aa-z-zz", `invalid extension "a"`)
}

// TestValidityErrorZero ensures that a valid tag has a zero ValidityError
// and that Validate returns nil for it.
func TestValidityErrorZero(t *testing.T) {
	tag := MustParse("en-US-u-ca-gregory")
	test.RequireTrue(t, tag.ValidityError().IsZero())
	test.RequireTrue(t, tag.Validate() == nil)
	test.RequireEqual(t, "locale: valid", ValidityError{}.Error())
}

// TestCodeSet ensures that codeSet matches whole codes, ignoring case.
func TestCodeSet(t *testing.T) {
	s := codeSet{width: 3, codes: "aa abcac b  "}
	for _, code := range []string{"aa", "abc", "ac", "b", "AA", "aBc"} {
		test.RequireTrue(t, s.contains(code), "%q", code)
	}
	for _, code := range []string{"", "a", "ab", "abd", "aaa", "c", "abcd", "a-c"} {
		test.RequireFalse(t, s.contains(code), "%q", code)
	}
	test.RequireFalse(t, codeSet{}.contains("a"))
}

// TestCodeSetCanonical ensures that canonical returns a code in the case of the set
// and allocates only if the set lacks the code and the code isn't in that case.
func TestCodeSetCanonical(t *testing.T) {
	scripts := codeSet{width: 4, upper: 1, codes: "HantLatn"}
	regions := codeSet{width: 3, upper: 3, codes: "419DE US "}
	// f checks that canonical returns expect and allocates allocs times.
	f := func(t *testing.T, s codeSet, code, expect string, allocs float64) {
		t.Helper()
		test.RequireEqual(t, expect, s.canonical(code), "%q", code)
		test.RequireEqual(t,
			allocs,
			testing.AllocsPerRun(100, func() { _ = s.canonical(code) }),
			"%q", code)
	}

	f(t, scripts, "Latn", "Latn", 0)
	f(t, scripts, "latn", "Latn", 0)
	f(t, scripts, "LATN", "Latn", 0)
	f(t, scripts, "Cyrl", "Cyrl", 0)
	f(t, scripts, "cyrl", "Cyrl", 1)
	f(t, regions, "us", "US", 0)
	f(t, regions, "419", "419", 0)
	f(t, regions, "YY", "YY", 0)
	f(t, regions, "yy", "YY", 1)
	f(t, scripts, "", "", 0)
}

// TestIsCodePoint ensures that isCodePoint agrees with strconv.ParseUint,
// which it replaces.
func TestIsCodePoint(t *testing.T) {
	for _, v := range []string{
		"", "0", "061", "0061", "00e1", "00E1", "aBcD", "10ffff", "10FFFF", "110000",
		"fffff", "1000000", "0x61", "+061", "-061", "00g1", "00_1", "u060c",
	} {
		n, err := strconv.ParseUint(v, 16, 32)
		expect := len(v) >= 4 && len(v) <= 6 && err == nil && n <= 0x10FFFF
		test.RequireEqual(t, expect, isCodePoint(v), "%q", v)
	}
}

// TestValidateReplacements ensures that the replacements of CLDR aliases are valid.
func TestValidateReplacements(t *testing.T) {
	// CLDR 49 replaces these subdivisions with codes that its validity data
	// doesn't list. The code of Inner Mongolia is cnnm.
	broken := map[string]bool{"cn15": true, "cz611": true}
	for _, r := range aliasRules {
		regions := r.regions
		if regions == nil {
			regions = []string{r.to.region}
		}
		for _, region := range regions {
			to := r.to
			to.region = region
			test.RequireTrue(t, validateID(to).IsZero(), "%+v", to)
		}
	}
	for k, v := range uValueAliases {
		key, _, _ := strings.Cut(k, "-")
		test.RequireTrue(t, validateField(field{key, v}).IsZero(), "%s: %s", k, v)
	}
	for k, v := range tValueAliases {
		key, _, _ := strings.Cut(k, "-")
		test.RequireTrue(t, validateField(field{key, v}).IsZero(), "%s: %s", k, v)
	}
	for k, v := range subdivisionAliases {
		// Some replacements, such as cz110 of cz10a, are deprecated,
		// so they are values of sd but not of rg.
		valid := validateField(field{"rg", v}).IsZero() ||
			validateField(field{"sd", v}).IsZero()
		test.RequireEqual(t, !broken[k], valid, "%s: %s", k, v)
	}
	for k, r := range legacyAliases {
		test.RequireNoErr(t, MustParse(r).Validate(), "%s: %s", k, r)
	}
}

// TestValidateAllocs ensures that ValidityError doesn't allocate
// and that Validate allocates only the error of an invalid tag.
func TestValidateAllocs(t *testing.T) {
	// f checks that Validate allocates expect times.
	f := func(t *testing.T, input string, expect float64) {
		t.Helper()
		tag := MustParse(input)
		allocs := testing.AllocsPerRun(100, func() { _ = tag.Validate() })
		test.RequireEqual(t, expect, allocs, "%s", input)
		allocs = testing.AllocsPerRun(100, func() { _ = tag.ValidityError() })
		test.RequireEqual(t, 0.0, allocs, "%s", input)
	}

	f(t, "en", 0)
	f(t, "sl-rozaj-biske-1994", 0)
	f(t, "en-US-u-ca-gregory-nu-latn", 0)
	f(t, "en-US-u-sd-usca", 0)
	f(t, "en-u-kr-arab-cyrl-others-symbol", 0)
	f(t, "en-u-vt-00c1-00e1", 0)
	f(t, "und-Latn-t-und-cyrl-us-m0-ungegn", 0)
	f(t, "en-t-ja-u-ca-gregory-x-u-a", 0)

	f(t, "en-YY", 1)
	f(t, "en-t-en-Abcd", 1)
	f(t, "en-u-vt-u060c", 1)
	f(t, "en-CA-u-sd-gbsct", 1)
	f(t, "en-u-ca", 1)
	f(t, "en-a-aa", 1)
}

// BenchmarkValidityError measures Tag.ValidityError.
func BenchmarkValidityError(b *testing.B) {
	for _, s := range [...]string{
		"en", "zh-Hant-TW", "sl-rozaj-biske-1994", "en-US-u-ca-gregory-nu-latn",
		"en-u-ca-islamic-umalqura-tz-usnyc", "en-US-u-sd-usca",
		"und-Latn-t-und-cyrl-m0-ungegn", "en-YY",
	} {
		tag := MustParse(s)
		b.Run(s, func(b *testing.B) {
			for b.Loop() {
				_ = tag.ValidityError()
			}
		})
	}
}
