//go:build ignore

// icu.cpp writes icu.json, the data of locales in the numbering systems they
// don't use, which ICU4C has from CLDR and cldr-json lacks:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/icu icu.cpp
//	/tmp/icu > icu.json
//
// A locale uses latn and its default, native, traditional and finance numbering
// systems. root.json holds the data of the root locale, whose numbering systems
// alias latn but for arab and arabext.

#include <unicode/locid.h>
#include <unicode/numsys.h>
#include <unicode/uchar.h>
#include <unicode/uloc.h>
#include <unicode/unistr.h>
#include <unicode/ures.h>

#include <algorithm>
#include <cstdio>
#include <iostream>
#include <map>
#include <set>
#include <string>

using namespace icu;

// A system holds the data of a locale in a numbering system, by the keys of
// numbers.json.
struct System {
    std::map<std::string, std::string> symbols, patterns;
    std::map<std::string, std::map<std::string, std::string>> compact;
};

static const char* const symbolKeys[] = {
    "decimal", "group", "currencyDecimal", "currencyGroup", "percentSign", "perMille",
    "plusSign", "minusSign", "approximatelySign", "exponential", "infinity", "nan",
};

static const char* const patternKeys[] = {
    "decimalFormat", "percentFormat", "currencyFormat", "accountingFormat",
    "scientificFormat",
};

// The compact patterns of numbers.json and their paths in ICU.
static const struct {
    const char* key;
    const char* path;
} compactKeys[] = {
    {"compactShort", "patternsShort/decimalFormat"},
    {"compactLong", "patternsLong/decimalFormat"},
    {"compactCurrency", "patternsShort/currencyFormat"},
};

// check exits with the error of what if status is a failure.
static void check(UErrorCode status, const std::string& what) {
    if (U_FAILURE(status)) {
        std::cerr << what << ": " << u_errorName(status) << "\n";
        exit(1);
    }
}

static std::string utf8(const UChar* s, int32_t len) {
    std::string out;
    return UnicodeString(false, s, len).toUTF8String(out);
}

// at returns the resource at the path under NumberElements in r, or nullptr
// if r lacks it.
static UResourceBundle* at(UResourceBundle* r, const std::string& path) {
    UErrorCode status = U_ZERO_ERROR;
    UResourceBundle* b = ures_getByKey(r, "NumberElements", nullptr, &status);
    for (size_t i = 0, j; U_SUCCESS(status) && i < path.size(); i = j + 1) {
        j = std::min(path.find('/', i), path.size());
        b = ures_getByKey(b, path.substr(i, j - i).c_str(), b, &status);
    }
    if (U_FAILURE(status)) {
        ures_close(b);
        return nullptr;
    }
    return b;
}

// get returns the string at the path under NumberElements in r, or ""
// if r lacks it.
static std::string get(UResourceBundle* r, const std::string& path) {
    UResourceBundle* b = at(r, path);
    std::string s;
    if (b != nullptr && ures_getType(b) == URES_STRING) {
        UErrorCode status = U_ZERO_ERROR;
        int32_t len;
        const UChar* u = ures_getString(b, &len, &status);
        s = utf8(u, len);
    }
    ures_close(b);
    return s;
}

// own returns the data of the bundle r of a locale in the numbering system ns.
static System own(UResourceBundle* r, const std::string& ns) {
    System s;
    std::string base = ns + "/";
    for (const char* k : symbolKeys) {
        if (std::string v = get(r, base + "symbols/" + k); !v.empty()) s.symbols[k] = v;
    }
    for (const char* k : patternKeys) {
        if (std::string v = get(r, base + "patterns/" + k); !v.empty()) s.patterns[k] = v;
    }
    if (std::string v = get(r, base + "miscPatterns/range"); !v.empty()) {
        s.patterns["rangePattern"] = v;
    }
    for (const auto& c : compactKeys) {
        UResourceBundle* powers = at(r, base + c.path);
        UErrorCode status = U_ZERO_ERROR;
        for (int32_t i = 0; powers != nullptr && i < ures_getSize(powers); i++) {
            UResourceBundle* forms = ures_getByIndex(powers, i, nullptr, &status);
            for (int32_t j = 0; j < ures_getSize(forms); j++) {
                UResourceBundle* f = ures_getByIndex(forms, j, nullptr, &status);
                int32_t len;
                const UChar* u = ures_getString(f, &len, &status);
                s.compact[c.key][std::string(ures_getKey(forms)) + "-count-" + ures_getKey(f)] =
                    utf8(u, len);
                ures_close(f);
            }
            ures_close(forms);
        }
        ures_close(powers);
    }
    return s;
}

