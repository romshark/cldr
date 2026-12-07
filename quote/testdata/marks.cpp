// marks.cpp writes the test data of TestMarksICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/marks marks.cpp
//	/tmp/marks > marks.txt

#include <unicode/uloc.h>
#include <unicode/ulocdata.h>
#include <unicode/unistr.h>
#include <unicode/uversion.h>

#include <iostream>
#include <string>

using namespace icu;

static const ULocaleDataDelimiterType types[] = {
    ULOCDATA_QUOTATION_START,
    ULOCDATA_QUOTATION_END,
    ULOCDATA_ALT_QUOTATION_START,
    ULOCDATA_ALT_QUOTATION_END,
};

// write writes the BCP 47 tag of the ICU locale id and its quotation marks.
static bool write(const char* id) {
    UErrorCode status = U_ZERO_ERROR;
    char tag[ULOC_FULLNAME_CAPACITY];
    uloc_toLanguageTag(id, tag, sizeof tag, true, &status);
    ULocaleData* data = ulocdata_open(id, &status);
    std::cout << tag;
    for (ULocaleDataDelimiterType type : types) {
        UChar mark[16];
        int32_t n = ulocdata_getDelimiter(data, type, mark, 16, &status);
        std::string s;
        UnicodeString(mark, n).toUTF8String(s);
        std::cout << "\t" << s;
    }
    std::cout << "\n";
    ulocdata_close(data);
    if (U_FAILURE(status)) {
        std::cerr << id << ": " << u_errorName(status) << "\n";
        return false;
    }
    return true;
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The quotation marks of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/marks > marks.txt\n"
                 "#\n"
                 "# Each line holds a locale and the marks that ulocdata_getDelimiter\n"
                 "# returns: start, end, alternate start and alternate end.\n";
    if (!write("root")) {
        return 1;
    }
    for (int32_t i = 0; i < uloc_countAvailable(); i++) {
        if (!write(uloc_getAvailable(i))) {
            return 1;
        }
    }
    return 0;
}
