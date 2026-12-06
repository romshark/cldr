// Gendatetime generates the date and time formats of package datetime
// from the [date data] of CLDR.
//
// Package datetime runs it with go generate:
//
//	go generate ./datetime
//
// Gendatetime writes datetime_gen.go in the current directory.
// The flags -out and -pkgname set another file and package name.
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
//   - dates.json holds, for each locale, the Gregorian [date and time formats],
//     [available formats], [date-time formats] and [append items], the [names]
//     of months, weekdays, day periods and eras, the names of [calendar fields],
//     the digits and decimal separator of the [default numbering system],
//     the [localized GMT format], and the UTC names. A locale holds only what
//     differs from its [parent locale], such as de for de-CH. As in ICU,
//     the available formats with plural forms, such as yw, have empty patterns.
//
// # Output
//
// datetime_gen.go holds:
//
//   - names, the lists of names such as months, each once, with their offsets
//     in nameOffsets and nameWraps. patterns, patternOffsets and patternWraps
//     hold the patterns the same way. They hold what the date and time formats
//     use. skeletonNames and skeletonPatterns hold the rest, from the indexes
//     firstSkeletonName and firstSkeletonPattern on, so that programs without
//     Skeleton of package datetime leave them out.
//   - skeletons, entries and entryLists, the pattern maps of the
//     DateTimePatternGenerator of ICU, which [matches skeletons]. Each list holds
//     the entries of a locale in the order that ICU tries them.
//   - zones, the localized GMT formats.
//   - locales, the indexes of the patterns, names, entries and zone of each locale.
//   - localeIDs, a table of the tags of the locales, in the canonical form
//     of package locale, and localesByID, their indexes in locales. So that common
//     tags take one lookup, localeIDs also holds the likely region of each locale
//     without one, such as en-US for en.
//   - hour12Regions, a table of the regions that prefer the hours 1 to 12,
//     and of the languages that prefer other hours than their region.
//
// Gendatetime fails on invalid or inconsistent data, and on what package datetime
// doesn't support:
//
//   - fields of the date and time formats that it doesn't support, such as w.
//     Available formats may have them, and Skeleton of package datetime
//     fails on those.
//   - [numbering systems] other than romanlow for months.
//   - day periods that start between hours or last an instant, other than noon
//     at 12:00. As in ICU, midnight is ignored.
//   - hours other than h and H that regions prefer.
//
// # Tests
//
// TestGenerate fails if datetime_gen.go is outdated.
//
// # Updating CLDR
//
// Replace dayPeriods.json and timeData.json with those of a newer release
// of cldr-json, indented with 4 spaces so that their diffs show only the changes:
//
//	jq --indent 4 . dayPeriods.json
//
// Extract dates.json in the folder of the same release that holds cldr-core,
// cldr-dates-full and cldr-numbers-full:
//
//	jq -n --indent 4 \
//	  --slurpfile ns cldr-core/supplemental/numberingSystems.json \
//	  --slurpfile pl cldr-core/supplemental/parentLocales.json \
//	  --slurpfile ls cldr-core/supplemental/likelySubtags.json '
//	  reduce (inputs.main | map_values(if .dates.timeZoneNames then
//	    .dates.timeZoneNames |= {hourFormat, gmtFormat, utc: .zone.Etc.UTC}
//	    else . end)) as $m ({}; . * $m)
//	  | map_values(.dates.calendars.gregorian as $g
//	    | def names: with_entries(select(.key | test("-alt-") | not));
//	      .numbers.defaultNumberingSystem as $nu | {
//	      digits: $ns[0].supplemental.numberingSystems[$nu]._digits,
//	      decimal: .numbers["symbols-numberSystem-" + $nu].decimal,
//	      months: $g.months | {format, standAlone: .["stand-alone"]}
//	        | map_values(map_values(names)),
//	      days: $g.days | {format, standAlone: .["stand-alone"]}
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
//	      fields: .dates.fields | with_entries(select(.key | IN("era", "year",
//	        "quarter", "month", "week", "weekOfMonth", "weekday", "dayOfYear",
//	        "weekdayOfMonth", "day", "dayperiod", "hour", "minute", "second",
//	        "zone")) | .value |= .displayName),
//	      hourFormat: .dates.timeZoneNames.hourFormat,
//	      gmtFormat: .dates.timeZoneNames.gmtFormat,
//	      utc: .dates.timeZoneNames.utc
//	        | [.long.standard // "", .short.standard // ""]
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
//	  cldr-numbers-full/main/*/numbers.json > dates.json
//
// Then run go generate ./datetime. Update the CLDR version in README.md
// and datetime/doc.go. With a Node.js whose ICU has the same CLDR release,
// and with that ICU4C, regenerate the test data as formats.js
// and skeletons.cpp in datetime/testdata tell.
//
// [date data]: https://www.unicode.org/reports/tr35/tr35-dates.html
// [cldr-json]: https://github.com/unicode-org/cldr-json
// [day periods]: https://www.unicode.org/reports/tr35/tr35-dates.html#Day_Period_Rule_Sets
// [time data]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Data
// [date and time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#Date_Format_Patterns
// [available formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#availableFormats_appendItems
// [date-time formats]: https://www.unicode.org/reports/tr35/tr35-dates.html#dateTimeFormat
// [append items]: https://www.unicode.org/reports/tr35/tr35-dates.html#Missing_Skeleton_Fields
// [names]: https://www.unicode.org/reports/tr35/tr35-dates.html#months_days_quarters_eras
// [calendar fields]: https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields
// [default numbering system]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Default_Numbering_System
// [localized GMT format]: https://www.unicode.org/reports/tr35/tr35-dates.html#Time_Zone_Format_Terminology
// [parent locale]: https://www.unicode.org/reports/tr35/#Parent_Locales
// [matches skeletons]: https://www.unicode.org/reports/tr35/tr35-dates.html#Matching_Skeletons
// [numbering systems]: https://www.unicode.org/reports/tr35/tr35-numbers.html#Numbering_Systems
package main
