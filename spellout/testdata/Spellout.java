// Spellout.java writes the test data of TestICU with ICU4J:
//
//	java -cp icu4j-79.1.jar Spellout.java > spellout.txt
//
// TestICU thus checks package spellout against another implementation of the rules.

import com.ibm.icu.text.RuleBasedNumberFormat;
import com.ibm.icu.util.LocaleData;
import com.ibm.icu.util.ULocale;
import com.ibm.icu.util.VersionInfo;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Spellout {
	// Integers that reach the rules of most locales: each digit, the teens, tens and
	// hundreds, the plural forms of thousands and millions, and years.
	// RuleBasedNumberFormat formats them as longs.
	static final long[] integers = {
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17, 19, 20, 21, 22, 25, 30, 31,
		40, 42, 56, 67, 70, 71, 80, 81, 90, 99, 100, 101, 102, 111, 123, 200, 201, 300, 999,
		1000, 1001, 1010, 1100, 1999, 2000, 2001, 2026, 3000, 5000, 21000, 22000, 100000,
		101000, 123456, 1000000, 1000001, 2000000, 5000000, 1234567890, -1, -21, -1234,
	};

	// Numbers that RuleBasedNumberFormat formats as doubles: fractions, an integer,
	// and the values without rules of their own.
	static final double[] doubles = {
		0.5, 1.5, 2.25, 3.14, 0.05, 21.75, 1234.5, -2.75, 0.1 + 0.2, 3,
		Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY,
	};

	// Integers and doubles past the rules of words, which most locales write in digits.
	static final long[] largeIntegers = {
		1000000000000L, 1000000000000000000L, Long.MAX_VALUE, Long.MIN_VALUE,
	};
	static final double[] largeDoubles = {1.5e18, 1e20};

	// Durations in seconds, as longs, then as doubles.
	static final long[] seconds = {
		0, 1, 5, 59, 60, 62, 119, 600, 3599, 3600, 3661, 7322, 86400, 360000, -5, -62, -3661,
	};
	static final double[] fractionalSeconds = {0.4, 1.5, 62.5, 3661.75};

	// The first locale and rule set of each list of results, to refer to.
	static final Map<String, String> ruleSets = new HashMap<>();

	public static void main(String[] args) {
		// Otherwise locales without rules would take those of the default locale.
		ULocale.setDefault(ULocale.ROOT);
		System.out.printf("# The spellout and durations of ICU4J %s, from CLDR %s:%n",
			VersionInfo.ICU_VERSION, LocaleData.getCLDRVersion());
		System.out.println("#");
		System.out.println("#\tjava -cp icu4j-79.1.jar Spellout.java > spellout.txt");
		System.out.println("#");
		System.out.println("# The first lines hold the numbers. Each other line holds a locale, then:");
		System.out.println("#   - = and an earlier locale with the same lines;");
		System.out.println("#   - a rule set, * if it is the default, and the results of the integers");
		System.out.println("#     and doubles, or = and an earlier locale and rule set with the same;");
		System.out.println("#   - large, and the results of the large numbers by the default rule set;");
		System.out.println("#   - duration, a rule set of durations, * if it is the default, and the");
		System.out.println("#     results of the seconds and fractional seconds.");
		System.out.println(join("integers", integers));
		System.out.println(join("doubles", doubles));
		System.out.println(join("large-integers", largeIntegers));
		System.out.println(join("large-doubles", largeDoubles));
		System.out.println(join("seconds", seconds));
		System.out.println(join("fractional-seconds", fractionalSeconds));

		List<ULocale> locales = new ArrayList<>(Arrays.asList(ULocale.getAvailableLocales()));
		locales.add(ULocale.ROOT);
		locales.sort((a, b) -> a.toLanguageTag().compareTo(b.toLanguageTag()));
		Map<String, String> seen = new HashMap<>();
		for (ULocale l : locales) {
			String tag = l.toLanguageTag();
			// The lines of a locale without its tag or references, to compare them.
			String earlier = seen.putIfAbsent(lines(l, "", false), tag);
			if (earlier != null) {
				System.out.println(tag + "\t=\t" + earlier);
				continue;
			}
			System.out.print(lines(l, tag, true));
		}
	}

	// lines returns the lines of l, which tag names, with references to the rule sets
	// of earlier locales if refer.
	static String lines(ULocale l, String tag, boolean refer) {
		StringBuilder b = new StringBuilder();
		RuleBasedNumberFormat f = new RuleBasedNumberFormat(l, RuleBasedNumberFormat.SPELLOUT);
		String[] sets = f.getRuleSetNames();
		Arrays.sort(sets);
		for (String set : sets) {
			StringBuilder r = new StringBuilder();
			for (long x : integers) {
				r.append('\t').append(f.format(x, set));
			}
			for (double x : doubles) {
				r.append('\t').append(f.format(x, set));
			}
			b.append(tag).append('\t').append(set);
			if (set.equals(f.getDefaultRuleSetName())) {
				b.append('*');
			}
			String earlier = refer ? ruleSets.putIfAbsent(r.toString(), tag + "\t" + set) : null;
			if (earlier != null) {
				b.append("\t=\t").append(earlier).append('\n');
			} else {
				b.append(r).append('\n');
			}
		}
		b.append(tag).append("\tlarge");
		for (long x : largeIntegers) {
			b.append('\t').append(f.format(x));
		}
		for (double x : largeDoubles) {
			b.append('\t').append(f.format(x));
		}
		b.append('\n');
		RuleBasedNumberFormat d = new RuleBasedNumberFormat(l, RuleBasedNumberFormat.DURATION);
		String[] durations = d.getRuleSetNames();
		Arrays.sort(durations);
		for (String set : durations) {
			b.append(tag).append("\tduration\t").append(set);
			if (set.equals(d.getDefaultRuleSetName())) {
				b.append('*');
			}
			for (long x : seconds) {
				b.append('\t').append(d.format(x, set));
			}
			for (double x : fractionalSeconds) {
				b.append('\t').append(d.format(x, set));
			}
			b.append('\n');
		}
		return b.toString();
	}

	static String join(String name, long[] xs) {
		StringBuilder b = new StringBuilder(name);
		for (long x : xs) {
			b.append('\t').append(x);
		}
		return b.toString();
	}

	static String join(String name, double[] xs) {
		StringBuilder b = new StringBuilder(name);
		for (double x : xs) {
			b.append('\t').append(x);
		}
		return b.toString();
	}
}
