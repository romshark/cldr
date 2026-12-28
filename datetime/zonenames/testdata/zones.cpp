// zones.cpp writes the test data of TestZones with ICU4C, for the locales
// of zones.json in internal/cmd/gendatetime:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/zones zones.cpp
//	/tmp/zones $(jq -r 'keys[]' ../../../internal/cmd/gendatetime/zones.json) > zones.txt

#include <unicode/dtptngen.h>
#include <unicode/locid.h>
#include <unicode/smpdtfmt.h>
#include <unicode/strenum.h>
#include <unicode/timezone.h>
#include <unicode/ures.h>
#include <unicode/uversion.h>

#include <ctime>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;

static const char* const skeletons[] = {"z", "zzzz", "v", "vvvv", "V", "VV", "VVV", "VVVV"};

// Zones with names of metazones, short names, standard names as generic ones,
// generic location formats by region and by city, and partial location formats
// in es-MX, whose golden zone of America_Central is America/Mexico_City.
static const char* const commonZones[] = {
    "America/Chicago", "America/Los_Angeles", "America/Phoenix", "Asia/Calcutta",
    "Australia/Sydney", "Europe/Berlin", "Europe/London",
};

// Aliases, which VV writes as they are, and the other fields as their zones.
static const char* const aliases[] = {
    "Asia/Kolkata", "US/Pacific", "Europe/Kyiv", "UTC", "GMT", "EST",
};

// Locales in which to write all zones.
static const char* const zoneLocales[] = {"en", "de", "ja"};

// Tags whose region isn't that of their locale, such as MX for de.
static const char* const regionTags[] = {"de-MX", "en-MX", "fr-CA", "es-US"};

// Times at which metazones start or end, before 1970, when ICU has no
// metazones, and at wall times that golden zones repeat or skip.
static const struct {
    const char* zone;
    const char* time;
} edges[] = {
    {"Africa/Monrovia", "1972-01-07T00:44:30Z"},
    {"Africa/Monrovia", "1972-01-07T00:45:00Z"},
    {"America/Indiana/Knox", "1991-10-27T06:59:00Z"},
    {"America/Indiana/Knox", "1991-10-27T07:00:00Z"},
    {"America/Los_Angeles", "1969-12-31T23:59:59Z"},
    {"America/Los_Angeles", "1970-01-01T00:00:00Z"},
    {"Asia/Beirut", "2026-03-29T00:30:00Z"},
    {"Asia/Beirut", "2026-10-25T01:30:00Z"},
    {"Europe/Dublin", "1971-10-31T01:59:00Z"},
    {"Europe/Dublin", "1971-10-31T02:00:00Z"},
};

static const char* const times[] = {"2026-01-15T12:00:00Z", "2026-07-15T12:00:00Z"};

// parse returns the milliseconds since 1970 of t, such as 2026-01-15T12:00:00Z.
static UDate parse(const std::string& t) {
    std::tm tm = {};
    tm.tm_year = std::stoi(t.substr(0, 4)) - 1900;
    tm.tm_mon = std::stoi(t.substr(5, 2)) - 1;
    tm.tm_mday = std::stoi(t.substr(8, 2));
    tm.tm_hour = std::stoi(t.substr(11, 2));
    tm.tm_min = std::stoi(t.substr(14, 2));
    tm.tm_sec = std::stoi(t.substr(17, 2));
    return (UDate)timegm(&tm) * 1000.0;
}

// hasData reports whether ICU has the zone names of locale l, and not those
// of another locale, as for sr-Cyrl-ME, or none, as for bal-Latn.
static bool hasData(const std::string& l, const std::set<std::string>& available) {
    if (l == "und") {
        return true;
    }
    std::string name = l;
    for (auto& c : name) {
        if (c == '-') {
            c = '_';
        }
    }
    if (!available.count(name)) {
        return false;
    }
    UErrorCode status = U_ZERO_ERROR;
    UResourceBundle* r = ures_open("icudt" U_ICU_VERSION_SHORT "l-zone", name.c_str(), &status);
    std::string actual = ures_getLocaleByType(r, ULOC_ACTUAL_LOCALE, &status);
    ures_close(r);
    return actual == "root" || name.compare(0, actual.size(), actual) == 0;
}

// format returns the zone at t in the fields of skeletons, joined by " | ".
static std::string format(const char* tag, const char* zone, UDate t) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    DateTimePatternGenerator* g = DateTimePatternGenerator::createInstance(loc, status);
    std::string line;
    for (const char* s : skeletons) {
        UnicodeString pattern = g->getBestPattern(UnicodeString(s), status);
        SimpleDateFormat f(pattern, loc, status);
        f.adoptTimeZone(TimeZone::createTimeZone(zone));
        UnicodeString out;
        f.format(t, out);
        std::string field;
        out.toUTF8String(field);
        line += " | " + field;
    }
    delete g;
    if (U_FAILURE(status)) {
        std::cerr << tag << " " << zone << ": " << u_errorName(status) << "\n";
        std::exit(1);
    }
    return line;
}

// write writes, for each zone at time t, a line for each result with the tags
// that write it.
static void write(const std::vector<std::string>& zones, const std::string& t,
                  const std::vector<std::string>& tags) {
    for (const auto& zone : zones) {
        std::map<std::string, std::string> byResult;
        std::vector<std::string> order;
        for (const auto& tag : tags) {
            std::string r = format(tag.c_str(), zone.c_str(), parse(t));
            if (!byResult.count(r)) {
                order.push_back(r);
            }
            byResult[r] += " " + tag;
        }
        for (const auto& r : order) {
            std::cout << t << " " << zone << r << " |" << byResult[r] << "\n";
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
    std::vector<std::string> locales;
    for (int i = 1; i < argc; i++) {
        if (hasData(argv[i], available)) {
            locales.push_back(argv[i]);
        }
    }
    UErrorCode status = U_ZERO_ERROR;
    StringEnumeration* ids =
        TimeZone::createTimeZoneIDEnumeration(UCAL_ZONE_TYPE_CANONICAL, nullptr, nullptr, status);
    std::vector<std::string> zones;
    for (const char* id; (id = ids->next(nullptr, status)) != nullptr;) {
        zones.push_back(id);
    }
    delete ids;

    std::cout << "# The zones of ICU " << U_ICU_VERSION << ", with tz data "
              << TimeZone::getTZDataVersion(status)
              << ", in the skeletons z, zzzz, v, vvvv, V, VV, VVV and VVVV:\n"
              << "#\n"
              << "#\t/tmp/zones $(jq -r 'keys[]' ../../../internal/cmd/gendatetime/zones.json)"
              << " > zones.txt\n"
              << "#\n"
              << "# Each line holds a time, a zone, the zone in the fields, and the tags\n"
              << "# that write it so.\n";
    for (const char* t : times) {
        write(std::vector<std::string>(std::begin(commonZones), std::end(commonZones)), t,
              locales);
        write(zones, t, std::vector<std::string>(std::begin(zoneLocales), std::end(zoneLocales)));
        write(std::vector<std::string>(std::begin(aliases), std::end(aliases)), t,
              std::vector<std::string>(std::begin(zoneLocales), std::end(zoneLocales)));
        write(std::vector<std::string>(std::begin(commonZones), std::end(commonZones)), t,
              std::vector<std::string>(std::begin(regionTags), std::end(regionTags)));
    }
    for (const auto& e : edges) {
        write({e.zone}, e.time, std::vector<std::string>(std::begin(zoneLocales),
                                                         std::end(zoneLocales)));
    }
}
