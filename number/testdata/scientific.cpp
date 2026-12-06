// scientific.cpp writes the test data of TestScientific with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/scientific scientific.cpp
//	/tmp/scientific > scientific.txt

#include <unicode/decimfmt.h>
#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/numfmt.h>
#include <unicode/plurrule.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <cstdlib>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// The fraction digits that number.Format.WithFractionDigits sets, written as the
// fraction stems of skeletons, and none for the precision of the pattern.
static const std::vector<std::string> fractions = {"", ".", ".##", ".00", ".0##"};

// Locales with each kind of pattern, exponent symbol and digits.
static const std::vector<std::string> fewLocales = {"ar-EG", "en", "fa", "hi", "lo", "sv"};

// Zeros, negatives, rounding ties, rollovers to the next exponent, the shortest
// digits of floats, exponents of 2 and 3 digits, and the special values.
static const char* const numbers[] = {
    "0", "-0", "1", "-1", "2.5", "0.012345", "-1234.5678", "999.95", "12345678.9",
    "0.30000000000000004", "5e-324", "1e21", "NaN", "-inf",
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// formats returns the format of each number in the scientific format of the locale
// with the fraction digits, and its plural category, separated by tabs.
static std::string formats(const std::string& tag, const std::string& fraction) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    LocalPointer<NumberFormat> nf(NumberFormat::createInstance(loc, UNUM_SCIENTIFIC, status));
    LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
    const LocalizedNumberFormatter* base =
        U_SUCCESS(status) ? static_cast<DecimalFormat*>(nf.getAlias())->toNumberFormatter(status)
                          : nullptr;
    if (U_FAILURE(status) || base == nullptr) {
        std::cerr << tag << " " << fraction << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    LocalizedNumberFormatter f = *base;
    if (!fraction.empty()) {
        int zeros = std::count(fraction.begin(), fraction.end(), '0');
        f = f.precision(Precision::minMaxFraction(zeros, fraction.size() - 1));
    }
    std::string line;
    for (const char* n : numbers) {
        // std::stod rejects subnormal numbers such as 5e-324.
        FormattedNumber r = f.formatDouble(std::strtod(n, nullptr), status);
        line += "\t" + utf8(r.toTempString(status)) + "\t" + utf8(rules->select(r, status));
    }
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << fraction << ": " << u_errorName(status) << "\n";
        exit(1);
    }
    return line;
}

// write writes a line for each locale and fraction digits, except for the locales
// in skip and the lines that a locale shares with its parent by truncation.
static void write(const std::vector<std::string>& tags,
                  const std::vector<std::string>& fractions,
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
        for (const std::string& fraction : fractions) {
            std::string line = formats(tag, fraction);
            lines[tag][fraction] = line;
            if (skip.count(tag) == 0 && (parent.empty() || lines[parent][fraction] != line)) {
                std::cout << tag << "\t" << fraction << line << "\n";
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
    std::cout << "# The scientific formats of numbers in ICU " U_ICU_VERSION ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/scientific > scientific.txt\n"
                 "#\n"
                 "# Each line holds a locale and the fraction digits, if set, as a skeleton\n"
                 "# stem such as .0##, then the format and plural category of each of the\n"
                 "# numbers";
    for (const char* n : numbers) {
        std::cout << " " << n;
    }
    std::cout << ".\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";

    write(fewLocales, fractions);
    // Every locale of ICU, sorted, so that parents come first.
    std::set<std::string> all;
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    for (int32_t i = 0; i < count; i++) {
        all.insert(available[i].toLanguageTag<std::string>(status));
    }
    all.insert("und");
    write(std::vector<std::string>(all.begin(), all.end()), {""},
          std::set<std::string>(fewLocales.begin(), fewLocales.end()));
    return U_FAILURE(status) ? 1 : 0;
}
