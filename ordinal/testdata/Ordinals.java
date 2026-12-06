// Ordinals.java writes the test data of TestICU with ICU4J:
//
//	java -cp icu4j-79.1.jar Ordinals.java > ordinals.txt
//
// The data comes from ICU so that TestICU checks package ordinal against another
// implementation of the same rules. JavaScript's Intl, which writes the data of
// package unit, has no rule-based number formats. A Go program would need cgo and
// an installed ICU4C of the matching release, whereas ICU4J is a single jar per
// release, kept at https://repo1.maven.org/maven2/com/ibm/icu/icu4j/.

import com.ibm.icu.text.RuleBasedNumberFormat;
import com.ibm.icu.util.LocaleData;
import com.ibm.icu.util.ULocale;
import com.ibm.icu.util.VersionInfo;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

public class Ordinals {
	// Numbers in each plural category of most locales, with groups of digits and
	// negative. ICU picks the category from a double, so they stay below 2^53.
	static final long[] numbers = {
		0, 1, 2, 3, 4, 5, 6, 10, 11, 12, 13, 21, 22, 23, 101, 111, 1000, 12345, 1234567,
		1234567890123456L, -1, -2, -1234,
	};

	public static void main(String[] args) {
		// Otherwise locales without rules would take those of the default locale.
		ULocale.setDefault(ULocale.ROOT);
		System.out.printf("# The ordinals of ICU4J %s, from CLDR %s:%n",
			VersionInfo.ICU_VERSION, LocaleData.getCLDRVersion());
		System.out.println("#");
		System.out.println("#\tjava -cp icu4j-79.1.jar Ordinals.java > ordinals.txt");
		System.out.println("#");
		System.out.println("# Each line holds a locale and a rule set, then numbers with their ordinals.");

		List<ULocale> locales = new ArrayList<>(Arrays.asList(ULocale.getAvailableLocales()));
		locales.add(ULocale.ROOT);
		locales.sort((a, b) -> a.toLanguageTag().compareTo(b.toLanguageTag()));
		for (ULocale l : locales) {
			RuleBasedNumberFormat f = new RuleBasedNumberFormat(l, RuleBasedNumberFormat.ORDINAL);
			String[] sets = f.getRuleSetNames();
			Arrays.sort(sets);
			for (String set : sets) {
				StringBuilder b = new StringBuilder(l.toLanguageTag()).append('\t').append(set);
				for (long n : numbers) {
					b.append('\t').append(n).append('\t').append(f.format(n, set));
				}
				System.out.println(b);
			}
		}
	}
}
