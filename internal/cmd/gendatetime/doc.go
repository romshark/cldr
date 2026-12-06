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
//     of the flexible day periods, such as "in the morning".
//   - dates.json holds, for each locale, the Gregorian date and time formats
//     with the names they use, the default digits, the hourFormat and gmtFormat
//     of the localized GMT format, and the long and short UTC names.
//     A locale holds only what differs from its parent by truncation, such as de
//     for de-CH. It is extracted from cldr-json, whose locales hold all of their
//     data, inherited or not.
//
// # Output
//
// datetime_gen.go holds:
//
//   - names and nameOffsets, the lists of names, such as months, each list once.
//     nameOffsets holds the low 16 bits of the offsets, and nameWrap
//     is the index of the first offset of at least 1<<16. Gendatetime fails
//     on names of 1<<17 bytes or more.
//   - patterns and zones, the date and time patterns and localized GMT formats.
//   - locales, the indexes of the patterns, names and zone of each locale.
//   - localeIDs, a table of the tags of the locales, in the canonical form
//     of package locale, and localesByID, their indexes in locales. So that common
//     tags take one lookup, localeIDs also holds the likely region of each locale
//     without one, such as en-US for en.
//
// Gendatetime fails on invalid or inconsistent data, and on what package datetime
// doesn't support:
//
//   - pattern fields that the formats of CLDR don't use, such as w.
//   - numbering systems other than romanlow for months.
//   - flexible day periods that start between hours or last an instant,
//     such as noon. As in ICU, midnight is ignored.
//
// # Tests
//
// TestGenerate fails if datetime_gen.go is outdated.
//
// # Updating CLDR
//
// Replace dayPeriods.json with that of a newer release of cldr-json,
// indented with 4 spaces so that its diff shows only the changes:
//
//	jq --indent 4 . dayPeriods.json
//
// Extract dates.json in the folder of the same release that holds cldr-core,
// cldr-dates-full and cldr-numbers-full:
//
//	jq -n --indent 4 --slurpfile ns cldr-core/supplemental/numberingSystems.json '
//	  reduce (inputs.main | map_values(if .dates.timeZoneNames then
//	    .dates.timeZoneNames |= {hourFormat, gmtFormat, utc: .zone.Etc.UTC}
//	    else . end)) as $m ({}; . * $m)
//	  | map_values(.dates.calendars.gregorian as $g
//	    | ([$g.dateFormats, $g.timeFormats | .full, .long, .medium, .short
//	      | ._value? // . | gsub("\u0027[^\u0027]*\u0027"; "")] | join(" ")) as $p
//	    | def uses($re): $p | test($re);
//	      def names($used): if $used then . else null end; {
//	      digits: $ns[0].supplemental.numberingSystems[.numbers.defaultNumberingSystem]
//	        ._digits,
//	      months: $g.months.format | {
//	        abbreviated: (.abbreviated | names(uses("(^|[^M])MMM($|[^M])"))),
//	        wide: (.wide | names(uses("MMMM")))},
//	      days: $g.days.format | {
//	        abbreviated: (.abbreviated | names(uses("(^|[^E])E{1,3}($|[^E])"))),
//	        wide: (.wide | names(uses("EEEE")))},
//	      daysStandAlone: {wide: ($g.days["stand-alone"].wide | names(uses("cccc")))},
//	      dayPeriods: ($g.dayPeriods.format.abbreviated
//	        | if uses("B") then . else {am, pm} | names(uses("a")) end),
//	      eras: ($g.eras.eraAbbr | {"0", "1"} | names(uses("G"))),
//	      dateFormats: $g.dateFormats | {full, long, medium, short},
//	      timeFormats: $g.timeFormats | {full, long, medium, short},
//	      hourFormat: .dates.timeZoneNames.hourFormat,
//	      gmtFormat: .dates.timeZoneNames.gmtFormat,
//	      utc: .dates.timeZoneNames.utc | [.long.standard // "", .short.standard // ""]
//	    } | del(..|nulls) | del(..|select(. == {})))
//	  | . as $all
//	  | def parent: (if test("-") then sub("-[^-]*$"; "") else "und" end)
//	      | if $all[.] then . else parent end;
//	    def diff($p): if type == "object" and (has("_value") | not) then
//	        with_entries(.key as $k | select(.value != $p[$k]) | .value |= diff($p[$k]))
//	      else . end;
//	    with_entries(.key as $l
//	      | .value |= diff(if $l == "und" then null else $all[$l | parent] end))
//	' cldr-dates-full/main/*/ca-gregorian.json \
//	  cldr-dates-full/main/*/timeZoneNames.json \
//	  cldr-numbers-full/main/*/numbers.json > dates.json
//
// Then run go generate ./datetime. Update the CLDR version in README.md
// and datetime/doc.go. With a Node.js whose ICU has the same CLDR release,
// regenerate the test data:
//
//	cd datetime/testdata
//	node formats.js > formats.txt
//
// [date data]: https://www.unicode.org/reports/tr35/tr35-dates.html
// [cldr-json]: https://github.com/unicode-org/cldr-json
package main
