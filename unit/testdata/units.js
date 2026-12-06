// units.js writes the test data of TestICU with the ICU in Node.js:
//
//	node units.js > units.txt

import units from "../../internal/cmd/genunit/units.json" with {type: "json"};

// Two simple units, one of CLDR with -per-, and compounds whose denominator
// has a per unit pattern (second) or lacks one (megabyte).
const tested = ["day", "byte", "kilometer-per-hour", "gigabyte-per-second", "liter-per-megabyte"];

// Each locale formats the first of these in each of its plural categories.
const candidates = [0, 1, 2, 3, 5, 11, 21, 101, 1000000, 1.5, 0.5];

console.log(`# The units of ICU ${process.versions.icu}, from CLDR ${process.versions.cldr},`);
console.log(`# in Node.js ${process.versions.node}:`);
console.log("#");
console.log("#\tnode units.js > units.txt");
console.log("#");
console.log("# Each line holds a locale, a width and a unit, then numbers with their formats.");
console.log("# It skips the locales that ICU lacks, and sr-Cyrl-ME, which ICU writes in Latin.");

for (const l of Object.keys(units.locales).sort()) {
	const supported = Intl.NumberFormat.supportedLocalesOf(l);
	if (supported[0]?.toLowerCase() !== l.toLowerCase() || l === "sr-Cyrl-ME") {
		continue;
	}
	const rules = new Intl.PluralRules(l);
	const numbers = [];
	for (const c of rules.resolvedOptions().pluralCategories) {
		const n = candidates.find(n => rules.select(n) === c);
		if (n !== undefined) {
			numbers.push(n);
		}
	}
	numbers.sort((a, b) => a - b);
	numbers.push(-1234.5678);
	for (const width of ["long", "short", "narrow"]) {
		for (const unit of tested) {
			const f = new Intl.NumberFormat(l, {style: "unit", unit, unitDisplay: width});
			const fields = [l, width, unit];
			for (const n of numbers) {
				fields.push(n, f.format(n));
			}
			console.log(fields.join("\t"));
		}
	}
}
