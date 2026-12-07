// ranges.cpp writes the test data of TestRanges with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/ranges ranges.cpp
//	/tmp/ranges > ranges.txt

#include <unicode/decimfmt.h>
#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/numberrangeformatter.h>
#include <unicode/numfmt.h>
#include <unicode/plurrule.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <cmath>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// Locales that differ in symbols, digits, patterns, range patterns or plural rules,
// each after its parents by truncation.
static const std::vector<std::string> fewLocales = {
    "und", "ar-EG", "de", "en", "fr", "he", "ja", "nl", "pt-PT", "sl",
};

// The skeletons to test in every locale, where (percent) and (scientific)
// stand for the percent and scientific formats of the locale.
static const std::vector<std::string> sweep = {
    "", "(percent)", "currency/EUR", "currency/EUR sign-accounting", "(scientific)",
    "compact-long",
};

// The skeletons to test in fewLocales only, whose ranges differ less by locale.
static const std::vector<std::string> skeletons = {
    "currency/CHF", "currency/USD", "currency/EUR unit-width-iso-code",
    "currency/EUR unit-width-hidden", "currency/EUR compact-short", "compact-short",
    "scientific", "engineering .00", "percent", "permille", "precision-integer",
    "sign-always", "sign-never", "sign-except-zero", "sign-accounting-always",
    "currency/EUR sign-accounting-except-zero", "scale/-1", "numbering-system/arab",
    "numbering-system/thai currency/EUR", "group-off .00",
};

// Ranges across plural categories and signs, of numbers equal before or after
// rounding, in compact notation, and of the special values.
static const char* const ranges[][2] = {
    {"3", "5"},   {"-5", "-3"}, {"-5", "3"},       {"5", "-3"},         {"0", "1"},
    {"1", "2"},   {"5", "5"},   {"-5", "-5"},      {"4.9999999", "5.0000001"},
    {"0", "-0"},  {"1000", "2000000"}, {"1234.5", "1234.5"}, {"NaN", "NaN"},
    {"-inf", "inf"},
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// check exits with the error of what if status is a failure.
static void check(UErrorCode status, const std::string& what) {
    if (U_FAILURE(status)) {
        std::cerr << what << ": " << u_errorName(status) << "\n";
        exit(1);
    }
}

// formatter returns the formatter of the skeleton, or for (percent) and (scientific)
// that of the percent or scientific format of loc, which keep has to keep alive.
static UnlocalizedNumberFormatter formatter(const Locale& loc, const std::string& skeleton,
                                            LocalPointer<NumberFormat>& keep) {
    UErrorCode status = U_ZERO_ERROR;
    if (skeleton == "(percent)" || skeleton == "(scientific)") {
        UNumberFormatStyle style = skeleton == "(percent)" ? UNUM_PERCENT : UNUM_SCIENTIFIC;
        keep.adoptInstead(NumberFormat::createInstance(loc, style, status));
        check(status, loc.getName());
        const LocalizedNumberFormatter* n =
            static_cast<DecimalFormat*>(keep.getAlias())->toNumberFormatter(status);
        check(status, loc.getName());
        return n->withoutLocale();
    }
    UParseError parseError;
    UnlocalizedNumberFormatter f =
        NumberFormatter::forSkeleton(UnicodeString::fromUTF8(skeleton), parseError, status);
    check(status, skeleton);
    return f;
}

// formats returns each range in the locale by the skeleton and the plural
// categories of its start and end, each after a tab.
static std::string formats(const std::string& tag, const std::string& skeleton) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    LocalPointer<NumberFormat> keep;
    UnlocalizedNumberFormatter f = formatter(loc, skeleton, keep);
    LocalizedNumberRangeFormatter r =
        NumberRangeFormatter::with().numberFormatterBoth(f).locale(loc);
    LocalizedNumberFormatter single = f.locale(loc);
    LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
    check(status, tag + " " + skeleton);
    std::string line;
    for (const auto& pair : ranges) {
        double start = std::stod(pair[0]), end = std::stod(pair[1]);
        FormattedNumberRange s = r.formatFormattableRange(start, end, status);
        line += "\t" + utf8(s.toTempString(status));
        for (double x : {start, end}) {
            line += "\t" + utf8(rules->select(single.formatDouble(x, status), status));
        }
    }
    check(status, tag + " " + skeleton);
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
    std::cout << "# The ranges of numbers by skeletons in ICU " U_ICU_VERSION ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/ranges > ranges.txt\n"
                 "#\n"
                 "# Each line holds a locale and a skeleton, or (percent) or (scientific)\n"
                 "# for the percent or scientific format of the locale, then the format of\n"
                 "# each range and the plural categories of its start and end. The ranges are";
    for (const auto& pair : ranges) {
        std::cout << " " << pair[0] << "~" << pair[1];
    }
    std::cout << ".\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";

    write(fewLocales, skeletons);
    // Every locale of ICU, sorted, so that parents come first.
    std::set<std::string> all;
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    for (int32_t i = 0; i < count; i++) {
        all.insert(available[i].toLanguageTag<std::string>(status));
    }
    all.insert("und");
    write(std::vector<std::string>(all.begin(), all.end()), sweep);
    return U_FAILURE(status) ? 1 : 0;
}
