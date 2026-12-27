// Gendatetime generates the date and time formats and the week data of package
// datetime and the zone names of package datetime/zonenames from the [date data]
// of CLDR.
//
// Package datetime runs it with go generate:
//
//	go generate ./datetime
//
// Gendatetime writes datetime_gen.go and zonenames/zonenames_gen.go in the current
// directory. The flags -out and -pkgname set another file and package name,
// and -zones another file for the zone names.
//
// # Input
//
// Gendatetime embeds these files:
//
//   - dayPeriods.json, from cldr-core/supplemental of [cldr-json], holds the rules
//     of the [day periods], such as "in the morning".
//   - timeData.json, from cldr-core/supplemental, holds the [time data], the hours
//     that regions prefer, such as h for 3:04 PM in the US, and the languages
//     that prefer other hours than their region, such as fr-CA.
//   - numberingSystems.json, from cldr-core/supplemental, holds the digits
//     of the [numbering systems], such as arab.
//   - metaZones.json, from cldr-core/supplemental, holds the [metazones] that
//     zones use over time, such as America_Pacific for America/Los_Angeles,
//     and their golden zones by region.
//   - primaryZones.json, from cldr-core/supplemental, holds the zone that
//     the [generic location format] names by its region where the region
//     has several, such as Europe/Berlin for DE.
//   - timezone.json, from cldr-bcp47/bcp47, holds the zone IDs of CLDR, their
//     aliases, such as Asia/Calcutta for Asia/Kolkata, and their regions.
//   - weekData.json, from cldr-core/supplemental, holds the [week data] of regions.
//   - region.xml, from common/validity of [CLDR], lists the regular regions,
//     the only ones that ICU takes from the keywords rg and sd.
//   - dates.json holds, for each locale, the Gregorian [date and time formats],
//     [available formats], [date-time formats] and [append items], the [interval
//     formats] and their fallback, the medium date-time format without "at",
//     which joins a date and a range of times, the [names]
//     of months, weekdays, quarters, day periods and eras, the names
//     of [calendar fields], the [default numbering system] and those of the keyword
//     [nu], such as native, the decimal separators of numbering systems,
//     the [localized GMT format], the UTC names and the [context transforms].
//     A locale holds only what
//     differs from its [parent locale], such as de for de-CH. As in ICU,
//     the available formats with plural forms, such as yw, have empty patterns.
//   - zones.json holds, for each locale, the [zone names] of metazones and zones,
//     the exemplar cities, the region and fallback formats, and the names of
//     the regions of zones. A locale holds only what differs from its parent locale.
//
// Gendatetime adds the decimal separators that ICU has from the CLDR XML
// and cldr-json lacks, such as ، for arab in ur. Like ICU, it drops the long
// standard names of the metazones British and Irish, and the short names
// of metazones that the CLDR XML marks absent in a locale with ∅∅∅, such as
// PST in en-001, which cldr-json lets the locale inherit. It also rounds
// the times at which zones change metazones up to a minute, as ICU does
// for 1972-01-07 00:44:30 in Africa/Monrovia. Where an interval format has
// patterns for B and a, or H and h, it takes those of B and H, as ICU does.
//
// # Output
//
// datetime_gen.go holds:
//
//   - names, the lists of names such as months, each once, with their offsets
//     in nameOffsets and nameWraps. patterns, patternOffsets and patternWraps
//     hold the patterns the same way. They hold what the date and time formats use.
//     skeletonNames and skeletonPatterns hold the rest, from the indexes
//     firstSkeletonName and firstSkeletonPattern on, so that programs without
//     Skeleton of package datetime leave them out.
//   - skeletons, entries and entryLists, the pattern maps of the
//     DateTimePatternGenerator of ICU, which [matches skeletons].
//     Each list holds the entries of a locale in the order that ICU tries them.
//   - intervalNames, with intervalNameOffsets and intervalNameWraps, the skeletons
//     and patterns of interval formats, the fallbacks and the date-time formats
//     that join a date and a range of times. intervalEntries holds the patterns
//     of a skeleton by the field that differs, intervalLists the entries of each
//     locale, and intervalLocales, in the order of locales, the indexes of their
//     list, fallback and date-time format, so that programs without Interval
//     of package datetime leave them out.
//   - hourCycleTimes, the time formats for each value of the keyword [hc],
//     such as HH:mm for h23 in en, which ICU picks by skeleton.
//   - numberingSystems, the numbering systems by name, with their digit 0 and
//     the index of their decimal separator in those of a locale. Algorithmic ones,
//     such as roman, have the digits of latn.
//   - zones, the localized GMT formats.
//   - locales, the indexes of the patterns, names, entries, hour cycles, decimal
//     separators, numbering systems and zone of each locale, and the contexts
//     in which it capitalizes names. As in ICU, those are the context transforms
//     of the nearest locale that has its own, without those of its parents.
//     skeletonLocales holds, in the same order, the indexes of the names that
//     only the formats of skeletons write, those of quarters and noon,
//     and the exemplar city of Etc/Unknown, which VVV writes for zones without one.
//   - localeIDs, a table of the tags of the locales, in the canonical form
//     of package locale, and localesByID, their indexes in locales. localeIDs also holds
//     the tags of gen.LikelyTags: likely regions, such as en-US for en, so that
//     common tags take one lookup, and tags such as sr-ME, which takes the data
//     of sr-Latn. As in ICU, those without a locale for their region, such as zh-US,
//     have time formats with the hours that the region prefers.
//   - root, the format of the zero Format, so that package datetime has
//     nothing to run at init.
//   - hour12Regions, a table of the regions that prefer the hours 1 to 12,
//     and of the languages that prefer other hours than their region.
//   - weeks, the distinct week data of regions, 001 first, and regionWeeks,
//     the index in weeks of each region from AA to ZZ. Like ICU's Calendar,
//     they ignore alternative data, such as GB-alt-variant.
//   - regularRegions, a bit for each regular region of two letters.
//
// zonenames_gen.go holds:
//
//   - names, the zone names, region names and formats of all locales,
//     packed so that they overlap, and entries, their offsets and lengths.
//   - locales, the names of each locale by key, listed in keys, or marked
//     in bitmaps with the number of keys before each word in ranks.
//     localesByID and regionsByID hold the locale and region of each tag
//     in localeIDs of datetime_gen.go.
//   - zoneIDs, a table of the zone IDs and their aliases, and zonesByID,
//     their indexes in zones.
//   - shortIDs, the BCP 47 IDs of the zones, such as uslax.
//   - zones, the zones with their regions, and usages, their metazones over
//     time, with the offsets of standard and daylight time where tz data has
//     negative DST, as for Europe/Dublin.
//   - goldens and metazoneGoldens, the golden zones of each metazone by region.
//
// Gendatetime fails on invalid or inconsistent data, and on what package datetime
// doesn't support:
//
//   - fields of the date and time formats that package datetime doesn't support,
//     such as U, or that only the formats of skeletons may have, those of quarters,
//     weeks, b and V. Available formats may have them, and Skeleton of package
//     datetime fails on those that it doesn't support.
//   - [numbering systems] other than romanlow for months, and those whose digits
//     aren't consecutive, other than hanidec.
//   - day periods that start between hours or last an instant, other than noon
//     at 12:00. As in ICU, midnight is ignored.
//   - hours other than h and H that regions prefer.
//   - zone names with braces, region and fallback formats without {0} or {1},
//     and zones of metaZones.json that timezone.json lacks.
//   - week data of regions of digits other than 001.
//   - interval formats with skeletons of other than letters, patterns for fields
//     other than G, y, M, d, a, B, h, H and m, or fields that the formats
//     of skeletons don't support, and their fallbacks and date-time formats
//     with apostrophes or without one {0} and one {1}.
//   - context transforms of narrow names and zone names.
//
// # Tests
//
// TestGenerate fails if datetime_gen.go or zonenames_gen.go is outdated.
//
// # Updating CLDR
//
// Replace dayPeriods.json, timeData.json, numberingSystems.json, metaZones.json,
// primaryZones.json, timezone.json and weekData.json with those of a newer release
// of cldr-json, indented with 4 spaces so that their diffs show only the changes:
//
//	jq --indent 4 . dayPeriods.json
//
// Replace region.xml with that of the same release of CLDR.
//
// Extract dates.json in the folder of the same release that holds cldr-core,
// cldr-dates-full, cldr-numbers-full and cldr-misc-full:
//
//	jq -n --indent 4 \
//	  --slurpfile pl cldr-core/supplemental/parentLocales.json \
//	  --slurpfile ls cldr-core/supplemental/likelySubtags.json '
//	  reduce (inputs.main | map_values(if .dates.timeZoneNames then
//	    .dates.timeZoneNames |= {hourFormat, gmtFormat, utc: .zone.Etc.UTC}
//	    else . end)) as $m ({}; . * $m)
//	  | map_values(.dates.calendars.gregorian as $g
//	    | def names: with_entries(select(.key | test("-alt-") | not)); {
//	      numberingSystems: .numbers
//	        | ({default: .defaultNumberingSystem} + .otherNumberingSystems),
//	      decimals: .numbers | with_entries(.key as $k
//	        | select($k | startswith("symbols-numberSystem-"))
//	        | {key: $k | ltrimstr("symbols-numberSystem-"), value: .value.decimal}),
//	      months: $g.months | {format, standAlone: .["stand-alone"]}
//	        | map_values(map_values(names)),
//	      days: $g.days | {format, standAlone: .["stand-alone"]}
//	        | map_values(map_values(names)),
//	      quarters: $g.quarters | {format, standAlone: .["stand-alone"]}
//	        | map_values(map_values(names)),
//	      dayPeriods: $g.dayPeriods.format | map_values(names),
//	      eras: $g.eras
//	        | {abbreviated: .eraAbbr, wide: .eraNames, narrow: .eraNarrow}
//	        | map_values({"0", "1"}),
//	      dateFormats: $g.dateFormats | {full, long, medium, short},
//	      timeFormats: $g.timeFormats | {full, long, medium, short},
//	      dateTimeFormats: $g["dateTimeFormats-atTime"].standard
//	        | {full, long, medium, short},
//	      availableFormats: $g.dateTimeFormats.availableFormats
//	        | with_entries(select(.key | test("-alt-") | not)
//	          | if .key | test("-count-")
//	            then {key: .key | sub("-count-.*"; ""), value: ""} else . end),
//	      appendItems: $g.dateTimeFormats.appendItems,
//	      standardDateTime: $g.dateTimeFormats.medium,
//	      intervalFormats: $g.dateTimeFormats.intervalFormats
//	        | del(.intervalFormatFallback, .intervalFormatRanges) | map_values(names),
//	      intervalFallback: $g.dateTimeFormats.intervalFormats.intervalFormatFallback,
//	      fields: .dates.fields | with_entries(select(.key | IN("era", "year",
//	        "quarter", "month", "week", "weekOfMonth", "weekday", "dayOfYear",
//	        "weekdayOfMonth", "day", "dayperiod", "hour", "minute", "second",
//	        "zone")) | .value |= .displayName),
//	      hourFormat: .dates.timeZoneNames.hourFormat,
//	      gmtFormat: .dates.timeZoneNames.gmtFormat,
//	      utc: .dates.timeZoneNames.utc
//	        | [.long.standard // "", .short.standard // ""],
//	      contextTransforms
//	    } | del(..|nulls) | del(..|select(. == {})))
//	  | . as $all
//	  | $pl[0].supplemental.parentLocales.parentLocale as $parents
//	  | $ls[0].supplemental.likelySubtags as $likely
//	  | def parent: (if $parents[.] then $parents[.] | sub("^root$"; "und")
//	        else split("-") as $s
//	        | if ($s | length) == 1 then "und"
//	          elif ($s | length) == 2 and ($s[1] | test("^[A-Z][a-z]{3}$"))
//	            and (($likely[$s[0]] // "") | split("-")[1]) != $s[1] then "und"
//	          else $s[:-1] | join("-") end
//	        end)
//	      | if $all[.] then . else parent end;
//	    def diff($p): if type == "object" and (has("_value") | not) then
//	        with_entries(.key as $k | select(.value != $p[$k])
//	          | .value |= diff($p[$k]))
//	      else . end;
//	    with_entries(.key as $l
//	      | .value |= diff(if $l == "und" then null else $all[$l | parent] end))
//	' cldr-dates-full/main/*/ca-gregorian.json \
//	  cldr-dates-full/main/*/timeZoneNames.json \
//	  cldr-dates-full/main/*/dateFields.json \
//	  cldr-numbers-full/main/*/numbers.json \
//	  cldr-misc-full/main/*/contextTransforms.json > dates.json
//
// Extract zones.json in the same folder, which also holds cldr-bcp47
// and cldr-localenames-full:
//
//	jq -n --indent 4 \
//	  --slurpfile pl cldr-core/supplemental/parentLocales.json \
//	  --slurpfile ls cldr-core/supplemental/likelySubtags.json \
//	  --slurpfile tz cldr-bcp47/bcp47/timezone.json '
//	  ([$tz[0].keyword.u.tz | to_entries[]
//	    | select(.value | type == "object" and has("_alias"))
//	    | (.value._alias | split(" ")[0]) as $id
//	    | select(($id | contains("/")) and ($id | startswith("Etc/") | not))
//	    | .value._region // (.key[:2] | ascii_upcase)] | unique) as $regions
//	  | reduce (inputs.main | map_values(if .dates then .dates.timeZoneNames | {
//	      regionFormat, fallbackFormat,
//	      metazones: .metazone,
//	      zones: [.zone // {} | paths(objects and ._type == "zone") as $p
//	        | {key: $p | join("/"), value: getpath($p)
//	          | with_entries(select(.key | test("^_|-alt-") | not))}] | from_entries
//	    } else {regions: .localeDisplayNames.territories
//	      | with_entries(select(.key | IN($regions[])))} end)) as $m ({}; . * $m)
//	  | map_values(del(..|nulls) | del(..|select(. == {})))
//	  | . as $all
//	  | $pl[0].supplemental.parentLocales.parentLocale as $parents
//	  | $ls[0].supplemental.likelySubtags as $likely
//	  | def parent: (if $parents[.] then $parents[.] | sub("^root$"; "und")
//	        else split("-") as $s
//	        | if ($s | length) == 1 then "und"
//	          elif ($s | length) == 2 and ($s[1] | test("^[A-Z][a-z]{3}$"))
//	            and (($likely[$s[0]] // "") | split("-")[1]) != $s[1] then "und"
//	          else $s[:-1] | join("-") end
//	        end)
//	      | if $all[.] then . else parent end;
//	    def diff($p): if type == "object" then
//	        with_entries(.key as $k | select(.value != $p[$k])
//	          | .value |= diff($p[$k]))
//	      else . end;
//	    with_entries(.key as $l
//	      | .value |= diff(if $l == "und" then null else $all[$l | parent] end))
//	  | map_values(del(..|select(. == {})))
//	' cldr-dates-full/main/*/timeZoneNames.json \
//	  cldr-localenames-full/main/*/territories.json > zones.json
//
// Then run go generate ./datetime. Update the CLDR version in README.md
// and datetime/doc.go. With a Node.js whose ICU has the same CLDR release,
// and with that ICU4C, regenerate the test data as formats.js, skeletons.cpp,
// intervals.cpp, keywords.cpp, weeks.cpp and casing.cpp in datetime/testdata
// and zones.cpp in datetime/zonenames/testdata tell. Where TestNumberingSystems fails
// on decimal separators, update icuDecimals. Where TestZones fails on names,
// compare icuAbsentNames and icuMissingStandard with the CLDR XML and ICU.
//
// [date data]: https://www.unicode.org/reports/tr35/tr35-dates.html
// [CLDR]: https://github.com/unicode-org/cldr
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [day periods]: https://www.unicode.org/reports/tr35/tr35-dates.html#Day_Period_Rule_Sets
// [time data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
// [date and time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns
// [available formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems
// [date-time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#dateTimeFormat
// [append items]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
// [interval formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#intervalFormats
// [names]: https://www.unicode.org/reports/tr35/tr35-dates.html#months_days_quarters_eras
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
// [default numbering system]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Default_Numbering_System
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [context transforms]: https://www.unicode.org/reports/tr35/tr35-general.html#Context_Transform_Elements
// [metazones]: https://www.unicode.org/reports/tr35/tr35-dates.html#Metazone_Names
// [generic location format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [zone names]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Names
// [parent locale]: https://www.unicode.org/reports/tr35/#Parent_Locales
// [matches skeletons]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
// [numbering systems]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
// [nu]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
// [hc]: https://www.unicode.org/reports/tr35/#UnicodeHourCycleIdentifier
// [week data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Week_Data
package main
