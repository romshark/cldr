// names.cpp writes the test data of TestNames with ICU4C, for the locales
// of names.json in internal/cmd/gencurrency:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/names names.cpp
//	/tmp/names $(jq -r '.locales | keys[]' ../../internal/cmd/gencurrency/names.json) \
//		> names.txt

#include <unicode/locid.h>
#include <unicode/ucurr.h>
#include <unicode/uenum.h>
#include <unicode/ures.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;

// Locales that get every currency: those with the plural categories zero, two, few
// and many, and those with parents other than by truncation, such as en-001 for en-IN.
static const char* const allLocales[] = {
    "ar", "cy", "de", "de-CH", "en", "en-IN", "es-419", "fr", "fr-CA", "ga",
    "ja",  "pl", "pt-PT", "ru",   "sl", "sr-Latn", "zh-Hant-HK", "und",
};

// Currencies to write in every locale: in use, deprecated and unknown.
static const char* const codes[] = {"USD", "EUR", "DEM", "XXX"};

static const char* const categories[] = {"zero", "one", "two", "few", "many", "other"};

// hasData reports whether ICU has the currency names of locale l, and not those
// of another locale, or none.
static bool hasData(const std::string& l, const std::set<std::string>& available) {
    if (l == "und") {
        return true;
    }
    std::string name = l;
    std::replace(name.begin(), name.end(), '-', '_');
    if (!available.count(name)) {
        return false;
    }
    UErrorCode status = U_ZERO_ERROR;
    UResourceBundle* r = ures_open("icudt" U_ICU_VERSION_SHORT "l-curr", name.c_str(), &status);
    std::string actual = ures_getLocaleByType(r, ULOC_ACTUAL_LOCALE, &status);
    ures_close(r);
    return actual == "root" || name.compare(0, actual.size(), actual) == 0;
}

static std::string utf8(const char16_t* s, int32_t n) {
    std::string out;
    UnicodeString(s, n).toUTF8String(out);
    return out;
}

// names returns the display name of the currency in the locale and its names
// in the plural categories, separated by tabs.
static std::string names(const std::string& tag, const std::string& code) {
    UErrorCode status = U_ZERO_ERROR;
    std::string id = Locale::forLanguageTag(tag, status).getName();
    UnicodeString c = UnicodeString::fromUTF8(code);
    const char16_t* iso = c.getTerminatedBuffer();
    UBool choice;
    int32_t n;
    const char16_t* s = ucurr_getName(iso, id.c_str(), UCURR_LONG_NAME, &choice, &n, &status);
    std::string line = "\t" + utf8(s, n);
    for (const char* category : categories) {
        s = ucurr_getPluralName(iso, id.c_str(), &choice, category, &n, &status);
        line += "\t" + utf8(s, n);
    }
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << code << ": " << u_errorName(status) << "\n";
        std::exit(1);
    }
    return line;
}

static std::set<std::string> written;

// write writes a line for each locale and currency, except those that a locale
// shares with its parent by truncation and those already written.
static void write(const std::vector<std::string>& tags, const std::vector<std::string>& codes) {
    std::map<std::string, std::map<std::string, std::string>> lines;
    for (const std::string& tag : tags) {
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (lines.count(p) != 0) {
                parent = p;
            }
        }
        for (const std::string& code : codes) {
            std::string line = names(tag, code);
            lines[tag][code] = line;
            std::string out = tag + "\t" + code + line;
            if ((parent.empty() || lines[parent][code] != line) && written.insert(out).second) {
                std::cout << out << "\n";
            }
        }
    }
}

int main(int argc, char** argv) {
    int32_t n;
    const Locale* all = Locale::getAvailableLocales(n);
    std::set<std::string> available;
    for (int32_t i = 0; i < n; i++) {
        available.insert(all[i].getName());
    }
    // Sorted, so that parents come first.
    std::set<std::string> sorted(argv + 1, argv + argc);
    sorted.insert("und");
    std::vector<std::string> locales;
    for (const std::string& l : sorted) {
        if (hasData(l, available)) {
            locales.push_back(l);
        }
    }
    UErrorCode status = U_ZERO_ERROR;
    UEnumeration* e = ucurr_openISOCurrencies(UCURR_ALL, &status);
    std::vector<std::string> allCodes;
    for (const char* c; (c = uenum_next(e, nullptr, &status)) != nullptr;) {
        allCodes.push_back(c);
    }
    uenum_close(e);
    std::sort(allCodes.begin(), allCodes.end());

    std::cout << "# The names of currencies in ICU " U_ICU_VERSION ":\n"
                 "#\n"
                 "#\t/tmp/names $(jq -r '.locales | keys[]' "
                 "../../internal/cmd/gencurrency/names.json) > names.txt\n"
                 "#\n"
                 "# Each line holds a locale and a currency, then its display name\n"
                 "# and its names in the plural categories zero, one, two, few, many\n"
                 "# and other. A locale leaves out the lines of its parent by truncation.\n";
    std::vector<std::string> few;
    for (const char* l : allLocales) {
        few.push_back(l);
    }
    std::sort(few.begin(), few.end());
    write(few, allCodes);
    write(locales, std::vector<std::string>(std::begin(codes), std::end(codes)));
    return U_FAILURE(status) ? 1 : 0;
}
