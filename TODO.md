# TODO

Missing features, most important first.

| # | Feature | Why |
|-:|:-|:-|
| 1 | [Calendars](https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Elements) other than Gregorian | ICU writes th-TH dates in the Buddhist era (2569) and fa-IR in the Persian calendar; cldr writes 2026 for both. The biggest job here, since every calendar needs its own arithmetic. |
| 2 | [Number parsing](https://www.unicode.org/reports/tr35/tr35-numbers.html#Parsing_Numbers) | Reading 1.234,5 typed in de. Only free-text amount fields need it; most inputs send plain numbers. |
| 3 | Relative weekdays, as in [last Sunday](https://www.unicode.org/reports/tr35/tr35-dates.html#Calendar_Fields) | Chats and mail show them, but they would take `reltime` from 300 KB to about 660 KB. |
| 4 | [Keyword names](https://www.unicode.org/reports/tr35/tr35-general.html#Display_Name_Elements) | German (Phonebook Sort Order) for de-u-co-phonebk. Rare outside settings screens. |
| 5 | [Date parsing](https://www.unicode.org/reports/tr35/tr35-dates.html#Parsing_Dates_Times) | Localized dates are ambiguous, and date pickers and ISO 8601 cover most input. |
| 6 | [Exemplar characters](https://www.unicode.org/reports/tr35/tr35-general.html#Exemplars) | Index letters for A–Z lists and checking the script of input. Niche. |
| 7 | [Segmentation](https://www.unicode.org/reports/tr35/tr35-general.html#Segmentations) | Mostly UAX #29, which [rivo/uniseg](https://github.com/rivo/uniseg) covers. CLDR adds little beyond sentence-break exceptions like Mr. |
| 8 | [Person names](https://www.unicode.org/reports/tr35/tr35-personNames.html) | New in CLDR and barely used yet. |
| 9 | [Emoji names and keywords](https://www.unicode.org/reports/tr35/tr35-general.html#Annotations) | Only emoji pickers need them, and the data is large. |
| 10 | [Transliteration](https://www.unicode.org/reports/tr35/tr35-general.html#Transforms) | A large rule engine with few users. |
| 11 | [Keyboards](https://www.unicode.org/reports/tr35/tr35-keyboards.html) | For keyboard apps, not a formatting library. |
