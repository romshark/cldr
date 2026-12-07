// genders.cpp writes the test data of TestGendersICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/genders genders.cpp
//	/tmp/genders > genders.txt

#include <unicode/locid.h>
#include <unicode/measunit.h>
#include <unicode/numberformatter.h>
#include <unicode/udisplayoptions.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <cstring>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;
using namespace icu::number;

// gender returns the noun class of unit in loc and width, or - for none.
static std::string gender(const Locale& loc, const MeasureUnit& unit, UNumberUnitWidth width) {
    UErrorCode status = U_ZERO_ERROR;
    FormattedNumber r =
        NumberFormatter::with().unit(unit).unitWidth(width).locale(loc).formatDouble(1, status);
    UDisplayOptionsNounClass c = r.getNounClass(status);
    if (U_FAILURE(status)) {
        std::cerr << loc.getName() << " " << unit.getIdentifier() << ": " << u_errorName(status)
                  << "\n";
        exit(1);
    }
    return c == UDISPOPT_NOUN_CLASS_UNDEFINED ? "-" : udispopt_getNounClassIdentifier(c);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The genders of units in ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/genders > genders.txt\n"
                 "#\n"
                 "# The first line lists the units, and each other line holds a locale and\n"
                 "# the gender of each unit, or - for none. A locale leaves out the line\n"
                 "# of its parent by truncation.\n";

    int32_t n = MeasureUnit::getAvailable(nullptr, 0, status);
    status = U_ZERO_ERROR;
    std::vector<MeasureUnit> available(n);
    MeasureUnit::getAvailable(available.data(), n, status);
    std::vector<MeasureUnit> units;
    std::cout << "units";
    for (const MeasureUnit& u : available) {
        if (std::strcmp(u.getType(), "currency") != 0 && std::strcmp(u.getType(), "none") != 0) {
            units.push_back(u);
            std::cout << "\t" << u.getIdentifier();
        }
    }
    std::cout << "\n";

    // Every locale of ICU, sorted after und, so that parents come first.
    std::set<std::string> sorted;
    int32_t count;
    const Locale* locales = Locale::getAvailableLocales(count);
    for (int32_t i = 0; i < count; i++) {
        sorted.insert(locales[i].toLanguageTag<std::string>(status));
    }
    sorted.erase("und");
    std::vector<std::string> tags = {"und"};
    tags.insert(tags.end(), sorted.begin(), sorted.end());
    std::map<std::string, std::string> lines;
    for (const std::string& tag : tags) {
        Locale loc = Locale::forLanguageTag(tag, status);
        std::string line;
        for (const MeasureUnit& u : units) {
            // As in ICU's getMeasureData, short names take the gender of long ones,
            // except percentages, which ICU writes without unit names.
            std::string g = gender(loc, u, UNUM_UNIT_WIDTH_FULL_NAME);
            bool percent = std::strcmp(u.getSubtype(), "percent") == 0 ||
                           std::strcmp(u.getSubtype(), "permille") == 0;
            if (!percent && gender(loc, u, UNUM_UNIT_WIDTH_SHORT) != g) {
                std::cerr << tag << " " << u.getIdentifier() << ": short gender\n";
                return 1;
            }
            line += "\t" + g;
        }
        lines[tag] = line;
        std::string parent = "und";
        for (std::string p = tag; p.rfind('-') != std::string::npos;) {
            p = p.substr(0, p.rfind('-'));
            if (lines.count(p) != 0) {
                parent = p;
                break;
            }
        }
        if (tag == "und" || lines[parent] != line) {
            std::cout << tag << line << "\n";
        }
    }
    return U_FAILURE(status) ? 1 : 0;
}
