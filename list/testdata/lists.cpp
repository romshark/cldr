// lists.cpp writes the test data of TestListsICU and TestContextsICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/lists lists.cpp
//	/tmp/lists > lists.txt
//	/tmp/lists contexts > contexts.txt

#include <unicode/listformatter.h>
#include <unicode/uloc.h>
#include <unicode/ulocdata.h>
#include <unicode/unistr.h>
#include <unicode/uversion.h>

#include <cstring>
#include <iostream>
#include <string>
#include <vector>

using namespace icu;

static const struct {
    const char* name;
    UListFormatterType type;
    UListFormatterWidth width;
} styles[] = {
    {"and-wide", ULISTFMT_TYPE_AND, ULISTFMT_WIDTH_WIDE},
    {"and-short", ULISTFMT_TYPE_AND, ULISTFMT_WIDTH_SHORT},
    {"and-narrow", ULISTFMT_TYPE_AND, ULISTFMT_WIDTH_NARROW},
    {"or-wide", ULISTFMT_TYPE_OR, ULISTFMT_WIDTH_WIDE},
    {"or-short", ULISTFMT_TYPE_OR, ULISTFMT_WIDTH_SHORT},
    {"or-narrow", ULISTFMT_TYPE_OR, ULISTFMT_WIDTH_NARROW},
    {"unit-wide", ULISTFMT_TYPE_UNITS, ULISTFMT_WIDTH_WIDE},
    {"unit-short", ULISTFMT_TYPE_UNITS, ULISTFMT_WIDTH_SHORT},
    {"unit-narrow", ULISTFMT_TYPE_UNITS, ULISTFMT_WIDTH_NARROW},
};

// The locales of contexts.txt, with ca and en, which have no contextual rules.
static const char* contextLocales[] = {"es", "es_419", "es_MX", "he", "he_IL", "ca", "en"};

// The last items of contexts.txt.
static const char* contextItems[] = {
    "",       "i",      "Inés",     "inés",   "IGNACIO", "Íñigo",  "h",       "hi",
    "Hi",     "hijos",  "HIJOS",    "hielo",  "HIE",     "hiato",  "hioides", "huevo",
    "o",      "Oscar",  "otoño",    "Óscar",  "hora",    "HORA",   "ho",      "8",
    "80",     "1",      "11",       "11 años", "110",    "11a",    "y",       "yo",
    "u",      "e",      "Anna",     "123",    "-",       "יוסי",   "ְא", "﬩",
    "שׁ", "ׯ", "֑א",
};

// format formats items in the locale id and the style s,
// and reports whether it succeeded.
static bool format(const char* id, int s, const std::vector<UnicodeString>& items,
                   std::string& out) {
    UErrorCode status = U_ZERO_ERROR;
    ListFormatter* f =
        ListFormatter::createInstance(Locale(id), styles[s].type, styles[s].width, status);
    UnicodeString result;
    if (U_SUCCESS(status)) {
        f->format(items.data(), int32_t(items.size()), result, status);
    }
    delete f;
    if (U_FAILURE(status)) {
        std::cerr << id << " " << styles[s].name << ": " << u_errorName(status) << "\n";
        return false;
    }
    out.clear();
    result.toUTF8String(out);
    return true;
}

// tag returns the BCP 47 tag of the ICU locale id.
static std::string tag(const char* id) {
    UErrorCode status = U_ZERO_ERROR;
    char tag[ULOC_FULLNAME_CAPACITY];
    uloc_toLanguageTag(id, tag, sizeof tag, true, &status);
    return tag;
}

// writeLists writes the lists of A, B; A, B, C and A, B, C, D in each style of id.
static bool writeLists(const char* id) {
    std::vector<UnicodeString> items;
    std::string out;
    for (int s = 0; s < int(std::size(styles)); s++) {
        std::cout << tag(id) << "\t" << styles[s].name;
        items = {u"A", u"B"};
        for (char16_t c = u'C'; c <= u'E'; c++) {
            if (!format(id, s, items, out)) {
                return false;
            }
            std::cout << "\t" << out;
            items.push_back(UnicodeString(c));
        }
        std::cout << "\n";
    }
    return true;
}

// writeContexts writes the lists of A, X and of A, B, X in each style of id,
// for each X in contextItems.
static bool writeContexts(const char* id) {
    std::string out;
    for (int s = 0; s < int(std::size(styles)); s++) {
        for (const char* item : contextItems) {
            UnicodeString last = UnicodeString::fromUTF8(item);
            std::cout << tag(id) << "\t" << styles[s].name << "\t" << item;
            if (!format(id, s, {u"A", last}, out)) {
                return false;
            }
            std::cout << "\t" << out;
            if (!format(id, s, {u"A", u"B", last}, out)) {
                return false;
            }
            std::cout << "\t" << out << "\n";
        }
    }
    return true;
}

int main(int argc, char** argv) {
    bool contexts = argc > 1 && std::strcmp(argv[1], "contexts") == 0;
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The lists of ICU " U_ICU_VERSION ", from CLDR " << cldr << ":\n#\n";
    if (contexts) {
        std::cout << "#\t/tmp/lists contexts > contexts.txt\n"
                     "#\n"
                     "# Each line holds a locale, a type and width, an item X,\n"
                     "# and the lists of A, X and of A, B, X.\n";
        for (const char* id : contextLocales) {
            if (!writeContexts(id)) {
                return 1;
            }
        }
        return 0;
    }
    std::cout << "#\t/tmp/lists > lists.txt\n"
                 "#\n"
                 "# Each line holds a locale, a type and width,\n"
                 "# and the lists of A, B; A, B, C and A, B, C, D.\n";
    if (!writeLists("root")) {
        return 1;
    }
    for (int32_t i = 0; i < uloc_countAvailable(); i++) {
        if (!writeLists(uloc_getAvailable(i))) {
            return 1;
        }
    }
    return 0;
}
