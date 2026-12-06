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

// Every way that a skeleton names a unit, with the widths, compact notation,
// signs and precisions that change its plural category, and currencies by name.
static const std::vector<std::string> skeletons = {
    "measure-unit/duration-day", "measure-unit/duration-day unit-width-narrow",
    "measure-unit/duration-day unit-width-full-name",
    "measure-unit/duration-day unit-width-full-name compact-long",
    "measure-unit/duration-day unit-width-full-name .0",
    "measure-unit/duration-year-person unit-width-full-name",
    "measure-unit/length-meter per-measure-unit/duration-second unit-width-full-name",
    "unit/liter-per-megabyte unit-width-full-name", "unit/kilometer-per-hour compact-short",
    "measure-unit/digital-byte unit-width-full-name sign-accounting-always",
    "measure-unit/temperature-celsius unit-width-full-name scientific",
    "percent compact-short", "permille compact-long", "percent unit-width-full-name",
    "currency/EUR unit-width-full-name", "currency/EUR unit-width-full-name compact-long",
    "currency/CHF unit-width-full-name precision-integer sign-accounting",
    "currency/XAU unit-width-full-name",
};

// The skeletons whose formats differ most by locale, with the names of a currency
// of 2 fraction digits and of one of none, in every plural category.
static const std::vector<std::string> sweep = {
    "measure-unit/duration-day unit-width-full-name compact-long", "percent compact-short",
    "currency/USD unit-width-full-name", "currency/JPY unit-width-full-name",
};

// Numbers of every plural category, in compact notation too, a large number,
// and the special values.
static const char* const numbers[] = {
    "0", "1", "2", "3", "5", "11", "1.5", "-1234.5678", "1200000", "1e21", "NaN", "-inf",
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
    std::cout << "# The formats of numbers in units by skeletons in ICU " U_ICU_VERSION ", from CLDR "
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
