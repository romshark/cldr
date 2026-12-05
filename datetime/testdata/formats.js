// formats.js writes the test data of TestFormats with the ICU of Node.js:
//
//	node formats.js > formats.txt
//
// Node writes U+202F NARROW NO-BREAK SPACE as a space.

import dates from "../../internal/cmd/gendatetime/dates.json" with {type: "json"};

// Offsets with and without minutes, at hours before and after noon, and UTC,
// which formats write by name.
const times = [
	["2026-12-05T15:04:05-03:30", "-03:30"],
	["2027-01-04T09:08:07+01:00", "+01:00"],
	["2026-12-05T15:04:05Z", "UTC"],
];
const lengths = ["full", "long", "medium", "short"];

// hourCycle returns the hour cycle of the CLDR time formats of locale.
// Without it, Node uses the hour cycle of the region, such as h12 for ku-Latn-IQ,
// whose formats are the h23 formats of ku.
function hourCycle(locale) {
	for (let l = locale; ; l = l.includes("-") ? l.replace(/-[^-]*$/, "") : "und") {
		let p = dates[l]?.timeFormats?.short;
		if (p) {
			p = (p._value ?? p).replace(/'[^']*'/g, "");
			return {H: "h23", h: "h12", K: "h11", k: "h24"}[p.match(/[HhKk]/)[0]];
		}
	}
}

console.log(`# The date and time formats of ICU ${process.versions.icu}, from CLDR \
${process.versions.cldr}, in Node.js ${process.versions.node}:
#
#	node formats.js > formats.txt
#
# Each line holds a time, a locale, and the time in its 4 date and 4 time formats,
# from full to short.`);
for (const [time, timeZone] of times) {
	for (const locale of Object.keys(dates).sort()) {
		const tag = locale + "-u-ca-gregory";
		// ICU falls back for the locales it lacks.
		if (new Intl.DateTimeFormat(tag).resolvedOptions().locale !== tag) {
			continue;
		}
		const fields = [time, locale];
		for (const length of lengths) {
			fields.push(new Intl.DateTimeFormat(tag, {dateStyle: length, timeZone})
				.format(new Date(time)));
		}
		for (const length of lengths) {
			fields.push(new Intl.DateTimeFormat(tag, {
				timeStyle: length, timeZone, hourCycle: hourCycle(locale),
			}).format(new Date(time)));
		}
		console.log(fields.join("\t"));
	}
}
