// regions.cpp writes the test data of TestRegionsICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/regions regions.cpp
//	/tmp/regions > regions.txt

#include <unicode/region.h>
#include <unicode/strenum.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <map>
#include <set>
#include <string>

using namespace icu;

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The regions of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/regions > regions.txt\n"
                 "#\n"
                 "# Each line holds a region and the regions that\n"
                 "# Region::getContainedRegions returns, sorted. Deprecated regions,\n"
                 "# such as SU, are left out.\n";

    std::map<std::string, std::set<std::string>> regions;
    for (int t = URGN_UNKNOWN; t < URGN_DEPRECATED; t++) {
        StringEnumeration* codes = Region::getAvailable((URegionType)t, status);
        const char* code;
        while ((code = codes->next(nullptr, status)) != nullptr) {
            const Region* r = Region::getInstance(code, status);
            StringEnumeration* contained = r->getContainedRegions(status);
            std::set<std::string>& sub = regions[code];
            const char* c;
            while ((c = contained->next(nullptr, status)) != nullptr) {
                sub.insert(c);
            }
            delete contained;
        }
        delete codes;
    }
    if (U_FAILURE(status)) {
        std::cerr << u_errorName(status) << "\n";
        return 1;
    }
    for (const auto& [code, sub] : regions) {
        std::cout << code;
        const char* sep = "\t";
        for (const std::string& s : sub) {
            std::cout << sep << s;
            sep = " ";
        }
        std::cout << "\n";
    }
    return 0;
}
