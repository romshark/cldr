// patterns.cpp writes the test data of TestPatterns with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/patterns patterns.cpp
//	/tmp/patterns > patterns.txt
//
// It makes formats as MessageFormat does for arguments such as {n, number, #,##0.00}:
// NumberFormat::createInstance, then DecimalFormat::applyPattern.

#include <unicode/decimfmt.h>
#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/numfmt.h>
#include <unicode/plurrule.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// Locales with other symbols, digits, currencies or plural rules.
// Each comes after its parents by truncation.
static const std::vector<std::string> locales = {
    "und", "ar", "ar-EG", "ar-EG-u-nu-latn", "bn", "de", "de-AT", "de-CH", "en", "en-IN",
    "en-US", "en-US-u-cu-eur", "es", "es-419", "es-MX", "fa", "fr", "fr-CH", "he", "hi",
    "ja", "ja-JP", "pt", "pt-CV", "pt-PT", "sv", "zh", "zh-u-nu-hanidec",
};

// Locales with other digits, separators and currencies, for the patterns whose formats
// differ little by locale.
static const std::vector<std::string> fewLocales = {"ar-EG", "de-CH", "en", "en-US", "pt-CV"};

// The features of patterns, and patterns that ICU rejects.
static const std::vector<std::string> features = {
    // Digits.
    "", "#", "0", "00", "000", "0.0", "#,##0", "#,##0.00", "#,##0.###", "0.0#", "#.##",
    ".##", ".00", ".", "0.", "#,##0.", ";", "0;",
    std::string(25, '0'), std::string(1000, '0'), "0." + std::string(25, '0'),
    "#,##0." + std::string(25, '#'),
    // Grouping.
    "#,##,##0", ",##0", "#,#0", ",#,##0", "#,##,##,##0.00", "#,###,##0",
    // Percent and permille.
    "0%", "#,##0.0%", "%0", "0‰", "0 '%'", "% ‰ 0", "‰ % 0", "0;0%", "0%;0",
    // Currencies.
    "¤#,##0.00", "#,##0.00 ¤", "¤ #,##0.00", "¤¤#,##0.00", "#,##0.00 ¤¤", "¤¤¤¤#,##0.00",
    "¤¤¤¤¤¤0", "¤#,##0", "¤#,##0.00;(¤#,##0.00)", "#,##0.00 ¤;-#,##0.00 ¤", "0¤00",
    "#,##0¤00", "0¤", "0;¤0", "'¤'0", "¤@@", "¤0.00E0",
    // Currency names, by the plural category of the number as written.
    "#,##0 ¤¤¤", "¤¤¤ #,##0.00", "¤¤¤#,##0", "#,##0¤¤¤", "#,##0 ¤¤¤;(#,##0 ¤¤¤)",
    "#,##0 ¤¤¤;(#,##0)", "¤¤¤ 0 ¤¤¤", "0¤00 ¤¤¤", "0E0 ¤¤¤", "0.00E0 ¤¤¤", "0% ¤¤¤",
    "@@ ¤¤¤", "#,##0.05 ¤¤¤", "'¤¤¤' 0",
    // Negative subpatterns.
    "#,##0.00;(#,##0.00)", "#,##0;#,##0-", "0;0", "#;-#", "0;x0x", "-0;0", "0;--0",
    "0;+0", "#,##0.##;#", "#,##0.##;# 'neg'", "0;-0", "0;0.000E0",
    // Signs.
    "+0", "0+", "-0", "0-", "~0", "'-'0", "'+'0", "+0;-0", "+0;+0",
    // Quotes and literals.
    "'#'0", "''0", "0 'o''clock'", "'a''b'0", "a", "'a'", "E0", "0 'pcs'", "'", "''",
    "0E", "0E+",
    // Rounding increments.
    "0.05", "#,##0.05", "0.50", "#,##5", "#,#50", "1.5", "0.25", "#,##0.0025", "05",
    "#,##0.10", "0.0000000000000000000005", "1", "0.5E0", "1234567.5",
    // Significant digits.
    "@", "@@@", "@@#", "@##", "#,@@#", "#@", "@@.##", std::string(20, '@'),
    // Scientific notation.
    "0.###E0", "##0.##E0", "###E0", "#E0", "##E0", "00.###E0", "000.00E0", ".00E0",
    "0E+00", "0E00", "0.0##E+00", "@@E0", "@@#E+00", "#0.##E0", "#00.##E0", "#.##E0",
    "#########0.00E0", "000000000.##E0", "0000000000.##E0", "0E0%", "0.00E0;(0.00E0)",
    // Padding.
    "*x#,##0", "#,##0*x", "*x0", "$*x#,##0", "#,##0*x'kg'", "#,##0'kg'*x", "*''#,##0",
    "*'ab'#,##0", "*€#,##0", "*😀#,##0", "*x#,##0.00;(#,##0.00)",
    "(*x#,##0.00);(#,##0.00)", "*x###0;(*y###0)", "0;*x0", "*x¤#,##0", "¤*x#,##0",
    "¤¤*x#,##0", "*x¤¤#,##0", "#,##0*x¤¤", "*0¤¤###0", "*x0.00E0", "*x#,##0%",
    // Invalid patterns.
    "#,##0,", "#,,##0", "0#", "0.#0", "@0", "0@", "@#@", "#,##0E0", "*", "0*", "*x*y0",
    "'abc", "0'abc", "0;0;0", "0 # 0", "a1b#", "0.0.0", "0E0.0", "0,##0", "##,##0.0#,#",
    "0 ¤ 0", "0;0'", "0;*", "0;#,##0,", ";0;", "0;0 # 0", "*x0;*y", "0E0E0",
};

