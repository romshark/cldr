// weeks.cpp writes the test data of TestWeeksICU and TestWeekNumberICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/weeks weeks.cpp
//	/tmp/weeks > weeks.txt

#include <unicode/calendar.h>
#include <unicode/gregocal.h>
#include <unicode/locid.h>
#include <unicode/region.h>
#include <unicode/strenum.h>
#include <unicode/timezone.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <iostream>
#include <memory>
#include <set>
#include <string>
#include <vector>

using namespace icu;

static const char* const days[] = {"sun", "mon", "tue", "wed", "thu", "fri", "sat"};

// Locales other than und-XX: without regions, with regions of digits, and with
// the keywords fw, rg and sd.
static const std::vector<std::string> locales = {
    "und", "en", "de", "ar", "fa", "he", "hi", "pt", "zh-Hant", "qaa", "en-001",
    "en-150", "es-419", "en-US-u-fw-mon", "de-u-fw-sun", "ar-EG-u-fw-mon",
    "en-u-fw-xyz", "en-u-rg-gbzzzz", "en-GB-u-rg-uszzzz", "de-u-rg-mxzzzz",
    "en-u-rg-ezzzzz", "en-u-rg-zzzzzz", "und-u-sd-gbsct", "en-US-u-sd-gbsct",
    "en-US-u-fw-sat-rg-dezzzz",
};

// 28 years start on every weekday, both in common and in leap years.
static const int firstYear = 2000, lastYear = 2027;

static bool check(UErrorCode status, const std::string& what) {
    if (U_FAILURE(status)) {
        std::cerr << what << ": " << u_errorName(status) << "\n";
    }
    return U_SUCCESS(status);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The week data of ICU " U_ICU_VERSION ", from CLDR " << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/weeks > weeks.txt\n"
                 "#\n"
                 "# Lines of kind locale hold a locale and the first day of the week,\n"
                 "# the days that week 1 needs and the weekend of its Calendar.\n"
                 "#\n"
                 "# Lines of kind week hold a first day of the week, the days that\n"
                 "# week 1 needs, a year, and the weeks of January 1 to 7 and\n"
                 "# December 25 to 31, with - for a week of the previous year\n"
                 "# and + for one of the next.\n";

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
        Locale l = Locale::forLanguageTag(tag, status);
        std::unique_ptr<Calendar> cal(Calendar::createInstance(l, status));
        UCalendarDaysOfWeek first = cal->getFirstDayOfWeek(status);
        if (!check(status, tag)) {
            return 1;
        }
        std::cout << "locale\t" << tag << "\t" << days[first - UCAL_SUNDAY] << "\t"
                  << int(cal->getMinimalDaysInFirstWeek()) << "\t";
        const char* sep = "";
        for (int d = UCAL_SUNDAY; d <= UCAL_SATURDAY; d++) {
            UCalendarWeekdayType type =
                cal->getDayOfWeekType(static_cast<UCalendarDaysOfWeek>(d), status);
            if (type != UCAL_WEEKDAY) {
                std::cout << sep << days[d - UCAL_SUNDAY];
                sep = " ";
            }
        }
        std::cout << "\n";
    }

    GregorianCalendar cal(TimeZone::getGMT()->clone(), Locale::getRoot(), status);
    for (int first = UCAL_SUNDAY; first <= UCAL_SATURDAY; first++) {
        for (int minDays = 1; minDays <= 7; minDays++) {
            cal.setFirstDayOfWeek(static_cast<UCalendarDaysOfWeek>(first));
            cal.setMinimalDaysInFirstWeek(static_cast<uint8_t>(minDays));
            for (int year = firstYear; year <= lastYear; year++) {
                std::cout << "week\t" << days[first - UCAL_SUNDAY] << "\t" << minDays
                          << "\t" << year << "\t";
                for (int i = 0; i < 14; i++) {
                    cal.clear();
                    if (i < 7) {
                        cal.set(year, UCAL_JANUARY, 1 + i);
                    } else {
                        cal.set(year, UCAL_DECEMBER, 18 + i);
                    }
                    int32_t week = cal.get(UCAL_WEEK_OF_YEAR, status);
                    int32_t y = cal.get(UCAL_YEAR_WOY, status);
                    if (!check(status, "week")) {
                        return 1;
                    }
                    std::cout << (i > 0 ? " " : "") << week
                              << (y < year ? "-" : y > year ? "+" : "");
                }
                std::cout << "\n";
            }
        }
    }
    return 0;
}
