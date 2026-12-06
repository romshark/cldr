// systems.cpp writes the test data of TestNumberingSystems with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/systems systems.cpp
//	/tmp/systems > systems.txt

#include <unicode/decimfmt.h>
#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/numfmt.h>
#include <unicode/numsys.h>
#include <unicode/strenum.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// The skeletons and numbers that show every symbol and pattern, with (scientific)
// for the scientific format of the locale.
static const struct {
    const char* skeleton;
    const char* number;
} cases[] = {
    {"", "-1234567.891"},
    {"", "NaN"},
    {"percent scale/100", "-0.12"},
    {"permille", "-1234.5"},
    {"sign-always", "1234.5"},
    {"scientific", "-1234.5"},
    {"(scientific)", "-0.012345"},
    {"currency/EUR", "-1234567.5"},
    {"currency/EUR sign-accounting", "-1234567.5"},
    {"compact-short", "-1234567"},
    {"compact-long", "1234"},
    {"currency/EUR compact-short", "1234567"},
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// check exits with the error of what if status is a failure.
static void check(UErrorCode status, const std::string& what) {
    if (U_FAILURE(status)) {
        std::cerr << what << ": " << u_errorName(status) << "\n";
        exit(1);
    }
}

// scientific returns the formatter of the scientific format of the locale.
static LocalizedNumberFormatter scientific(const Locale& loc) {
    UErrorCode status = U_ZERO_ERROR;
    LocalPointer<NumberFormat> f(NumberFormat::createInstance(loc, UNUM_SCIENTIFIC, status));
    check(status, loc.getName());
    const LocalizedNumberFormatter* n =
        static_cast<DecimalFormat*>(f.getAlias())->toNumberFormatter(status);
    check(status, loc.getName());
    return *n;
}

// formats returns the formats of the cases for the tag, each after a tab.
static std::string formats(const std::string& tag) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    std::string line;
    for (const auto& c : cases) {
        UParseError parseError;
        LocalizedNumberFormatter f =
            std::string(c.skeleton) == "(scientific)"
                ? scientific(loc)
                : NumberFormatter::forSkeleton(c.skeleton, parseError, status).locale(loc);
        line += "\t" + utf8(f.formatDouble(std::stod(c.number), status).toTempString(status));
    }
    check(status, tag);
    return line;
}

// transliterate returns line with the ASCII digits replaced by digits.
static std::string transliterate(const std::string& line, const UnicodeString& digits) {
    UnicodeString s = UnicodeString::fromUTF8(line), out;
    for (int32_t i = 0; i < s.length(); i++) {
        UChar c = s[i];
        if ('0' <= c && c <= '9') {
            out += digits.char32At(digits.moveIndex32(0, c - '0'));
        } else {
            out += c;
        }
    }
    return utf8(out);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The formats of tags with the keyword nu in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/systems > systems.txt\n"
                 "#\n"
                 "# Each line holds a tag with nu, then the format of each case:";
    for (const auto& c : cases) {
        std::cout << "\n#\t" << (*c.skeleton ? c.skeleton : "(none)") << "\t" << c.number;
    }
    std::cout << "\n"
                 "# Lines equal to those of the locale in latn with the digits of nu,\n"
                 "# or to those of the parent by truncation, are left out.\n";

    // The numeric numbering systems but latn, with their digits.
    std::map<std::string, UnicodeString> systems;
    LocalPointer<StringEnumeration> names(NumberingSystem::getAvailableNames(status));
    check(status, "numbering systems");
    while (const char* name = names->next(nullptr, status)) {
        LocalPointer<NumberingSystem> s(NumberingSystem::createInstanceByName(name, status));
        check(status, name);
        if (!s->isAlgorithmic() && std::string(name) != "latn") {
            systems[name] = s->getDescription();
        }
    }

    // Every locale of ICU, sorted, so that parents come first.
    std::set<std::string> tags = {"und"};
    int32_t count;
    const Locale* available = Locale::getAvailableLocales(count);
    for (int32_t i = 0; i < count; i++) {
        // en-US-u-va-posix, which cldr-json lacks, has -u- already.
        std::string tag = available[i].toLanguageTag<std::string>(status);
        if (tag.find("-u-") == std::string::npos) {
            tags.insert(tag);
        }
    }
    check(status, "locales");

    std::map<std::string, std::string> written;
    for (const std::string& tag : tags) {
        std::string latn = formats(tag + "-u-nu-latn");
        std::string parent;
        for (std::string p = tag; p != "und" && parent.empty();) {
            size_t i = p.rfind('-');
            p = i != std::string::npos ? p.substr(0, i) : "und";
            if (tags.count(p) != 0) {
                parent = p;
            }
        }
        for (const auto& [name, digits] : systems) {
            std::string nu = tag + "-u-nu-" + name;
            std::string line = formats(nu);
            if (line == transliterate(latn, digits)) {
                continue;
            }
            auto p = written.find(parent + "-u-nu-" + name);
            if (p != written.end() && p->second == line) {
                continue;
            }
            written[nu] = line;
            std::cout << nu << line << "\n";
        }
    }
    return 0;
}
