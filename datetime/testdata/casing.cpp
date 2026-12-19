// casing.cpp writes the test data of TestCasing with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/casing casing.cpp
//	/tmp/casing > casing.txt

#include <unicode/datefmt.h>
#include <unicode/dtitvfmt.h>
#include <unicode/gregocal.h>
#include <unicode/locid.h>
#include <unicode/smpdtfmt.h>
#include <unicode/timezone.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <memory>
#include <string>
#include <vector>

using namespace icu;

// The formats, with the time they format: p and a pattern, d and the length
// of a date format, and i, a skeleton and the end of a range. The patterns
// start with names of each usage and width, a literal and a number.
// The ranges start with each part of an interval format, the first or second
// time of a fallback, and a date or time range of a date and time fallback.
static const char* const items[] = {
    "p:MMMM",
    "p:MMM",
    "p:LLLL",
    "p:LLL",
    "p:MMMMM",
    "p:EEEE",
    "p:EEEEEE",
    "p:EEEEE",
    "p:cccc",
    "p:ccc",
    "p:eeee",
    "p:GGGG",
    "p:G",
    "p:a",
    "p:'de' LLLL",
    "p:d MMMM",
    "d:full",
    "d:long",
    "i:yMMMM:2026-08-03T15:04",
    "i:MMMMd:2026-07-05T15:04",
    "i:yMMMEd:2026-06-05T15:04",
    "i:MMMMEEEEdjm:2026-06-03T17:04",
    "i:MMMMEEEEdjm:2026-06-05T17:04",
    "i:hm:2026-06-03T17:04",
};

// The contexts, in the order of the results of a format.
static const UDisplayContext contexts[] = {
    UDISPCTX_CAPITALIZATION_FOR_MIDDLE_OF_SENTENCE,
    UDISPCTX_CAPITALIZATION_FOR_UI_LIST_OR_MENU,
    UDISPCTX_CAPITALIZATION_FOR_STANDALONE,
    UDISPCTX_CAPITALIZATION_FOR_BEGINNING_OF_SENTENCE,
};

// The start of every range and the time of the other formats:
// 2026-06-03T15:04Z, a Wednesday.
static const UDate start = 1780499040000.0;

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// end returns the UTC time s, such as 2026-08-03T15:04, in June to August 2026.
static UDate end(const std::string& s) {
    int month = std::stoi(s.substr(5, 2)), day = std::stoi(s.substr(8, 2));
    int hour = std::stoi(s.substr(11, 2)), minute = std::stoi(s.substr(14, 2));
    static const int daysBefore[] = {0, 0, 0, 0, 0, 0, 151, 181, 212};
    return start + ((daysBefore[month] + day - 154) * 24.0 * 60 + (hour - 15) * 60 +
                    (minute - 4)) *
                       60 * 1000;
}

// format returns the time or range of item in loc and the context c.
static std::string format(const std::string& item, const Locale& loc, UDisplayContext c,
                          UErrorCode& status) {
    std::string kind = item.substr(0, 1), arg = item.substr(2);
    UnicodeString s;
    if (kind == "p" || kind == "d") {
        std::unique_ptr<DateFormat> f;
        if (kind == "p") {
            f.reset(new SimpleDateFormat(UnicodeString::fromUTF8(arg), loc, status));
        } else {
            f.reset(DateFormat::createDateInstance(
                arg == "full" ? DateFormat::kFull : DateFormat::kLong, loc));
        }
        f->adoptTimeZone(TimeZone::createTimeZone("UTC"));
        f->setContext(c, status);
        f->format(start, s);
        return utf8(s);
    }
    size_t colon = arg.find(':');
    std::unique_ptr<DateIntervalFormat> f(DateIntervalFormat::createInstance(
        UnicodeString::fromUTF8(arg.substr(0, colon)), loc, status));
    f->adoptTimeZone(TimeZone::createTimeZone("UTC"));
    f->setContext(c, status);
    DateInterval interval(start, end(arg.substr(colon + 1)));
    FieldPosition pos;
    f->format(&interval, s, pos, status);
    return utf8(s);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# Dates and ranges of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ", by capitalization context:\n"
                 "#\n"
                 "#\t/tmp/casing > casing.txt\n"
                 "#\n"
                 "# The first line holds the formats of casing.cpp. Each other line holds\n"
                 "# a locale, then each format whose results differ by context and its\n"
                 "# results in the middle of a sentence, in a menu, on its own and\n"
                 "# at the start of a sentence, in the Gregorian calendar.\n";
    std::cout << "formats";
    for (const char* item : items) {
        std::cout << "\t" << item;
    }
    std::cout << "\n";
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    std::vector<std::string> tags;
    for (int32_t i = 0; i < count; i++) {
        tags.push_back(available[i].toLanguageTag<std::string>(status));
    }
    std::sort(tags.begin(), tags.end());
    for (const auto& tag : tags) {
        std::string t = tag;
        t += t.find("-u-") == std::string::npos ? "-u-ca-gregory" : "-ca-gregory";
        Locale loc = Locale::forLanguageTag(t, status);
        std::cout << tag;
        for (const char* item : items) {
            std::vector<std::string> results;
            for (UDisplayContext c : contexts) {
                results.push_back(format(item, loc, c, status));
            }
            if (U_FAILURE(status)) {
                std::cerr << tag << " " << item << ": " << u_errorName(status) << "\n";
                return 1;
            }
            if (std::all_of(results.begin(), results.end(),
                            [&](const std::string& s) { return s == results[0]; })) {
                continue;
            }
            std::cout << "\t" << item;
            for (const auto& s : results) {
                std::cout << "\t" << s;
            }
        }
        std::cout << "\n";
    }
}
