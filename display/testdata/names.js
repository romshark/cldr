// names.js writes the test data of TestNames with the ICU of Node.js:
//
//	node names.js > names.txt

import names from "../../internal/cmd/gendisplay/names.json" with {type: "json"};

const locales = Object.keys(names.locales).sort();

// codes returns the codes that any locale names in kind, such as scripts.
function codes(kind) {
	const set = new Set();
	for (const l of locales) {
		for (const code of Object.keys(names.locales[l][kind] ?? {})) {
			set.add(code);
		}
	}
	return [...set].sort();
}

const languages = codes("languages");
const scripts = codes("scripts");
const regions = codes("territories");
const variants = codes("variants").map(v => v.toLowerCase());

// The language names with a script or region, such as Traditional Chinese
// for zh-Hant, which ICU4C misses in tags with both, as in zh-Hant-TW.
const dialects = new Set(languages.filter(l => l.includes("-")));

// valid reports whether tag is canonical and ICU names it as package display does.
// ICU names und root.
function valid(tag) {
	if (Intl.getCanonicalLocales(tag)[0] !== tag || tag === "und") {
		return false;
	}
	const l = new Intl.Locale(tag);
	return !(l.script && l.region &&
		(dialects.has(`${l.language}-${l.script}`) || dialects.has(`${l.language}-${l.region}`)));
}

// Tags with names of their own, such as Swiss High German for de-CH,
// with subtag names, with brackets, as in English (Myanmar [Burma]),
// and without names.
const fixed = [
	"de", "de-CH", "fr-BE", "zh-Hant", "zh-TW", "sr-Latn", "sr-Latn-RS",
	"en-MM", "es-419", "ar-001", "ca-ES-valencia", "xyz", "de-XY",
];

// window returns n codes of list from the i-th window of n,
// so that the locales together name every code.
function window(list, i, n) {
	return Array.from({length: n}, (_, j) => list[(i * n + j) % list.length]);
}

console.log(`# The locale names of ICU ${process.versions.icu}, from CLDR \
${process.versions.cldr}, in Node.js ${process.versions.node}:
#
#	node names.js > names.txt
#
# Each line holds a locale, then tags with their names in the locale,
# empty if a subtag has none. The first tag is the locale.`);
locales.forEach((locale, i) => {
	const dn = new Intl.DisplayNames(locale, {type: "language", fallback: "none"});
	// ICU falls back for the locales it lacks.
	if (dn.resolvedOptions().locale !== locale) {
		return;
	}
	const lang = new Intl.Locale(locale).language;
	const tags = [
		locale,
		...fixed,
		...window(languages, i, 8),
		...window(scripts, i, 3).map(s => `${lang}-${s}`),
		...window(regions, i, 5).map(r => `${lang}-${r}`),
		...window(variants, i, 1).map(v => `${lang}-${v}`),
	];
	const fields = [locale];
	for (const tag of tags.filter(valid)) {
		fields.push(tag, dn.of(tag) ?? "");
	}
	console.log(fields.join("\t"));
});