// quote returns s as a JSON string, with escapes for the invisible characters.
static std::string quote(const std::string& s) {
    std::string out = "\"";
    UnicodeString u = UnicodeString::fromUTF8(s);
    for (int32_t i = 0; i < u.length(); i = u.moveIndex32(i, 1)) {
        UChar32 c = u.char32At(i);
        int8_t type = u_charType(c);
        if (c == '"' || c == '\\') {
            out += '\\';
            out += char(c);
        } else if (c < 0x20 || type == U_FORMAT_CHAR ||
                   (type == U_SPACE_SEPARATOR && c != ' ')) {
            char buf[8];
            snprintf(buf, sizeof buf, "\\u%04x", c);
            out += buf;
        } else {
            std::string b;
            UnicodeString(c).toUTF8String(b);
            out += b;
        }
    }
    return out + "\"";
}

static void writeMap(const std::string& key, const std::map<std::string, std::string>& m,
                     const std::string& indent, bool& first) {
    if (m.empty()) return;
    std::cout << (first ? "" : ",") << "\n" << indent << quote(key) << ": {";
    first = false;
    bool f = true;
    for (const auto& [k, v] : m) {
        std::cout << (f ? "" : ",") << "\n" << indent << "    " << quote(k) << ": " << quote(v);
        f = false;
    }
    std::cout << "\n" << indent << "}";
}

int main() {
    // The available locales and their parents by truncation.
    std::set<std::string> ids;
    for (int32_t i = 0; i < uloc_countAvailable(); i++) {
        std::string id = uloc_getAvailable(i);
        for (size_t j; ids.insert(id).second && (j = id.rfind('_')) != std::string::npos;) {
            id = id.substr(0, j);
        }
    }
    std::map<std::string, std::map<std::string, System>> locales;
    for (const std::string& id : ids) {
        std::set<std::string> used = {"latn"};
        for (const char* k : {"", "native", "traditional", "finance"}) {
            UErrorCode status = U_ZERO_ERROR;
            Locale l(id.c_str());
            if (*k) l.setKeywordValue("numbers", k, status);
            LocalPointer<NumberingSystem> s(NumberingSystem::createInstance(l, status));
            check(status, id + " " + k);
            used.insert(s->getName());
        }
        UErrorCode status = U_ZERO_ERROR;
        UResourceBundle* direct = ures_openDirect(nullptr, id.c_str(), &status);
        UResourceBundle* elements = ures_getByKey(direct, "NumberElements", nullptr, &status);
        if (status == U_MISSING_RESOURCE_ERROR) {
            status = U_ZERO_ERROR;
        }
        check(status, id);
        for (int32_t i = 0; elements != nullptr && i < ures_getSize(elements); i++) {
            UResourceBundle* system = ures_getByIndex(elements, i, nullptr, &status);
            std::string ns = ures_getKey(system);
            if (ures_getType(system) == URES_TABLE && ns != "minimalPairs" && !used.count(ns)) {
                System s = own(direct, ns);
                if (!s.symbols.empty() || !s.patterns.empty() || !s.compact.empty()) {
                    char tag[ULOC_FULLNAME_CAPACITY];
                    UErrorCode st = U_ZERO_ERROR;
                    uloc_toLanguageTag(id.c_str(), tag, sizeof tag, true, &st);
                    locales[tag][ns] = s;
                }
            }
            ures_close(system);
        }
        check(status, id);
        ures_close(elements);
        ures_close(direct);
    }
    locales.erase("und");

    std::cout << "{";
    bool firstLocale = true;
    for (const auto& [tag, systems] : locales) {
        std::cout << (firstLocale ? "" : ",") << "\n    " << quote(tag) << ": {";
        firstLocale = false;
        bool firstSystem = true;
        for (const auto& [ns, s] : systems) {
            std::cout << (firstSystem ? "" : ",") << "\n        " << quote(ns) << ": {";
            firstSystem = false;
            bool first = true;
            writeMap("symbols", s.symbols, "            ", first);
            for (const auto& [k, v] : s.patterns) {
                std::cout << (first ? "" : ",") << "\n            " << quote(k) << ": "
                          << quote(v);
                first = false;
            }
            for (const auto& [k, m] : s.compact) writeMap(k, m, "            ", first);
            std::cout << "\n        }";
        }
        std::cout << "\n    }";
    }
    std::cout << "\n}\n";
}
