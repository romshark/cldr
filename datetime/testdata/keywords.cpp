// keywords.cpp writes the test data of the keywords hc and nu with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/keywords keywords.cpp
//	/tmp/keywords > keywords.txt

#include <unicode/dcfmtsym.h>
#include <unicode/dtptngen.h>
#include <unicode/locid.h>
#include <unicode/numsys.h>
#include <unicode/simpletz.h>
#include <unicode/smpdtfmt.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <set>
#include <string>
#include <vector>

using namespace icu;

static const char* const hourCycles[] = {"h11", "h12", "h23", "h24"};

// Values of the keyword nu for every locale. Other numbering systems have lines
// in only some.
static const char* const keywords[] = {"latn", "native", "traditio", "finance"};

// Locales with hours other than their region's or patterns with the hour first,
// for skeletons.
static const char* const skeletonLocales[] = {
    "und", "ar", "bg", "de", "en", "en-GB", "es-419", "fr", "fr-CA", "hi", "ja", "ko",
    "ta", "zh", "zh-Hant",
};

// Skeletons with hours, and some with other fields.
static const char* const skeletons[] = {
    "j", "jj", "jm", "jms", "jjjm", "J", "Jm", "h", "hm", "H", "Hm", "K", "Km", "k",
    "km", "Bhm", "Ehm", "EHm", "jmv", "jmz", "hmsSSS", "yMMMdjm", "yMMMMEEEEdjmz",
};

// An afternoon at an offset with minutes, and the first hour of a day.
static const struct {
    UDate date;
    int32_t offset;  // In minutes.
} times[] = {
    {1796495645678.0, -(3 * 60 + 30)},  // 2026-12-05T15:04:05.678-03:30
    {1799017687009.0, 60},              // 2027-01-04T00:08:07.009+01:00
};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

// check writes the error of status for what and exits, if status is a failure.
static void check(UErrorCode status, const std::string& what) {
    if (U_FAILURE(status)) {
        std::cerr << what << ": " << u_errorName(status) << "\n";
        exit(1);
    }
}

// newLocale returns the locale of tag with the Gregorian calendar and the keyword
// key, unless value is empty.
static Locale newLocale(const std::string& tag, const char* key, const char* value) {
    UErrorCode status = U_ZERO_ERROR;
    Locale loc = Locale::forLanguageTag(tag, status);
    loc.setUnicodeKeywordValue("ca", "gregory", status);
    if (value[0] != 0) {
        loc.setUnicodeKeywordValue(key, value, status);
    }
    check(status, tag);
    return loc;
}

// format returns the times in pattern, each after a tab.
static std::string format(const UnicodeString& pattern, const Locale& loc) {
    UErrorCode status = U_ZERO_ERROR;
    SimpleDateFormat f(pattern, loc, status);
    std::string line;
    for (const auto& t : times) {
        f.adoptTimeZone(new SimpleTimeZone(t.offset * 60 * 1000, "Custom"));
        UnicodeString s;
        f.format(t.date, s);
        line += "\t" + utf8(s);
    }
    check(status, utf8(pattern));
    return line;
}

