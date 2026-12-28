// intervals.cpp writes the test data of TestIntervals with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/intervals intervals.cpp
//	/tmp/intervals > intervals.txt

#include <unicode/dtitvfmt.h>
#include <unicode/gregocal.h>
#include <unicode/locid.h>
#include <unicode/simpletz.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <cstring>
#include <iostream>
#include <map>
#include <set>
#include <string>

using namespace icu;

// Common locales, and those with interval formats of their own for B, H or h,
// standard date-time formats that differ from those with at, or keywords. Each comes after its parents
// by truncation, whose lines it leaves out.
static const char* const locales[] = {
    "und", "af", "am", "ar", "ar-EG", "ar-u-nu-latn", "as", "bg", "bn", "bs", "ca",
    "cs", "cy", "da", "de", "de-AT", "de-CH", "de-u-hc-h12", "el", "en", "en-001",
    "en-AU", "en-CA", "en-GB", "en-IN", "en-u-hc-h11", "en-u-hc-h23", "es", "es-419",
    "es-MX", "eu", "fa", "fi", "fil", "fr", "fr-CA", "fr-CH", "fr-u-hc-h24", "ga",
    "he", "hi", "hi-u-nu-deva", "hr", "hu", "hy", "id", "it", "ja", "ja-u-hc-h11",
    "ka", "kk", "km", "ko", "lt", "mn", "ms", "my", "nb", "ne", "nl", "pa",
    "pl", "pt", "pt-PT", "ro", "ru", "sr", "sr-Latn", "sv", "sw", "ta", "te", "th",
    "tr", "uk", "ur", "uz", "vi", "yue", "zh", "zh-Hant", "zh-Hant-HK", "zh-Hant-MY",
    "zu",
};

// Locales with all skeletons, which the others leave out but those in core.
static const std::set<std::string> full = {
    "und", "ar", "as", "de", "en", "en-GB", "en-u-hc-h11", "en-u-hc-h23", "fr",
    "fr-u-hc-h24", "ja", "ja-u-hc-h11", "ko", "zh-Hant", "zh-Hant-HK",
};

static const std::set<std::string> core = {
    "y", "yM", "yMd", "yMEd", "yMMM", "yMMMd", "yMMMEd", "yMMMMd", "Md", "MMMd",
    "MMMEd", "MMMMd", "d", "Gy", "GyMMMd", "h", "H", "hm", "Hm", "jm", "jms", "jmv",
    "Bhm", "Ehm", "yMdjm", "yMMMdjm",
};

// Skeletons of dates, times and both, with fields in the interval formats
// of CLDR and others, in other widths and orders, also longer than TR35
// defines, and with hour fields other than the locale's.
static const char* const skeletons[] = {
    "y", "yM", "yMd", "yMEd", "yMMM", "yMMMd", "yMMMEd", "yMMMM", "yMMMMd",
    "yMMMMEEEEd", "yyyyMMdd", "yyMd", "M", "MM", "Md", "MEd", "MMM", "MMMd",
    "MMMEd", "MMMM", "MMMMd", "MMMMEEEEd", "dMMMM", "LLLL", "d", "dd", "Ed", "E",
    "EEEE", "Gy", "GyMMM", "GyMMMd", "GyMMMEd", "GGGGyMMMMd", "yQQQ", "yw", "D",
    "h", "hh", "hm", "hms", "hmsSSS", "H", "HH", "Hm", "Hms", "HmsSS", "K", "Km",
    "k", "km", "j", "jj", "jm", "jjmm", "jms", "jjjm", "jjjjjm", "J", "Jm", "Jms",
    "hmv", "hmvvvv", "hmz", "hmzzzz", "Hmv", "Hmz", "jmv", "jmz", "jmZ", "jmO",
    "hb", "hmb", "hB", "Bhm", "BBBBhm", "jmb", "ahm", "hmaaaa", "m", "ms", "s",
    "yMdjm", "yMMMdjm", "yMMMMdjms", "yMMMMEEEEdjmz", "yMMMEdHmsSS", "GyMMMEdhm",
    "Ehm", "EHm", "Ejm", "dhm", "dHm", "MMMdHm", "MMMMdjm", "yMMMdJm", "Mdjmv",
    "EEEEjm", "GGGGGGyMMMd", "yMMMEEEEEEEd", "MMMMMMMMMMMd", "yyyyyyyyyyyMd",
    "hmaaaaaa", "jjjjjjjm", "hmbbbbbbb", "hmzzzzz",
};

