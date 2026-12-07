// usage.cpp writes the test data of TestUsageICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/usage usage.cpp
//	/tmp/usage > usage.txt

#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/plurrule.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// Locales of regions with preferences of their own, and with the keywords
// that change them, except ms-uksystem, which ICU ignores. Each comes after
// its parents by truncation.
static const std::vector<std::string> locales = {
    "und", "ar", "da", "de", "de-CH", "de-u-ms-ussystem", "de-u-mu-fahrenhe",
    "de-u-rg-uszzzz", "en", "en-AU", "en-CA", "en-GB", "en-GB-u-ms-ussystem", "en-IE",
    "en-IN", "en-LR", "en-PR", "en-u-ms-metric", "en-u-mu-celsius", "en-u-mu-kelvin",
    "en-u-rg-aazzzz", "en-u-rg-gbzzzz", "es", "es-419", "es-MX", "fi", "fr", "fr-CA",
    "fr-u-rg-cazzzz", "he", "hi", "it", "ja", "ko", "ms", "my", "nb", "nl", "pl", "pt",
    "pt-BR", "ru", "sv", "th", "tr", "und-u-sd-gbsct", "zh", "zh-Hant",
};

// A unit of each quantity with unit preferences, and its usages, with ones
// that fall back, such as road-xyz.
static const std::vector<std::pair<std::string, std::vector<std::string>>> usages = {
    {"square-meter", {"default", "geograph", "land", "floor"}},
    {"millimole-per-liter", {"blood-glucose", "default"}},
    {"liter-per-100-kilometer", {"default", "vehicle-fuel"}},
    {"mile-per-gallon", {"vehicle-fuel"}},
    {"second", {"default", "media"}},
    {"kilojoule", {"default", "food"}},
    {"newton", {"default"}},
    {"meter", {"default", "focal-length", "person", "person-height", "rainfall", "road",
               "snowfall", "vehicle", "visiblty", "road-xyz", "xyz"}},
    {"kilogram-per-cubic-meter", {"default"}},
    {"kilogram", {"default", "person"}},
    {"kilowatt", {"default", "engine"}},
    {"hectopascal", {"baromtrc", "default"}},
    {"kilometer-per-hour", {"default", "rainfall", "snowfall", "wind"}},
    {"beaufort", {"wind"}},
    {"celsius", {"default", "weather"}},
    {"fahrenheit", {"weather"}},
    {"liter", {"default", "fluid", "oil", "vehicle"}},
    {"year", {"default", "person-age"}},
};

// Numbers across the limits of the preferences, which differ by quantity.
static const char* const numbers[] = {
    "0", "0.01", "0.5", "0.9", "1", "1.5", "1.8", "9.99", "12.3", "100", "999.9",
    "1234.5", "100000", "-1.5", "-1234.5",
};

// Skeletons with widths, precisions, notations and signs, for some locales,
// with the plural categories of the numbers.
static const std::vector<std::string> variants = {
    "unit/meter usage/person-height unit-width-full-name",
    "unit/meter usage/person-height unit-width-narrow",
    "unit/meter usage/person-height .00",
    "unit/meter usage/person-height sign-always",
    "unit/meter usage/road unit-width-full-name",
    "unit/meter usage/road compact-short",
    "unit/meter usage/road @@@",
    "unit/kilogram usage/person unit-width-full-name",
    "unit/second usage/media unit-width-full-name",
    "unit/second usage/media unit-width-narrow precision-integer",
    "unit/celsius usage/weather unit-width-full-name",
    "measure-unit/length-meter per-measure-unit/duration-second usage/wind "
    "unit-width-full-name",
    "unit/liter-per-100-kilometer usage/vehicle-fuel unit-width-full-name",
};

static const std::vector<std::string> variantLocales = {
    "ar", "de", "en", "en-GB", "fr", "he", "pl", "ru",
};

// Amounts around the carries of mixed units, such as 6 feet less a little.
static const char* const mixedNumbers[] = {
    "0", "1", "1.5", "1.8", "1.8287", "1.8288", "60", "61", "119.6", "3599.5",
    "86399.9", "-1.8", "-70", "70", "63.49",
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// formats returns the format of each number in the locale by the skeleton,
// and its plural category if plurals, separated by tabs.
template <size_t N>
static std::string formats(const std::string& tag, const std::string& skeleton,
                           const char* const (&numbers)[N], bool plurals) {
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
        line += "\t" + utf8(r.toTempString(status));
        if (plurals) {
            line += "\t" + utf8(rules->select(r, status));
        }
    }
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << skeleton << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    return line;
}

// parent returns the nearest parent of tag by truncation in lines, or "".
static std::string parent(const std::string& tag,
                          const std::map<std::string, std::map<std::string, std::string>>& lines) {
    for (std::string p = tag; p != "und";) {
        size_t i = p.rfind('-');
        p = i != std::string::npos ? p.substr(0, i) : "und";
        if (lines.count(p) != 0) {
            return p;
        }
    }
    return "";
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The formats of amounts by unit preferences in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/usage > usage.txt\n"
                 "#\n"
                 "# Each line holds a locale and a skeleton, then the format of each of\n"
                 "# the numbers";
    for (const char* n : numbers) {
        std::cout << " " << n;
    }
    std::cout << ".\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const std::string& tag : locales) {
        std::string p = parent(tag, lines);
        for (const auto& [unit, list] : usages) {
            for (const std::string& usage : list) {
                std::string skeleton = "unit/" + unit + " usage/" + usage;
                std::string line = formats(tag, skeleton, numbers, false);
                lines[tag][skeleton] = line;
                if (p.empty() || lines[p][skeleton] != line) {
                    std::cout << tag << "\t" << skeleton << line << "\n";
                }
            }
        }
    }

    std::cout << "#\n"
                 "# Then lines with the format and plural category of each of the numbers";
    for (const char* n : mixedNumbers) {
        std::cout << " " << n;
    }
    std::cout << ".\n";
    for (const std::string& tag : variantLocales) {
        for (const std::string& skeleton : variants) {
            std::cout << tag << "\t" << skeleton
                      << formats(tag, skeleton, mixedNumbers, true) << "\n";
        }
    }
    return U_FAILURE(status) ? 1 : 0;
}
