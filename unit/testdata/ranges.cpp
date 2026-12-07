// ranges.cpp writes the test data of TestRanges with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/ranges ranges.cpp
//	/tmp/ranges > ranges.txt

#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/numberrangeformatter.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// Locales that differ in plural rules and ranges, range patterns or unit
// preferences, and br and nn, which lack plural ranges, each after its parents
// by truncation.
static const std::vector<std::string> locales = {
    "und", "ar", "br", "cs", "de", "en", "en-GB", "en-US", "fa", "fr", "he", "ja",
    "lv", "mk", "nn", "pl", "pt-PT", "ru", "sl",
};

// Unit widths, per units, compact and scientific notation, currencies and percent
// by name, and usages without mixed units, since ranges of those abort ICU.
static const std::vector<std::string> skeletons = {
    "measure-unit/duration-day", "measure-unit/duration-day unit-width-narrow",
    "measure-unit/duration-day unit-width-full-name",
    "measure-unit/duration-day unit-width-full-name compact-long",
    "measure-unit/duration-day unit-width-full-name .0",
    "measure-unit/length-meter per-measure-unit/duration-second unit-width-full-name",
    "unit/kilometer-per-hour compact-short", "measure-unit/temperature-celsius",
    "measure-unit/temperature-celsius unit-width-full-name scientific",
    "percent unit-width-full-name", "currency/EUR unit-width-full-name",
    "currency/JPY unit-width-full-name sign-accounting",
    "measure-unit/length-meter usage/road", "measure-unit/temperature-celsius usage/weather",
};

// The skeleton to test in every locale, whose ranges differ most by locale.
static const std::vector<std::string> sweep = {
    "measure-unit/duration-day unit-width-full-name",
};

// Ranges across plural categories and signs, of numbers equal before or after
// rounding, in compact notation, and of the special values.
static const char* const ranges[][2] = {
    {"0", "1"},     {"1", "2"},   {"1", "3"},      {"2", "5"},
    {"3", "11"},    {"1", "1"},   {"-5", "-3"},    {"-1", "1"},
    {"1.5", "2.5"}, {"4.9999999", "5.0000001"},    {"1000", "2000000"},
    {"NaN", "NaN"}, {"-inf", "inf"},
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// formats returns each range in the locale by the skeleton, each after a tab.
static std::string formats(const std::string& tag, const std::string& skeleton) {
    UErrorCode status = U_ZERO_ERROR;
    UParseError parseError;
    Locale loc = Locale::forLanguageTag(tag, status);
    UnlocalizedNumberFormatter f =
        NumberFormatter::forSkeleton(UnicodeString::fromUTF8(skeleton), parseError, status);
    LocalizedNumberRangeFormatter r =
        NumberRangeFormatter::with().numberFormatterBoth(f).locale(loc);
    std::string line;
    for (const auto& pair : ranges) {
        FormattedNumberRange s =
            r.formatFormattableRange(std::stod(pair[0]), std::stod(pair[1]), status);
        line += "\t" + utf8(s.toTempString(status));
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
    std::cout << "# The ranges of numbers in units by skeletons in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/ranges > ranges.txt\n"
                 "#\n"
                 "# Each line holds a locale and a skeleton, then the format of each range:";
    for (const auto& pair : ranges) {
        std::cout << " " << pair[0] << "~" << pair[1];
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
