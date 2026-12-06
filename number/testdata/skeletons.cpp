// skeletons.cpp writes the test data of TestSkeletons with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/skeletons skeletons.cpp
//	/tmp/skeletons > skeletons.txt

#include <unicode/locid.h>
#include <unicode/numberformatter.h>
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

// Locales with other symbols, digits, grouping, patterns or plural rules.
// Each comes after its parents by truncation.
static const std::vector<std::string> locales = {
    "und", "ar", "ar-EG", "bn", "de", "de-CH", "en", "en-IN", "es", "es-419", "fa",
    "fr", "fr-CH", "he", "hi", "ja", "ko", "lt", "my", "pl", "pt-PT", "ru", "sw",
    "tr", "zh", "zh-Hant",
};

// Locales with other digits, grouping and symbols, for the skeletons whose
// formats differ little by locale.
static const std::vector<std::string> fewLocales = {"ar-EG", "de-CH", "en", "en-IN", "es"};

// Every option of every stem that package number supports whose formats differ
// little by locale, alone and combined.
static const std::vector<std::string> features = {
    // Notation.
    "scientific/+ee", "scientific/sign-always", "engineering/*eee", "E0", "E+!00",
    "EE0", "notation-simple",
    // Precision.
    "precision-integer", ".", ".00", ".00*", ".0#", ".##", "@@@", "@@#", "@@*", "@#",
    ".00/@@@*", ".##/@##", ".00/@@@r", ".00/@@@s", ".##/@@@+", ".00/w", "@@@/w",
    "precision-unlimited", "precision-increment/0.05", "precision-increment/5",
    "precision-increment/0.50", "precision-increment/2.5", "precision-increment/0.05/w",
    "precision-currency-standard", "precision-currency-cash",
    // Rounding modes.
    ". rounding-mode-ceiling", ". rounding-mode-floor", ". rounding-mode-down",
    ". rounding-mode-up", ". rounding-mode-half-even", ". rounding-mode-half-down",
    ". rounding-mode-half-up", ". rounding-mode-half-odd",
    ". rounding-mode-half-ceiling", ". rounding-mode-half-floor",
    "precision-increment/0.05 rounding-mode-up", "@@ rounding-mode-floor",
    // Integer width.
    "integer-width/*000", "integer-width/##0", "integer-width/00", "integer-width/+00",
    "integer-width-trunc", "000", "integer-width/##0 .00",
    // Scale.
    "scale/100", "scale/0.5", "scale/1E3", "scale/-1", "%x100",
    // Decimal separator.
    "decimal-always", "decimal-auto", ". decimal-always",
    // Combinations.
    "compact-short .00", "compact-short @@@", "compact-long precision-integer",
    "compact-short group-on-aligned", "compact-short ,_",
    "compact-long @@# rounding-mode-floor", "compact-short integer-width/*000",
    "scientific .00", "engineering @@#", "scientific/*ee .0 sign-always",
    "scientific integer-width/*00", "percent scale/0.01",
    "sign-accounting-except-zero .00", "group-min2 integer-width/*00000",
    "decimal-always precision-integer", "decimal-always compact-short",
    "integer-width-trunc .0 scale/0.001",
};

