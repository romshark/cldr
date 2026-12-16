// names.cpp writes the test data of TestSkeletonNames with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/names names.cpp
//	/tmp/names > names.txt

#include <unicode/locid.h>
#include <unicode/smpdtfmt.h>
#include <unicode/timezone.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <string>
#include <vector>

using namespace icu;

// Each width of the quarters, and of noon with them.
static const char* const patterns[] = {
    "QQQ b", "QQQQ bbbb", "QQQQQ bbbbb", "qqq", "qqqq", "qqqqq",
};

// Noon in each quarter of 2026: February 15, May 15, August 15 and November 15.
static const UDate times[] = {
    1771156800000.0, 1778846400000.0, 1786795200000.0, 1794744000000.0,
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
    std::cout << "# The names of quarters and noon in ICU " U_ICU_VERSION ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/names > names.txt\n"
                 "#\n"
                 "# Each line holds a locale, a pattern, and noon on February 15,\n"
                 "# May 15, August 15 and November 15, 2026 in UTC in the pattern.\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    std::vector<std::string> tags = {"und"};
    for (int32_t i = 0; i < count; i++) {
        tags.push_back(available[i].toLanguageTag<std::string>(status));
    }
    // Parents come before their children.
    std::sort(tags.begin() + 1, tags.end());
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const std::string& tag : tags) {
        Locale loc = Locale::forLanguageTag(tag, status);
        loc.setKeywordValue("calendar", "gregorian", status);
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (const char* pattern : patterns) {
            SimpleDateFormat format(UnicodeString(pattern), loc, status);
            format.adoptTimeZone(TimeZone::getGMT()->clone());
            std::string line;
            for (UDate t : times) {
                UnicodeString s;
                format.format(t, s);
                line += "\t" + utf8(s);
            }
            if (U_FAILURE(status)) {
                std::cerr << tag << " " << pattern << ": " << u_errorName(status) << "\n";
                return 1;
            }
            lines[tag][pattern] = line;
            if (parent.empty() || lines[parent][pattern] != line) {
                std::cout << tag << "\t" << pattern << line << "\n";
            }
        }
    }
    return 0;
}
