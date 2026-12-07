// cases.cpp writes the test data of TestCasesICU with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/cases cases.cpp
//	/tmp/cases > cases.txt

#include <unicode/locid.h>
#include <unicode/numberformatter.h>
#include <unicode/plurrule.h>
#include <unicode/udisplayoptions.h>
#include <unicode/ulocdata.h>
#include <unicode/uversion.h>

#include <algorithm>
#include <iostream>
#include <map>
#include <string>
#include <utility>
#include <vector>

using namespace icu;
using namespace icu::number;

// The locales with cases of units, with those cases, which this lists
// in internal/cmd/genunit:
//
//	jq -r '.locales | to_entries[] | [.key, ([.value.long // {} | .[] | keys[]
//	  | select(test("^[a-z]+-")) | sub("-.*"; "")] | unique | join(" "))]
//	  | select(.[1] != "") | join(": ")' units.json
//
// en and fr have none, de-CH and ru-UA inherit theirs, and de lists the vocative,
// which it lacks.
static const std::vector<std::pair<std::string, std::vector<std::string>>> locales = {
    {"am", {"accusative"}},
    {"cs", {"accusative", "dative", "genitive", "instrumental", "locative"}},
    {"da", {"genitive"}},
    {"de", {"accusative", "dative", "genitive", "vocative"}},
    {"de-CH", {"accusative", "dative", "genitive"}},
    {"el", {"accusative", "genitive"}},
    {"en", {}},
    {"fi", {"elative", "genitive", "illative", "partitive"}},
    {"fr", {}},
    {"hi", {"oblique"}},
    {"hr", {"accusative", "genitive", "instrumental"}},
    {"hu", {"accusative", "instrumental", "terminative", "translative"}},
    {"hy", {"ablative", "dative", "instrumental", "locative"}},
    {"is", {"accusative", "dative", "genitive"}},
    {"kn", {"accusative", "dative", "genitive", "locative", "vocative"}},
    {"lt", {"accusative", "dative", "genitive", "instrumental", "locative"}},
    {"lv", {"accusative", "dative", "genitive", "locative"}},
    {"ml", {"accusative", "dative", "genitive", "instrumental", "locative", "sociative"}},
    {"mr", {"ablative", "accusative", "dative", "ergative", "genitive", "locative", "oblique"}},
    {"nb", {"genitive"}},
    {"nn", {"genitive"}},
    {"no", {"genitive"}},
    {"pa", {"oblique"}},
    {"pl", {"accusative", "dative", "genitive", "instrumental", "locative", "vocative"}},
    {"ro", {"genitive"}},
    {"ru", {"accusative", "dative", "genitive", "instrumental", "locative", "prepositional"}},
    {"ru-UA", {"accusative", "dative", "genitive", "instrumental", "locative", "prepositional"}},
    {"sk", {"accusative", "dative", "genitive", "instrumental", "locative"}},
    {"sl", {"accusative", "dative", "genitive", "instrumental", "locative"}},
    {"sr", {"accusative", "genitive", "instrumental"}},
    {"sr-Latn", {"accusative", "genitive", "instrumental"}},
    {"sv", {"genitive"}},
    {"ta", {"ablative", "accusative", "dative"}},
    {"uk", {"accusative", "dative", "genitive", "instrumental", "locative"}},
};

// Simple units and kilometer-per-hour of CLDR, aliases that take the cases and
// gender of their target (year-person) or don't (dot), and units per another
// whose denominator has a per unit pattern (second) or lacks one (megabyte,
// and pint-metric, in the accusative in de).
static const char* const tested[] = {
    "day",  "hour", "kilometer", "kilometer-per-hour", "square-meter", "byte", "year-person",
    "dot", "gigabyte-per-second", "liter-per-megabyte", "liter-per-pint-metric",
};

// Each locale formats the first of these in each of its plural categories.
static const double candidates[] = {0, 1, 2, 3, 5, 11, 21, 101, 1000000, 1.5, 0.5};

static std::string utf8(const UnicodeString& s) {
    std::string out;
    return s.toUTF8String(out);
}

int main() {
    UErrorCode status = U_ZERO_ERROR;
    UVersionInfo version;
    char cldr[U_MAX_VERSION_STRING_LENGTH];
    ulocdata_getCLDRVersion(version, &status);
    u_versionToString(version, cldr);
    std::cout << "# The long names of units in grammatical cases in ICU " U_ICU_VERSION
                 ", from CLDR "
              << cldr
              << ":\n"
                 "#\n"
                 "#\t/tmp/cases > cases.txt\n"
                 "#\n"
                 "# Each line holds a locale, a case, a unit and its gender, or - for none,\n"
                 "# then numbers with their formats. A locale leaves out the lines\n"
                 "# of its parent by truncation.\n";

    std::map<std::string, std::string> lines;
    for (const auto& [tag, cases] : locales) {
        Locale loc = Locale::forLanguageTag(tag, status);
        LocalPointer<PluralRules> rules(PluralRules::forLocale(loc, status));
        std::vector<double> numbers;
        LocalPointer<StringEnumeration> keywords(rules->getKeywords(status));
        while (const UnicodeString* k = keywords->snext(status)) {
            for (double n : candidates) {
                if (rules->select(n) == *k) {
                    numbers.push_back(n);
                    break;
                }
            }
        }
        std::sort(numbers.begin(), numbers.end());
        std::string parent;
        if (size_t i = tag.rfind('-'); i != std::string::npos) {
            parent = tag.substr(0, i);
        }
        std::vector<std::string> all = {"nominative"};
        all.insert(all.end(), cases.begin(), cases.end());
        for (const std::string& c : all) {
            for (const char* unit : tested) {
                MeasureUnit u = MeasureUnit::forIdentifier(unit, status);
                LocalizedNumberFormatter f = NumberFormatter::with()
                                                 .unit(u)
                                                 .unitWidth(UNUM_UNIT_WIDTH_FULL_NAME)
                                                 .unitDisplayCase(c)
                                                 .locale(loc);
                std::string line = "\t" + c + "\t" + unit + "\t";
                FormattedNumber r = f.formatDouble(1, status);
                UDisplayOptionsNounClass g = r.getNounClass(status);
                line += g == UDISPOPT_NOUN_CLASS_UNDEFINED ? "-" : udispopt_getNounClassIdentifier(g);
                for (double n : numbers) {
                    FormattedNumber r = f.formatDouble(n, status);
                    std::string s = std::to_string(n);
                    s.erase(s.find_last_not_of('0') + 1);
                    if (s.back() == '.') {
                        s.pop_back();
                    }
                    line += "\t" + s + "\t" + utf8(r.toTempString(status));
                }
                if (U_FAILURE(status)) {
                    std::cerr << tag << " " << c << " " << unit << ": " << u_errorName(status)
                              << "\n";
                    return 1;
                }
                lines[tag + line] = line;
                if (parent.empty() || lines.count(parent + line) == 0) {
                    std::cout << tag << line << "\n";
                }
            }
        }
    }
    return 0;
}