// The options whose formats differ by locale, alone and combined.
static const std::vector<std::string> skeletons = {
    // Notation.
    "", "compact-short", "compact-long", "K", "KK", "scientific", "engineering",
    // Grouping.
    "group-off", "group-min2", "group-auto", "group-on-aligned", "group-thousands",
    ",_", ",?", ",!",
    // Sign display.
    "sign-auto", "sign-always", "sign-never", "sign-accounting", "sign-accounting-always",
    "sign-except-zero", "sign-accounting-except-zero", "sign-negative",
    "sign-accounting-negative", "+!", "+_", "()", "()!", "+?", "()?", "+-", "()-",
    // Units without names.
    "percent", "permille", "%", "percent .0", "percent sign-always", "permille .0#",
    "base-unit", "measure-unit/concentr-percent", "measure-unit/concentr-permille",
    // Currencies.
    "currency/EUR", "currency/JPY", "currency/USD", "currency/CHF", "currency/BHD",
    "currency/USD unit-width-narrow", "currency/EUR unit-width-iso-code",
    "currency/EUR unit-width-hidden", "currency/TWD unit-width-formal",
    "currency/TRY unit-width-variant", "currency/SAR unit-width-variant",
    "currency/CHF precision-currency-cash", "currency/DKK precision-currency-cash",
    "currency/EUR sign-accounting", "currency/EUR sign-accounting-always",
    "currency/EUR sign-accounting-except-zero", "currency/USD sign-always",
    "currency/USD .", "currency/USD @@@", "currency/EUR precision-integer",
    "currency/EUR compact-short", "currency/EUR compact-long", "currency/USD K",
    "currency/EUR scientific", "currency/EUR sign-accounting compact-short",
    "currency/EUR unit-width-iso-code compact-short", "currency/EUR scale/100",
    "currency/USD group-off", "currency/USD unit-width-narrow sign-accounting",
    // Numbering systems.
    "numbering-system/arab", "numbering-system/thai", "numbering-system/latn",
    "latin", "numbering-system/hanidec", "numbering-system/arabext percent",
    "numbering-system/arab currency/EUR", "numbering-system/deva compact-short",
    // Combinations.
    "compact-short sign-always", "percent compact-short", "percent scientific",
    "permille sign-accounting",
};

// The skeletons whose data is most specific to each locale: the compact patterns,
// the accounting and percent formats, and the plural rules.
static const std::vector<std::string> sweep = {
    "compact-short", "compact-long", "currency/EUR compact-short",
    "currency/EUR sign-accounting", "percent",
};

// Zeros, negatives, rounding ties, rollovers in compact notation, a large number,
// and the special values.
static const char* const numbers[] = {
    "0", "-0", "1", "-1", "2.5", "0.012345", "-1234.5678", "999.95", "12345678.9",
    "1e21", "NaN", "-inf",
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// formats returns the format of each number in the locale by the skeleton,
// and its plural category, separated by tabs.
static std::string formats(const std::string& tag, const std::string& skeleton) {
    UErrorCode status = U_ZERO_ERROR;
    UParseError parseError;
    Locale loc = Locale::forLanguageTag(tag, status);
    LocalizedNumberFormatter f =
        NumberFormatter::forSkeleton(UnicodeString::fromUTF8(skeleton), parseError, status)
            .locale(loc);
    LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << skeleton << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    std::string line;
    for (const char* n : numbers) {
        FormattedNumber r = f.formatDouble(std::stod(n), status);
        line += "\t" + utf8(r.toTempString(status)) + "\t" +
                utf8(rules->select(r, status));
    }
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << skeleton << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    return line;
}

// write writes a line for each locale and skeleton, except for the locales in skip
// and the lines that a locale shares with its parent by truncation.
static void write(const std::vector<std::string>& tags,
                  const std::vector<std::string>& skeletons,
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
        for (const std::string& skeleton : skeletons) {
            std::string line = formats(tag, skeleton);
            lines[tag][skeleton] = line;
            if (skip.count(tag) == 0 && (parent.empty() || lines[parent][skeleton] != line)) {
                std::cout << tag << "\t" << skeleton << line << "\n";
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
    std::cout << "# The formats of numbers by skeletons in ICU " U_ICU_VERSION ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/skeletons > skeletons.txt\n"
                 "#\n"
                 "# Each line holds a locale and a skeleton, then the format and plural\n"
                 "# category of each of the numbers";
    for (const char* n : numbers) {
        std::cout << " " << n;
    }
    std::cout << ".\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";

    write(fewLocales, features);
    write(locales, skeletons);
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
