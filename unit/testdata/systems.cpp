// systems.cpp writes the test data of TestSystemsICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/systems systems.cpp
//	/tmp/systems > systems.txt

#include <unicode/region.h>
#include <unicode/strenum.h>
#include <unicode/ulocdata.h>
#include <unicode/ures.h>
#include <unicode/uversion.h>

#include <iostream>
#include <set>
#include <string>
#include <vector>

using namespace icu;

// Locales other than und-XX: without regions, with regions of digits, and with
// the keywords rg and sd. ICU ignores the keyword ms.
static const std::vector<std::string> locales = {
    "und", "en", "en-001", "en-150", "es-419", "es-MX", "fr-CA", "my", "de", "zh-TW",
    "ar", "qaa", "en-u-rg-gbzzzz", "en-GB-u-rg-uszzzz", "de-u-rg-mxzzzz",
    "en-u-rg-ezzzzz", "en-u-rg-zzzzzz", "und-u-sd-gbsct", "en-US-u-sd-gbsct",
};

static const char* const systems[] = {"metric", "ussystem", "uksystem"};

// temperature returns the measurement system of temperatures in region,
// which ICU holds but doesn't expose, or else that of region.
static std::string temperature(const std::string& region, UMeasurementSystem system) {
    UErrorCode status = U_ZERO_ERROR;
    UResourceBundle* rb = ures_openDirect(nullptr, "supplementalData", &status);
    ures_getByKey(rb, "measurementData", rb, &status);
    ures_getByKey(rb, region.c_str(), rb, &status);
    ures_getByKey(rb, "MeasurementSystemCategory", rb, &status);
    ures_getByKey(rb, "temperature", rb, &status);
    int32_t t = ures_getInt(rb, &status);
    ures_close(rb);
    return systems[U_SUCCESS(status) ? t : system];
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The measurement systems of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/systems > systems.txt\n"
                 "#\n"
                 "# Each line holds a locale, the measurement system and paper size\n"
                 "# that ulocdata_getMeasurementSystem and ulocdata_getPaperSize return,\n"
                 "# and for the locale und of a region, the measurement system of\n"
                 "# temperatures in its measurementData.\n";

    std::set<std::string> regions;
    StringEnumeration* codes = Region::getAvailable(URGN_TERRITORY, status);
    const char* code;
    while ((code = codes->next(nullptr, status)) != nullptr) {
        regions.insert(code);
    }
    delete codes;
    std::vector<std::string> tags = locales;
    for (const std::string& r : regions) {
        tags.push_back("und-" + r);
    }
    for (const std::string& tag : tags) {
        UMeasurementSystem system = ulocdata_getMeasurementSystem(tag.c_str(), &status);
        int32_t height, width;
        ulocdata_getPaperSize(tag.c_str(), &height, &width, &status);
        if (U_FAILURE(status) || system < UMS_SI || system > UMS_UK) {
            std::cerr << tag << ": " << u_errorName(status) << "\n";
            return 1;
        }
        std::cout << tag << "\t" << systems[system] << "\t";
        if (height == 297 && width == 210) {
            std::cout << "A4";
        } else if (height == 279 && width == 216) {
            std::cout << "US-Letter";
        } else {
            std::cout << height << "x" << width;
        }
        if (tag.rfind("und-", 0) == 0 && tag.find("-u-") == std::string::npos) {
            std::cout << "\t" << temperature(tag.substr(4), system);
        }
        std::cout << "\n";
    }
    return 0;
}
