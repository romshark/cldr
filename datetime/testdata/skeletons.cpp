// skeletons.cpp writes the test data of TestSkeletons with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/skeletons skeletons.cpp
//	/tmp/skeletons > skeletons.txt

#include <unicode/dtptngen.h>
#include <unicode/locid.h>
#include <unicode/simpletz.h>
#include <unicode/smpdtfmt.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <string>

using namespace icu;

// Common locales, and those with hours other than their region's, parents in CLDR
// other than by truncation, Roman numerals for months, or available formats
// with Y. Each comes after its parents by truncation, whose lines it leaves out.
static const char* const locales[] = {
    "und", "af", "am", "ar", "ar-EG", "ar-SA", "bg", "bn", "ca", "cs", "da", "de",
    "de-AT", "de-CH", "el", "en", "en-001", "en-AU", "en-CA", "en-GB", "en-IN", "es",
    "es-419", "es-MX", "es-US", "eu", "fa", "fi", "fr", "fr-CA", "fr-CH", "gd", "haw",
    "he", "hi", "hy", "id", "it", "ja", "ka", "kk", "kk-Arab", "ki", "km", "ko", "ksh",
    "ku", "lt", "mn", "mr", "ms", "my", "nb", "nl", "pa", "pa-Arab", "pl", "pt",
    "pt-PT", "ro", "ru", "sc", "sr", "sr-Latn", "sv", "sw", "ta", "te", "th", "tr",
    "uk", "ur", "uz", "uz-Arab", "uz-Cyrl", "vi", "yue", "zh", "zh-Hant", "zh-Hant-HK",
    "zu",
};

// Each width of each supported field, alone and combined.
static const char* const skeletons[] = {
    "y", "yy", "yyyy", "yM", "yMd", "yMEd", "yMMM", "yMMMd", "yMMMEd", "yMMMM",
    "yMMMMd", "yMMMMEEEEd", "yyMd", "yyMMMd", "yyyyMMdd", "yd", "M", "MM", "MMM",
    "MMMM", "MMMMM", "LLL", "LLLL", "Md", "MEd", "MMMd", "MMMEd", "MMMMd",
    "MMMMEEEEd", "d", "dd", "Ed", "E", "EEEE", "EEEEE", "EEEEEE", "ccc", "cccc",
    "Gy", "GyMMMd", "GGGGyMMMMd", "GGGGGyMd", "j", "jj", "jm", "jjmm", "jms",
    "jjjm", "jjjjjm", "J", "Jm", "Jms", "h", "hm", "hms", "hmaaaa", "H", "Hm",
    "Hms", "K", "Km", "k", "km", "Bh", "Bhm", "Bhms", "BBBBhm", "EBhm", "Ehm",
    "EHm", "ms", "mSSS", "hmsSSS", "HmsS", "jmv", "jmvvvv", "jmz", "jmzzzz",
    "jmO", "jmOOOO", "yMdjm", "yMMMdjm", "yMMMMdjms", "yMMMMEEEEdjmz",
    "yMMMEdHmsSS", "GyMMMEdhm",
};

// An afternoon at an offset with minutes, the first hour of a day, and noon.
static const struct {
    UDate date;
    int32_t offset;  // In minutes.
} times[] = {
    {1796495645678.0, -(3 * 60 + 30)},  // 2026-12-05T15:04:05.678-03:30
    {1799017687009.0, 60},              // 2027-01-04T00:08:07.009+01:00
    {1780812900000.0, 5 * 60 + 45},     // 2026-06-07T12:00:00+05:45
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
    std::cout << "# The patterns of skeletons in ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/skeletons > skeletons.txt\n"
                 "#\n"
                 "# Each line holds a locale, a skeleton, its pattern, and the times\n"
                 "# 2026-12-05T15:04:05.678-03:30, 2027-01-04T00:08:07.009+01:00 and\n"
                 "# 2026-06-07T12:00:00+05:45 in the pattern. A locale leaves out\n"
                 "# the lines of its parent by truncation.\n";
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const char* tag : locales) {
        Locale loc = Locale::forLanguageTag(std::string(tag) + "-u-ca-gregory", status);
        LocalPointer<DateTimePatternGenerator> gen(
            DateTimePatternGenerator::createInstance(loc, status));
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
            UnicodeString pattern = gen->getBestPattern(UnicodeString(skeleton), status);
            SimpleDateFormat format(pattern, loc, status);
            std::string line = utf8(pattern);
            for (const auto& t : times) {
                format.adoptTimeZone(new SimpleTimeZone(t.offset * 60 * 1000, "Custom"));
                UnicodeString s;
                format.format(t.date, s);
                line += "\t" + utf8(s);
            }
            if (U_FAILURE(status)) {
                std::cerr << tag << " " << skeleton << ": " << u_errorName(status) << "\n";
                return 1;
            }
            lines[tag][skeleton] = line;
            if (parent.empty() || lines[parent][skeleton] != line) {
                std::cout << tag << "\t" << skeleton << "\t" << line << "\n";
            }
        }
    }
    return 0;
}
