// casing.cpp writes the test data of TestCasing with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/casing casing.cpp
//	/tmp/casing > casing.txt

#include <unicode/locid.h>
#include <unicode/rbnf.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <memory>
#include <sstream>
#include <string>
#include <vector>

using namespace icu;

// The numbers of the default rule set, which start with many letters,
// and those of the other rule sets and of durations, in seconds.
static const char* const defaultNumbers[] = {"0", "1", "2", "3", "8", "22", "101", "-3", "2.5"};
static const char* const otherNumbers[] = {"2", "22"};
static const char* const seconds[] = {"62"};

// The contexts, in the order of the results of a format.
static const UDisplayContext contexts[] = {
    UDISPCTX_CAPITALIZATION_FOR_MIDDLE_OF_SENTENCE,
    UDISPCTX_CAPITALIZATION_FOR_UI_LIST_OR_MENU,
    UDISPCTX_CAPITALIZATION_FOR_STANDALONE,
    UDISPCTX_CAPITALIZATION_FOR_BEGINNING_OF_SENTENCE,
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// format returns x, an integer or a decimal, by the rule set of f in the context c.
static std::string format(RuleBasedNumberFormat& f, const UnicodeString& set,
                          const std::string& x, UDisplayContext c, UErrorCode& status) {
    f.setContext(c, status);
    UnicodeString s;
    FieldPosition pos;
    if (x.find('.') != std::string::npos) {
        f.format(std::stod(x), set, s, pos, status);
    } else {
        f.format(static_cast<int64_t>(std::stoll(x)), set, s, pos, status);
    }
    return utf8(s);
}

// items writes the items of f whose results differ by context: k, the rule set,
// a number and its results, with the numbers of the default rule set first.
template <size_t N>
static void items(std::ostream& out, RuleBasedNumberFormat& f, const char* k,
                  const char* const (&numbers)[N], UErrorCode& status) {
    std::vector<UnicodeString> sets;
    for (int32_t i = 0; i < f.getNumberOfRuleSetNames(); i++) {
        sets.push_back(f.getRuleSetName(i));
    }
    std::sort(sets.begin(), sets.end());
    UnicodeString def = f.getDefaultRuleSetName();
    for (const auto& set : sets) {
        std::vector<std::string> xs(std::begin(numbers), std::end(numbers));
        if (set == def && *k == 's') {
            xs.assign(std::begin(defaultNumbers), std::end(defaultNumbers));
        }
        for (const auto& x : xs) {
            std::vector<std::string> results;
            for (UDisplayContext c : contexts) {
                results.push_back(format(f, set, x, c, status));
            }
            if (std::all_of(results.begin(), results.end(),
                            [&](const std::string& s) { return s == results[0]; })) {
                continue;
            }
            out << "\t" << k << ":" << utf8(set) << ":" << x;
            for (const auto& s : results) {
                out << "\t" << s;
            }
        }
    }
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    // Otherwise locales without rules would take those of the default locale.
    Locale::setDefault(Locale::getRoot(), status);
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# Spellout and durations of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ", by capitalization context:\n"
                 "#\n"
                 "#\t/tmp/casing > casing.txt\n"
                 "#\n"
                 "# Each line holds a locale, then = and an earlier locale with the same\n"
                 "# results, or each number whose results differ by context, as s or d\n"
                 "# for spellout or durations, its rule set and the number, and its results\n"
                 "# in the middle of a sentence, in a menu, on its own and at the start\n"
                 "# of a sentence. The default rule set formats";
    for (const char* x : defaultNumbers) {
        std::cout << " " << x;
    }
    std::cout << ",\n# the other rule sets";
    for (const char* x : otherNumbers) {
        std::cout << " " << x;
    }
    std::cout << ", and those of durations";
    for (const char* x : seconds) {
        std::cout << " " << x;
    }
    std::cout << ".\n";
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    std::vector<std::string> tags = {"und"};
    for (int32_t i = 0; i < count; i++) {
        tags.push_back(available[i].toLanguageTag<std::string>(status));
    }
    std::sort(tags.begin(), tags.end());
    std::map<std::string, std::string> seen;
    for (const auto& tag : tags) {
        Locale loc = Locale::forLanguageTag(tag, status);
        RuleBasedNumberFormat spellout(URBNF_SPELLOUT, loc, status);
        RuleBasedNumberFormat duration(URBNF_DURATION, loc, status);
        std::ostringstream line;
        items(line, spellout, "s", otherNumbers, status);
        items(line, duration, "d", seconds, status);
        if (U_FAILURE(status)) {
            std::cerr << tag << ": " << u_errorName(status) << "\n";
            return 1;
        }
        auto [earlier, added] = seen.emplace(line.str(), tag);
        if (!added) {
            std::cout << tag << "\t=\t" << earlier->second << "\n";
            continue;
        }
        std::cout << tag << line.str() << "\n";
    }
}