// The patterns whose formats differ by locale.
static const std::vector<std::string> patterns = {
    "", "#,##0.###", "#,##0.00;(#,##0.00)", "0%", "#,##0‰", "¤#,##0.00", "#,##0.00 ¤",
    "¤¤ #,##0.00", "0.###E0", "+0", "~0", "0¤00", "*x¤#,##0", "#,##0.00 ¤¤¤",
    "*x#,##0 ¤¤¤",
};

// The patterns whose data is most specific to each locale: the currency with its
// symbol, name and separators, and the plural rules.
static const std::vector<std::string> sweep = {"#,##0.00 ¤", "#,##0 ¤¤¤"};

// Zeros, negatives, rounding ties, a large number, and the special values.
static const char* const numbers[] = {
    "0", "-0", "1", "-1", "2.5", "0.125", "0.012345", "-1234.5678", "999.95",
    "12345678.9", "1e21", "NaN", "-inf",
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// formats returns the format of each number in the locale by the pattern, and its
// plural category, separated by tabs, or the error of the pattern.
static std::string formats(const std::string& tag, const std::string& pattern) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    LocalPointer<NumberFormat> nf(NumberFormat::createInstance(loc, status));
    LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
    auto* df = dynamic_cast<DecimalFormat*>(nf.getAlias());
    if (U_FAILURE(status) || df == nullptr) {
        std::cerr << tag << " " << pattern << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    UParseError parseError;
    df->applyPattern(UnicodeString::fromUTF8(pattern), parseError, status);
    if (U_FAILURE(status)) {
        return std::string("\tERROR ") + u_errorName(status);
    }
    const LocalizedNumberFormatter* f = df->toNumberFormatter(status);
    std::string line;
    for (const char* n : numbers) {
        UnicodeString s;
        df->format(std::stod(n), s);
        FormattedNumber r = f->formatDouble(std::stod(n), status);
        line += "\t" + utf8(s) + "\t" + utf8(rules->select(r, status));
    }
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << pattern << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    return line;
}

// write writes a line for each locale and pattern, except for the locales in skip
// and the lines that a locale shares with its parent by truncation.
static void write(const std::vector<std::string>& tags,
                  const std::vector<std::string>& patterns,
                  const std::set<std::string>& skip = {}) {
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const std::string& tag : tags) {
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (const std::string& pattern : patterns) {
            std::string line = formats(tag, pattern);
            lines[tag][pattern] = line;
            if (skip.count(tag) == 0 && (parent.empty() || lines[parent][pattern] != line)) {
                std::cout << tag << "\t" << pattern << line << "\n";
            }
        }
    }
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The formats of numbers by patterns in ICU " U_ICU_VERSION ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/patterns > patterns.txt\n"
                 "#\n"
                 "# Each line holds a locale and a pattern, then the format and plural\n"
                 "# category of each of the numbers";
    for (const char* n : numbers) {
        std::cout << " " << n;
    }
    std::cout << ",\n"
                 "# or ERROR and the error of ICU for an invalid pattern.\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";

    write(fewLocales, features);
    write(locales, patterns);
    // Every locale of ICU, sorted, so that parents come first.
    std::set<std::string> all;
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    for (int32_t i = 0; i < count; i++) {
        all.insert(available[i].toLanguageTag<std::string>(status));
    }
    all.insert("und");
    write(std::vector<std::string>(all.begin(), all.end()), sweep,
          std::set<std::string>(locales.begin(), locales.end()));
    return U_FAILURE(status) ? 1 : 0;
}
