// casing.cpp writes the test data of TestCasing with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/casing casing.cpp
//	/tmp/casing > casing.txt

#include <unicode/locid.h>
#include <unicode/reldatefmt.h>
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

// The relative times, with long names: f or n for format or formatNumeric,
// a unit and an offset. They start with phrases, such as yesterday,
// and patterns before and after the number.
static const struct {
    const char* item;
    bool numeric;
    URelativeDateTimeUnit unit;
    double x;
} items[] = {
    {"f:day:-2", false, UDAT_REL_UNIT_DAY, -2},
    {"f:day:-1", false, UDAT_REL_UNIT_DAY, -1},
    {"f:day:0", false, UDAT_REL_UNIT_DAY, 0},
    {"f:day:1", false, UDAT_REL_UNIT_DAY, 1},
    {"f:day:2", false, UDAT_REL_UNIT_DAY, 2},
    {"f:hour:-3", false, UDAT_REL_UNIT_HOUR, -3},
    {"f:hour:3", false, UDAT_REL_UNIT_HOUR, 3},
    {"n:day:1", true, UDAT_REL_UNIT_DAY, 1},
};

// The contexts, in the order of the results of a relative time.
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

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# Relative times of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ", by capitalization context:\n"
                 "#\n"
                 "#\t/tmp/casing > casing.txt\n"
                 "#\n"
                 "# The first line holds the relative times of casing.cpp. Each other line\n"
                 "# holds a locale, then = and an earlier locale with the same results,\n"
                 "# or each relative time whose results differ by context and its results\n"
                 "# in the middle of a sentence, in a menu, on its own and at the start\n"
                 "# of a sentence.\n";
    std::cout << "times";
    for (const auto& item : items) {
        std::cout << "\t" << item.item;
    }
    std::cout << "\n";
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
        std::vector<std::unique_ptr<RelativeDateTimeFormatter>> formats;
        for (UDisplayContext c : contexts) {
            formats.emplace_back(
                new RelativeDateTimeFormatter(loc, nullptr, UDAT_STYLE_LONG, c, status));
        }
        std::ostringstream line;
        for (const auto& item : items) {
            std::vector<std::string> results;
            for (const auto& f : formats) {
                UnicodeString s;
                if (item.numeric) {
                    f->formatNumeric(item.x, item.unit, s, status);
                } else {
                    f->format(item.x, item.unit, s, status);
                }
                results.push_back(utf8(s));
            }
            if (std::all_of(results.begin(), results.end(),
                            [&](const std::string& s) { return s == results[0]; })) {
                continue;
            }
            line << "\t" << item.item;
            for (const auto& s : results) {
                line << "\t" << s;
            }
        }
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
