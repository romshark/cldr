// casing.cpp writes the test data of TestCasing with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/casing casing.cpp
//	/tmp/casing > casing.txt

#include <unicode/locdspnm.h>
#include <unicode/locid.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <memory>
#include <string>
#include <vector>

using namespace icu;

// The tags, scripts and regions to name, where self is the locale itself.
// They leave out tags with both a script and a region, and scripts with names
// on their own, which ICU4C names differently from package display.
static const char* const codes[] = {
    "self", "de", "fr-CA", "sr-Latn", "Cyrl", "Arab", "DE", "419",
};

// The contexts, in the order of the names of a code.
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

// name returns the name of code in n, as Intl.DisplayNames does.
static std::string name(const LocaleDisplayNames& n, const std::string& code) {
    UnicodeString s;
    if (code[0] >= 'a' && code[0] <= 'z') {
        UErrorCode status = U_ZERO_ERROR;
        n.localeDisplayName(Locale::forLanguageTag(code, status), s);
    } else if (code.size() == 4) {
        n.scriptDisplayName(code.c_str(), s);
    } else {
        n.regionDisplayName(code.c_str(), s);
    }
    return utf8(s);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The locale names of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ", by capitalization context:\n"
                 "#\n"
                 "#\t/tmp/casing > casing.txt\n"
                 "#\n"
                 "# The first line holds the codes that each locale names, where self\n"
                 "# is the locale. Each other line holds a locale, then each code\n"
                 "# whose names differ by context and its names in the middle\n"
                 "# of a sentence, in a menu, on its own and at the start of a sentence.\n";
    std::cout << "codes";
    for (const char* c : codes) {
        std::cout << "\t" << c;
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
        Locale loc = Locale::forLanguageTag(tag, status);
        std::vector<std::unique_ptr<LocaleDisplayNames>> namers;
        for (UDisplayContext c : contexts) {
            UDisplayContext options[] = {UDISPCTX_DIALECT_NAMES, c, UDISPCTX_NO_SUBSTITUTE};
            namers.emplace_back(LocaleDisplayNames::createInstance(loc, options, 3));
        }
        std::cout << tag;
        for (const char* c : codes) {
            std::string code = c == std::string("self") ? tag : c;
            std::vector<std::string> names;
            for (const auto& n : namers) {
                names.push_back(name(*n, code));
            }
            if (std::all_of(names.begin(), names.end(),
                            [&](const std::string& s) { return s == names[0]; })) {
                continue;
            }
            std::cout << "\t" << c;
            for (const auto& s : names) {
                std::cout << "\t" << s;
            }
        }
        std::cout << "\n";
    }
    if (U_FAILURE(status)) {
        std::cerr << u_errorName(status) << "\n";
        return 1;
    }
}
