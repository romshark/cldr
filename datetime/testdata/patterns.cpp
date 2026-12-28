// patterns.cpp writes the test data of TestPatterns with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/patterns patterns.cpp
//	/tmp/patterns > patterns.txt

#include <unicode/datefmt.h>
#include <unicode/locid.h>
#include <unicode/simpletz.h>
#include <unicode/smpdtfmt.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <memory>
#include <string>

using namespace icu;

// The locales of skeletons.cpp. Each comes after its parents by truncation,
// whose lines it leaves out.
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

// Each field in each length up to one past those that TR35 defines, some longer,
// and common patterns with quoted text.
static const char* const patterns[] = {
    "G GG GGG GGGG GGGGG GGGGGG",
    "y yy yyy yyyy yyyyy yyyyyyyyyy yyyyyyyyyyyy",
    "Y YY YYY YYYY YYYYY",
    "u uu uuu uuuu uuuuu",
    "U UU UUU UUUU UUUUU",
    "r rr rrr rrrr rrrrr",
    "Q QQ QQQ QQQQ QQQQQ QQQQQQ",
    "q qq qqq qqqq qqqqq qqqqqq",
    "M MM MMM MMMM MMMMM MMMMMM",
    "L LL LLL LLLL LLLLL LLLLLL",
    "w ww www W WW",
    "d dd D DD DDD DDDD F FF",
    "g gg ggggggggggggg",
    "E EE EEE EEEE EEEEE EEEEEE EEEEEEE",
    "e ee eee eeee eeeee eeeeee eeeeeee",
    "c cc ccc cccc ccccc cccccc ccccccc",
    "a aa aaa aaaa aaaaa aaaaaa",
    "b bb bbb bbbb bbbbb bbbbbb",
    "B BB BBB BBBB BBBBB BBBBBB",
    "h hh hhh H HH HHH K KK k kk",
    "m mm mmm s ss sss",
    "S SS SSS SSSS SSSSSSSSSS SSSSSSSSSSSSSSSS",
    "A AAAAAAAAAAAA",
    "z zz zzz zzzz zzzzz",
    "Z ZZ ZZZ ZZZZ ZZZZZ ZZZZZZ",
    "O OOOO v vvvv",
    "V VV VVV VVVV",
    "X XX XXX XXXX XXXXX",
    "x xx xxx xxxx xxxxx",
    "l yl",
    "yyyy-MM-dd",
    "dd.MM.yyyy HH:mm",
    "EEE, d MMM yyyy HH:mm:ss Z",
    "yyyy-MM-dd'T'HH:mm:ss.SSSXXX",
    "h:mm a",
    "EEEE, MMMM d, y 'at' h:mm a zzzz",
    "QQQ yyyy, 'week' w 'of' Y",
    "'o''clock' h, '''' ''",
    "h 'unterminated",
};

// The times of skeletons.cpp.
static const struct {
    UDate date;
    int32_t offset;  // In minutes.
} times[] = {
    {1796495645678.0, -(3 * 60 + 30)},  // 2026-12-05T15:04:05.678-03:30
    {1799017687009.0, 60},              // 2027-01-04T00:08:07.009+01:00
    {1780812900000.0, 5 * 60 + 45},     // 2026-06-07T12:00:00+05:45
    {1798761600000.0, 0},               // 2027-01-01T00:00:00Z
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
    std::cout << "# Patterns in ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ", as MessageFormat\n"
                 "# writes {t, date, pattern}:\n"
                 "#\n"
                 "#\t/tmp/patterns > patterns.txt\n"
                 "#\n"
                 "# Each line holds a locale, a pattern, and the times\n"
                 "# 2026-12-05T15:04:05.678-03:30, 2027-01-04T00:08:07.009+01:00,\n"
                 "# 2026-06-07T12:00:00+05:45 and 2027-01-01T00:00:00Z in the pattern.\n"
                 "# A locale leaves out the lines of its parent by truncation.\n";
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const char* tag : locales) {
        Locale loc = Locale::forLanguageTag(std::string(tag) + "-u-ca-gregory", status);
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (const char* pattern : patterns) {
            // As MessageFormat::createAppropriateFormat makes the format.
            std::unique_ptr<DateFormat> df(
                DateFormat::createDateInstance(DateFormat::kDefault, loc));
            auto* format = dynamic_cast<SimpleDateFormat*>(df.get());
            if (format == nullptr) {
                std::cerr << tag << ": no SimpleDateFormat\n";
                return 1;
            }
            format->applyPattern(UnicodeString::fromUTF8(pattern));
            std::string line;
            for (const auto& t : times) {
                format->adoptTimeZone(new SimpleTimeZone(t.offset * 60 * 1000, "Custom"));
                UnicodeString s;
                format->format(t.date, s);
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
