// reltime.cpp writes the test data of TestICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/reltime reltime.cpp
//	/tmp/reltime > reltime.txt

#include <unicode/locid.h>
#include <unicode/plurrule.h>
#include <unicode/reldatefmt.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;

static const char* const widths[] = {"long", "short", "narrow"};

static const char* const units[] = {
    "year", "quarter", "month", "week", "day", "hour", "minute", "second",
};

// The offsets of format, which names some of them, such as yesterday.
static const double phrases[] = {-2, -1, 0, 1, 2};

// The offsets of formatNumeric, of which a locale takes the first of each plural
// category, such as many for 5 in ru and for 1000000 in fr, in the future
// and in the past.
static const struct {
    double x;
    const char* text;
} offsets[] = {
    {1.5, "1.5"}, {0, "0"}, {1, "1"}, {2, "2"}, {3, "3"}, {5, "5"},
    {6, "6"}, {11, "11"}, {22, "22"}, {100, "100"}, {1000000, "1000000"},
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
    std::cout << "# The relative times of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/reltime > reltime.txt\n"
                 "#\n"
                 "# Each line holds a locale, a width and a unit, format of -2, -1, 0, 1\n"
                 "# and 2, and offsets with formatNumeric of each, one of each plural\n"
                 "# category in the future and in the past. A locale leaves out the lines\n"
                 "# of its parent by truncation.\n";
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
        LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (int w = 0; w < int(std::size(widths)); w++) {
            RelativeDateTimeFormatter f(loc, nullptr, UDateRelativeDateTimeFormatterStyle(w),
                                        UDISPCTX_CAPITALIZATION_NONE, status);
            for (int u = 0; u < int(std::size(units)); u++) {
                std::string key = std::string(widths[w]) + "\t" + units[u], line;
                for (double x : phrases) {
                    UnicodeString s;
                    f.format(x, URelativeDateTimeUnit(u), s, status);
                    line += "\t" + utf8(s);
                }
                for (int sign : {1, -1}) {
                    std::set<UnicodeString> categories;
                    for (const auto& o : offsets) {
                        if (!categories.insert(rules->select(o.x)).second) {
                            continue;
                        }
                        UnicodeString s;
                        f.formatNumeric(sign * o.x, URelativeDateTimeUnit(u), s, status);
                        line += std::string("\t") + (sign < 0 ? "-" : "") + o.text;
                        line += "\t" + utf8(s);
                    }
                }
                if (U_FAILURE(status)) {
                    std::cerr << tag << " " << key << ": " << u_errorName(status) << "\n";
                    return 1;
                }
                lines[tag][key] = line;
                if (parent.empty() || lines[parent][key] != line) {
                    std::cout << tag << "\t" << key << line << "\n";
                }
            }
        }
    }
    return 0;
}