// parent returns the nearest parent of tag by truncation in lines, or "".
static std::string parent(const std::string& tag, const std::map<std::string, std::string>& lines) {
    for (std::string p = tag; p != "und";) {
        size_t i = p.rfind('-');
        p = i != std::string::npos ? p.substr(0, i) : "und";
        if (lines.count(p) != 0) {
            return p;
        }
    }
    return "";
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The formats of tags with the keywords hc and nu in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/keywords > keywords.txt\n"
                 "#\n"
                 "# Lines of kind time hold a tag with hc and its 4 time formats,\n"
                 "# from full to short. A tag leaves out lines equal to its parent's\n"
                 "# by truncation.\n"
                 "#\n"
                 "# Lines of kind skeleton hold a tag, a skeleton, its pattern, and the times\n"
                 "# 2026-12-05T15:04:05.678-03:30 and 2027-01-04T00:08:07.009+01:00 in it.\n"
                 "#\n"
                 "# Lines of kind digits hold a tag with nu and the first of those times\n"
                 "# in its short date and full time formats and in the skeleton HmsSSS.\n"
                 "# Algorithmic numbering systems, such as roman, have none. With latn,\n"
                 "# native, traditio and finance, a tag leaves out lines equal to its\n"
                 "# parent's by truncation. Other numbering systems have lines in en,\n"
                 "# in some locales for arab and arabext, and where a decimal separator\n"
                 "# differs from the parent's.\n";

    // The tags of the locales that ICU has, und first and then sorted, so that
    // parents come first.
    std::vector<std::string> tags;
    int32_t n;
    const Locale* available = Locale::getAvailableLocales(n);
    for (int32_t i = 0; i < n; i++) {
        tags.push_back(available[i].toLanguageTag<std::string>(status));
    }
    check(status, "available locales");
    std::sort(tags.begin(), tags.end());
    tags.insert(tags.begin(), "und");

    for (const char* hc : hourCycles) {
        std::map<std::string, std::string> lines;
        for (const std::string& tag : tags) {
            if (tag.find("-u-") != std::string::npos) {
                continue;
            }
            Locale loc = newLocale(tag, "hc", hc);
            std::string line;
            for (int i = DateFormat::kFull; i <= DateFormat::kShort; i++) {
                LocalPointer<DateFormat> f(
                    DateFormat::createTimeInstance((DateFormat::EStyle)i, loc));
                UnicodeString p;
                static_cast<SimpleDateFormat*>(f.getAlias())->toPattern(p);
                line += "\t" + utf8(p);
            }
            std::string p = parent(tag, lines);
            lines[tag] = line;
            if (p.empty() || lines[p] != line) {
                std::cout << "time\t" << tag << "-u-hc-" << hc << line << "\n";
            }
        }
    }

    for (const char* hc : hourCycles) {
        for (const char* tag : skeletonLocales) {
            Locale loc = newLocale(tag, "hc", hc);
            LocalPointer<DateTimePatternGenerator> gen(
                DateTimePatternGenerator::createInstance(loc, status));
            check(status, tag);
            for (const char* skeleton : skeletons) {
                UnicodeString pattern = gen->getBestPattern(UnicodeString(skeleton), status);
                check(status, skeleton);
                std::cout << "skeleton\t" << tag << "-u-hc-" << hc << "\t" << skeleton << "\t"
                          << utf8(pattern) << format(pattern, loc) << "\n";
            }
        }
    }
    // digits returns the times in the formats of tag with the keyword nu, unless
    // nu is empty, or "" if its numbering system is algorithmic.
    auto digits = [&](const std::string& tag, const char* nu) -> std::string {
        Locale loc = newLocale(tag, "nu", nu);
        LocalPointer<NumberingSystem> ns(NumberingSystem::createInstance(loc, status));
        check(status, tag + " " + nu);
        if (ns->isAlgorithmic()) {
            return "";
        }
        SimpleTimeZone zone(times[0].offset * 60 * 1000, "Custom");
        std::string line;
        for (auto f : {DateFormat::createDateInstance(DateFormat::kShort, loc),
                       DateFormat::createTimeInstance(DateFormat::kFull, loc)}) {
            LocalPointer<DateFormat> format(f);
            format->setTimeZone(zone);
            UnicodeString s;
            format->format(times[0].date, s);
            line += "\t" + utf8(s);
        }
        LocalPointer<DateTimePatternGenerator> gen(
            DateTimePatternGenerator::createInstance(loc, status));
        UnicodeString pattern = gen->getBestPattern(u"HmsSSS", status);
        check(status, tag + " " + nu);
        std::string s = format(pattern, loc);
        return line + s.substr(0, s.find('\t', 1));
    };
    // Lines where those values change the formats, without those of parents.
    for (const char* nu : keywords) {
        std::map<std::string, std::string> lines;
        for (const std::string& tag : tags) {
            if (tag.find("-u-") != std::string::npos) {
                continue;
            }
            std::string line = digits(tag, nu);
            std::string p = parent(tag, lines);
            lines[tag] = line;
            if (!line.empty() && line != digits(tag, "") && (p.empty() || lines[p] != line)) {
                std::cout << "digits\t" << tag << "-u-nu-" << nu << line << "\n";
            }
        }
    }

    // decimal returns the decimal separator of tag with the numbering system nu.
    auto decimal = [&](const std::string& tag, const std::string& nu) -> std::string {
        DecimalFormatSymbols symbols(newLocale(tag, "nu", nu.c_str()), status);
        check(status, tag + " " + nu);
        return utf8(symbols.getSymbol(DecimalFormatSymbols::kDecimalSeparatorSymbol));
    };
    std::map<std::string, std::string> latn;
    for (const std::string& tag : tags) {
        latn[tag] = decimal(tag, "latn");
    }
    std::vector<std::string> systems;
    StringEnumeration* names = NumberingSystem::getAvailableNames(status);
    check(status, "numbering systems");
    for (const char* nu; (nu = names->next(nullptr, status)) != nullptr;) {
        LocalPointer<NumberingSystem> ns(NumberingSystem::createInstanceByName(nu, status));
        check(status, nu);
        if (!ns->isAlgorithmic()) {
            systems.push_back(nu);
        }
    }
    delete names;
    // Lines of each numeric numbering system in en, of arab and arabext in some
    // locales, and of locales whose decimal separator differs from their parent's,
    // unless both use that of latn, as for numbering systems without symbols.
    // oc-ES is left out, as in gendatetime.
    std::set<std::string> sample(std::begin(skeletonLocales), std::end(skeletonLocales));
    for (const std::string& nu : systems) {
        bool arabic = nu == "arab" || nu == "arabext";
        std::map<std::string, std::string> decimals;
        for (const std::string& tag : tags) {
            if (tag.find("-u-") != std::string::npos) {
                continue;
            }
            std::string d = decimal(tag, nu);
            std::string p = parent(tag, decimals);
            decimals[tag] = d;
            bool own = p.empty() ? d != latn[tag]
                                 : d != decimals[p] && (d != latn[tag] || decimals[p] != latn[p]);
            if (tag == "en" || arabic && sample.count(tag) != 0 || own && tag != "oc-ES") {
                std::cout << "digits\t" << tag << "-u-nu-" << nu << digits(tag, nu.c_str())
                          << "\n";
            }
        }
    }
    return 0;
}