// Ranges whose greatest different field is the millisecond, second, minute,
// hour, AM or PM twice, day, month, year and era, and a range that ends
// before it starts, at -03:30.
static const struct {
    UDate from, to;
} ranges[] = {
    {1796495645123.0, 1796495645678.0},      // 2026-12-05T15:04:05.123, 15:04:05.678
    {1796495645000.0, 1796495682000.0},      // 2026-12-05T15:04:05, 15:04:42
    {1796495645000.0, 1796498250000.0},      // 2026-12-05T15:04:05, 15:47:30
    {1796488445000.0, 1796498250000.0},      // 2026-12-05T13:04:05, 15:47:30
    {1796474700000.0, 1796495645000.0},      // 2026-12-05T09:15, 15:04:05
    {1796482800000.0, 1796484600000.0},      // 2026-12-05T11:30, 12:00
    {1796301900000.0, 1796495645000.0},      // 2026-12-03T09:15, 2026-12-05T15:04:05
    {1795890845000.0, 1796495645000.0},      // 2026-11-28T15:04:05, 2026-12-05T15:04:05
    {1798508700000.0, 1798981200000.0},      // 2026-12-28T22:15, 2027-01-03T09:30
    {-62184443400000.0, -62089749000000.0},  // -0001-06-15T12:00, 0002-06-15T12:00
    {1796498250000.0, 1796495645000.0},      // 2026-12-05T15:47:30, 15:04:05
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
    std::cout << "# Ranges of times in the formats of DateIntervalFormat in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/intervals > intervals.txt\n"
                 "#\n"
                 "# Each line holds a locale, a skeleton, and the ranges of intervals.cpp\n"
                 "# in its format, in the proleptic Gregorian calendar. A locale leaves out\n"
                 "# the lines of its parent by truncation.\n";
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const char* tag : locales) {
        std::string t = tag;
        t += t.find("-u-") == std::string::npos ? "-u-ca-gregory" : "-ca-gregory";
        Locale loc = Locale::forLanguageTag(t, status);
        // DateIntervalFormat formats the dates of calendars that it compares only
        // with each other, so these needn't switch to the Julian calendar.
        GregorianCalendar from(new SimpleTimeZone(-(3 * 60 + 30) * 60 * 1000, "Custom"), loc,
                               status);
        from.setGregorianChange(U_DATE_MIN, status);
        GregorianCalendar to(from);
        if (U_FAILURE(status)) {
            std::cerr << tag << ": " << u_errorName(status) << "\n";
            return 1;
        }
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (const char* skeleton : skeletons) {
            if (full.count(tag) == 0 && core.count(skeleton) == 0) {
                continue;
            }
            LocalPointer<DateIntervalFormat> format(
                DateIntervalFormat::createInstance(UnicodeString(skeleton), loc, status));
            std::string line;
            for (const auto& r : ranges) {
                from.setTime(r.from, status);
                to.setTime(r.to, status);
                UnicodeString s;
                FieldPosition pos;
                format->format(from, to, s, pos, status);
                line += "\t" + utf8(s);
            }
            if (U_FAILURE(status)) {
                std::cerr << tag << " " << skeleton << ": " << u_errorName(status) << "\n";
                return 1;
            }
            lines[tag][skeleton] = line;
            if (parent.empty() || lines[parent][skeleton] != line) {
                std::cout << tag << "\t" << skeleton << line << "\n";
            }
        }
    }
    return 0;
}
