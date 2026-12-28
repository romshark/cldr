// title.cpp writes the test data of TestICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/title title.cpp
//	/tmp/title > title.txt

#include <unicode/brkiter.h>
#include <unicode/locid.h>
#include <unicode/uchar.h>
#include <unicode/unistr.h>
#include <unicode/uversion.h>

#include <iostream>
#include <memory>
#include <string>

using namespace icu;

// Locales with case mappings of their own, and text that shows them.
static const char* const special[][2] = {
    {"tr", "iyun"},
    {"az", "iyun"},
    {"tr", "ıssız"},
    {"hy", "և"},
    {"hy", "ևս"},
    {"hyw", "և"},
    {"nl", "ijs"},
    {"nl", "ij"},
    {"nl", "ijJ"},
    {"nl", "iJs"},
    {"nl", "i\u0301j\u0301s"},
    {"nl", "\u00edj\u0301s"},
    {"nl", "\u00edjs"},
    {"nl", "i\u0301js"},
    {"nl", "ij\u0301s"},
    {"nl", "ij\u0308s"},
    {"nl", "i\u0301j\u0301\u0308s"},
    {"nl", "i\u0301J\u0301s"},
    {"nl", "\u00edJ\u0301s"},
    {"nl", "ijsselmeer en ijs"},
    {"en", "ijs"},
    {"lt", "i\u0307s"},
    {"el", "άλφα"},
};

// The text whose first letter ICU titlecases in every locale: the rest stays,
// and text that doesn't start with a lowercase letter stays.
static const char* const text[] = {
    "français", "émile", "ǆungla", "ǅungla", "ﬁets", "ß", "ŉ", "ᾲ", "ǰ",
    "English", "1 day", " day", "", "日本語",
};

// title returns s with its first letter titlecased as the formats of ICU do,
// for the sentence that starts the text.
static std::string title(const UnicodeString& s, const Locale& loc) {
    UErrorCode status = U_ZERO_ERROR;
    std::unique_ptr<BreakIterator> it(BreakIterator::createSentenceInstance(loc, status));
    UnicodeString t = s;
    if (t.length() > 0 && u_islower(t.char32At(0))) {
        t.toTitle(it.get(), loc, U_TITLECASE_NO_LOWERCASE | U_TITLECASE_NO_BREAK_ADJUSTMENT);
    }
    std::string out;
    return t.toUTF8String(out);
}

int main() {
    UVersionInfo icu, unicode;
    u_getVersion(icu);
    u_getUnicodeVersion(unicode);
    char icuVersion[U_MAX_VERSION_STRING_LENGTH];
    char unicodeVersion[U_MAX_VERSION_STRING_LENGTH];
    u_versionToString(icu, icuVersion);
    u_versionToString(unicode, unicodeVersion);
    std::cout << "# The titlecase of the first letter of text in ICU " << icuVersion
              << ", with Unicode " << unicodeVersion << ":\n"
                 "#\n"
                 "#\t/tmp/title > title.txt\n"
                 "#\n"
                 "# Each line holds a locale, text and the text with its first letter\n"
                 "# titlecased if it is lowercase, as ICU's formats titlecase text\n"
                 "# for capitalization contexts. Every lowercase letter comes first.\n";
    Locale root = Locale::getRoot();
    for (UChar32 c = 0; c <= 0x10ffff; c++) {
        if (u_charType(c) != U_LOWERCASE_LETTER) {
            continue;
        }
        std::string s;
        UnicodeString(c).toUTF8String(s);
        std::cout << "und\t" << s << "\t" << title(UnicodeString(c), root) << "\n";
    }
    for (const char* s : text) {
        std::cout << "und\t" << s << "\t" << title(UnicodeString::fromUTF8(s), root) << "\n";
    }
    for (const auto& c : special) {
        UErrorCode status = U_ZERO_ERROR;
        Locale loc = Locale::forLanguageTag(c[0], status);
        std::cout << c[0] << "\t" << c[1] << "\t" << title(UnicodeString::fromUTF8(c[1]), loc)
                  << "\n";
    }
}
