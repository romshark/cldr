// translit.cpp writes the test data of package translit with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/translit translit.cpp
//	/tmp/translit > translit.txt

#include <unicode/translit.h>
#include <unicode/uversion.h>

#include <cstdio>
#include <string>
#include <vector>

using icu::StringEnumeration;
using icu::Transliterator;
using icu::UnicodeString;

// Samples of the scripts and notations of the transforms.
static const char *samples[] = {
    // Latin.
    "Hello, World! The quick brown fox jumps over the lazy dog. 0123456789",
    "Ærøskøbing, straße, œuvre, Łódź, Đorđe, þorn, ðæt, Ĳsselmeer, ﬁne ﬂow",
    "àáâãäåāăą çćĉċč ďđ èéêëēĕėęě ĝğġģ ĥħ ìíîïĩīĭįı ĵ ķ ĺļľŀł ñńņňŉŋ",
    "òóôõöøōŏő ŕŗř śŝşšș ţťŧț ùúûüũūŭůűų ŵ ýÿŷ źżž ǆ ǅ Ǆ ǉ ǌ ẞ",
    "ÀÉÎÕÜ ÇÑ ĞİŞ Ǽ ǽ Ȁ ȁ Ḁ ḁ Ạ ạ Ỳ ỳ ʻokina ʼ ʾ ʿ ə ɛ ɔ ŋ ʃ ʒ θ ð",
    "e\xcc\x81 a\xcc\x8a o\xcc\x88\xcc\x84 u\xcc\x88 n\xcc\x83 c\xcc\xa7 s\xcc\x8c x\xcc\xa3\xcc\x81 q\xcc\x87",
    "“Quotes” ‘single’ «guillemets» „low“ — – … • † ‡ © ® ™ ° ± × ÷ ½ ¼ ¾ ‰ ′ ″",
    "€100 £5 ¥3 ₹9 ₽7 $2 ¢ ¤ § ¶ ¿Qué? ¡Hola! ·",
    "Ａｂｃ１２３！＠＃ ｶﾀｶﾅ ﾊﾟﾋﾟ ｧｨ ﾞﾟ ＡＢＣ　ｘｙｚ",
    "Ⅻ ① ⑳ ㊿ ⁰¹²³ ₀₁₂ ⁿ ᵃ ㎏ ㎞ ℃ ℉ № ℡ ™ ﬀ ﬃ ﬅ",
    "Jean-Pierre O'Neil MacDonald McKay van der Berg de la Cruz",
    "ma1 ma2 ma3 ma4 ma5 lu:3 nv3 zhong1guo2 Xi1'an1 er2",
    "mā má mǎ mà ma lǚ nǚ zhōngguó Xī'ān ér Běijīng",
    "dobryj den', privet! Zdravstvujte. Shchuka, zhuk, yozh, eyo",
    "kalimera, Athina, psychi, Thessaloniki, chronos",
    "annyeonghaseyo, hangeul, Seoul, Busan, gwang, jjang",
    "konnichiwa, Toukyou, shinbun, kitte, chotto, ryokan, kyuu, nn",
    "namaste, bhaarat, hindii, krishna, shree, gaNesha, saMskRtam",
    "shalom, ivrit, arabiya, salaam, qahwa, Muhammad",
    "a`b a'c e^ o\" a~ n~ c, ss AE oe",
    "\\u0041 \\U0001F600 U+0042 &#x43; &#68; \\x{45} \\u00e9\\u0301 \\uD83D\\uDE00 \\u004",
    "t\xca\x83\xc9\x99 \xca\x94\xc9\x99 \xc5\x8b \xc9\xb2 \xc9\x9f \xca\x8e \xc9\xa3 \xcf\x87 ts dZ S Z N j\\ x\\ 4 r\\` @ 3 { } V",
    "s{ntIk@ fowntIks tS dZ @U eI aI OI e@ I@ U@",
    // Greek.
    "Ελλάδα Αθήνα Θεσσαλονίκη ψυχή χρόνος Ευαγγέλιο ΟΥΡΑΝΟΣ οὐρανός",
    "ἀρχὴ ἦν ὁ λόγος, καὶ ὁ λόγος ἦν πρὸς τὸν θεόν; ᾅδης ῥήτωρ Ἰησοῦς",
    "ΣΙΣΥΦΟΣ σίσυφος ὈΔΥΣΣΕΎΣ Μπαμπάς γκαράζ ντομάτα αυτό ευχή",
    // Cyrillic.
    "Россия Москва Санкт-Петербург Щука Жук Ёж Эхо Юг Яблоко Хорошо",
    "Україна Київ Їжак Ґанок Єнот Ірпінь Львів Чернігів",
    "Беларусь Мінск Ўзбек Србија Београд Ђорђе Љубљана Њујорк Џеп Ћуприја",
    "Македонија Ѓорче Ќеиф Ѕвезда Монгол Улаанбаатар Өвөр Үнэн Қазақстан Ғалым Ұлы Һ",
    "Тоҷикистон Ҳамза Ӯ Ӣ Кыргызстан Ңыяз Азәрбајҹан Һ Ә Туркменистан",
    // Armenian, Georgian, Hebrew, Arabic, Syriac, Thaana.
    "Հայաստան Երևան Արարատ եւ ու Գյումրի",
    "საქართველო თბილისი ქუთაისი ჭავჭავაძე ღვინო",
    "ישראל ירושלים שָׁלוֹם עִבְרִית תל אביב",
    "العربية مصر القاهرة سلام عليكم ١٢٣ مُحَمَّد",
    "فارسی ایران تهران پژوهش گچ اردو پاکستان ٹوپی ڈاک ے ۱۲۳",
    "ܫܠܡܐ ܣܘܪܝܝܐ ܐܠܗܐ",
    "ދިވެހި މާލެ",
    // Indic.
    "हिन्दी भारत नमस्ते संस्कृतम् क्षत्रिय ज्ञान ऋषि ॐ १२३ क़",
    "বাংলা ঢাকা কলকাতা রবীন্দ্রনাথ ৎ ১২৩",
    "ਪੰਜਾਬੀ ਗੁਰਮੁਖੀ ਅੰਮ੍ਰਿਤਸਰ ਖ਼ ੧੨੩",
    "ગુજરાતી અમદાવાદ ૧૨૩",
    "ଓଡ଼ିଆ ଭୁବନେଶ୍ୱର ୧୨୩",
    "தமிழ் சென்னை ஸ்ரீ ௧௨௩",
    "తెలుగు హైదరాబాద్ ౧౨౩",
    "ಕನ್ನಡ ಬೆಂಗಳೂರು ೧೨೩",
    "മലയാളം തിരുവനന്തപുരം ൧൨൩",
    "සිංහල කොළඹ",
    // Southeast Asian.
    "ภาษาไทย กรุงเทพมหานคร สวัสดีครับ",
    "မြန်မာ ရန်ကုန် ျမန္မာ",
    // Ethiopic, Cherokee, Canadian, Ol Chiki.
    "አማርኛ አዲስ አበባ ኢትዮጵያ ትግርኛ ግዕዝ ቋንቋ ፩፪፫",
    "ᏣᎳᎩ ᎦᏬᏂᎯᏍᏗ",
    "ᐃᓄᒃᑎᑐᑦ ᓄᓇᕗᑦ",
    "ᱥᱟᱱᱛᱟᱲᱤ ᱚᱞ ᱪᱤᱠᱤ",
    // East Asian.
    "中华人民共和国 北京 上海 東京 漢字 简体字 繁體字 乾隆 银行",
    "中國 臺灣 香港 學習 發展 後來 乾淨 了解 頭髮",
    "ひらがな カタカナ とうきょう トウキョウ がっこう キャッ ヴァ ー ゝ ゞ ヽ",
    "ㄅㄆㄇㄈ ㄓㄨㄥ ㄍㄨㄛˊ ㄓㄨㄥˉ",
    "한국어 서울 부산 안녕하세요 ㄱㄴㄷ 갔다 값 읽다 쌍",
    "\xe1\x84\x80\xe1\x85\xa1\xe1\x86\xa8 \xe1\x84\x8b\xe1\x85\xb3\xe1\x86\xab",
    // Mixed.
    "Αθήνα, Москва, 東京, 서울, Ελλάδα and ქუთაისი",
    "",
    " ",
    "a\xcc\x81\xcc\xa3\xcc\x88 \xe1\xbe\x80\xcd\x85 \xe1\x84\x80\xe1\x85\xa1 \xea\xb0\x80\xe1\x86\xa8",
    "\xf0\x9f\x98\x80 \xf0\x9d\x90\x80 \xf0\xa0\x80\x80 \xf0\x90\x8c\xb0 \xe2\x80\x8b \xc2\xa0",
};

// IDs that ICU doesn't list but takes.
static const char *extraIDs[] = {
    "Lower",
    "Upper",
    "Title",
    "NFD",
    "Null",
    "Remove",
    "Hex",
    "ru-Latin",
    "Latin-ru",
    "uk-Latin",
    "el-Latin",
    "el-Latin/BGN",
    "el_GR-Latin",
    "EL-Latin",
    "Latin-el",
    "Latin-el_GR",
    "Grek-Latn",
    "Latn-Grek",
    "Cyrl-Latin/BGN",
    "ja-Latin",
    "ko-Latin",
    "zh-Latin",
    "zh_Hant-Latin",
    "yue-Latin",
    "und_RU-Latin",
    "pa_PK-Latin",
    "iw-Latin",
    "hi-Latin",
    "en-Greek",
    "en_US-Greek",
    "sr_ME-Latin",
    "xyz-Latin",
    "Foo-ASCII",
    "Russian-Latin",
    "Any-ru",
    "Any-Greek/Foo",
    "Greek-Latin/Foo",
    "Any-Latin/Foo",
    "Any-Lower/Foo",
    "[:Greek:] Any-Upper",
    "[:Greek:] Upper",
    "[:Latin:]; Any-Upper",
    "[[:Latin:]-[aeiou]]; Upper; Lower (Upper)",
    "Any-Upper; ([:Greek:])",
    "Any-Lower; [^a] Any-Upper",
    "Any-Latin; Latin-ASCII; Lower",
    "Any-Latin; Latin-ASCII; [:^ASCII:] Remove",
    "Greek-Latin (Latin-Greek)",
    "(Lower)",
    "Lower (Upper)",
    "  Latin-Greek  ",
    "Latin-Greek;",
    "NFD; [:Mn:] Remove; NFC",
    "Hex-Any; Any-Hex/XML",
    "[:Han:] Han-Latin/Names",
    "Any-NFKD; Any-Hex/C",
    "Bopomofo-Latin",
    "",
    ";",
    "[",
    "Latin-",
    "-Latin",
    "Latin-Greek;;",
    "Latin-Greek Greek-Latin",
};

// Rules for Transliterator::createFromRules.
static const char *rules[] = {
    "a > b;",
    "a > b; b > c;",
    "ab > x; a > y; b > z;",
    "a { b } c > x;",
    "^a > x;",
    "a } $ > x;",
    "^ab$ > x;",
    "(a)(b) > $2$1;",
    "(a+) b > x $1 x;",
    "a+ > x;",
    "a* b > x;",
    "a? b > x;",
    "[aeiou]+ > V;",
    "(ab)+ > x;",
    "x > y | z;",
    "a > | b;",
    "b > a; a > | @@ b;",
    "a > b @@ |;",
    "a > xy|z; z > w;",
    "a > @|x;",
    "(a) > &Any-Upper($1) x;",
    "([a-z]+) > &Any-Upper($1);",
    "([a-z]+) > &[aeiou] Any-Upper($1);",
    "(.) > &Any-Hex($1);",
    "::Lower; a > b;",
    "::[a-z]; a > b; ::Upper;",
    ":: [a-c] ; a > d ; b > a ;",
    "::Upper; ::Null; A > b;",
    "::NFD; ::NFC;",
    "::Null;",
    "::(Lower);",
    "::Lower (Upper);",
    "a > b; ::NFD; c > d;",
    "$v = [aeiou]; $c = [^$v]; $v $c > x;",
    "$a = ab; $a > x;",
    "$e = ; a $e > x;",
    "a <> b;",
    "a < b;",
    "a > b ; # comment\nc > d;",
    "[:Lu:] > x;",
    "[:L:] > x;",
    "[[:L:]-[a]] > x;",
    "[:^L:] > x;",
    "[:Greek:] > g;",
    "[:sc=Latn:] > l;",
    "[:gc=Nd:] > d;",
    "[:ccc=230:] > c;",
    "[:Alphabetic:] > a;",
    "[:WSpace:] > _;",
    "[\\p{L}&\\p{Lowercase}] > x;",
    "[{ab}c] > x;",
    "[{abc}{ab}] > x;",
    "'a' > 'b';",
    "'' > x;",
    "\\u0061 > \\u0062;",
    "a > \\'\\\\;",
    "[a-c] > x; [d-f] > y;",
    "a { [:Mn:]+ > ;",
    "[^a] { b > x;",
    "$ { a > x;",
    "a } [b$] > x;",
    "[a$] } b > x;",
    "a > b; a > c;",
    "a > ;",
    "a b > x;",
    "> x;",
    "a > b",
    "a > b; c",
    "a {",
    "[",
    "::Foo-Bar;",
    "",
    "# Only a comment.",
    "use variable range 0xE000 0xE0FF; $v = [aeiou]; $v > x;",
    "(a) (b) > $2 | $1;",
    "x (a) > | $1 y;",
    "a > x; ::Upper; X > y; ::Lower; Y > z;",
    "a <> } b {;",
    "a <> x } b { y;",
};

// Inputs of the rules.
static const char *ruleInputs[] = {
    "abc",
    "aaab cab",
    "bcd ababab",
    "Hello World, Ελλάδα 123",
    "x y z a",
    "a\xcc\x81\xcc\x88 b",
    "",
};

static std::string escape(const UnicodeString &u) {
  std::string s;
  u.toUTF8String(s);
  std::string t;
  for (char c : s) {
    switch (c) {
    case '\\':
      t += "\\\\";
      break;
    case '\t':
      t += "\\t";
      break;
    case '\n':
      t += "\\n";
      break;
    default:
      t += c;
    }
  }
  return t;
}

static std::string escape(const char *s) {
  return escape(UnicodeString::fromUTF8(s));
}

// apply writes the outputs of t that differ from the inputs, by index.
static void apply(const Transliterator *t, const char *const *inputs, int n) {
  for (int i = 0; i < n; i++) {
    UnicodeString in = UnicodeString::fromUTF8(inputs[i]);
    UnicodeString out = in;
    t->transliterate(out);
    if (out != in) {
      printf("%d\t%s\n", i, escape(out).c_str());
    }
  }
}

int main() {
  UVersionInfo v;
  char version[U_MAX_VERSION_STRING_LENGTH];
  u_getVersion(v);
  u_versionToString(v, version);
  printf("# The transforms of ICU %s, which translit.cpp writes:\n", version);
  printf("#\n#\t/tmp/translit > translit.txt\n#\n");
  printf("# S lines hold the samples, I lines IDs and R lines rules, for which the\n");
  printf("# following lines hold the outputs of the samples or of the inputs of R\n");
  printf("# that differ from them, by index. Tabs, newlines and backslashes are\n");
  printf("# escaped as \\t, \\n and \\\\.\n");

  const int numSamples = sizeof samples / sizeof samples[0];
  for (const char *s : samples) {
    printf("S\t%s\n", escape(s).c_str());
  }
  std::vector<std::string> ids;
  UErrorCode ec = U_ZERO_ERROR;
  StringEnumeration *e = Transliterator::getAvailableIDs(ec);
  for (const UnicodeString *id = e->snext(ec); id != nullptr; id = e->snext(ec)) {
    std::string s;
    id->toUTF8String(s);
    ids.push_back(s);
  }
  delete e;
  for (const char *id : extraIDs) {
    ids.push_back(id);
  }
  for (const std::string &id : ids) {
    UParseError pe;
    ec = U_ZERO_ERROR;
    Transliterator *t = Transliterator::createInstance(
        UnicodeString::fromUTF8(id), UTRANS_FORWARD, pe, ec);
    if (U_FAILURE(ec) || t == nullptr) {
      printf("I\t%s\tERR\n", escape(id.c_str()).c_str());
      continue;
    }
    printf("I\t%s\n", escape(id.c_str()).c_str());
    apply(t, samples, numSamples);
    delete t;
  }

  const int numInputs = sizeof ruleInputs / sizeof ruleInputs[0];
  for (const char *s : ruleInputs) {
    printf("N\t%s\n", escape(s).c_str());
  }
  for (const char *r : rules) {
    UParseError pe;
    ec = U_ZERO_ERROR;
    Transliterator *t = Transliterator::createFromRules(
        "Test", UnicodeString::fromUTF8(r), UTRANS_FORWARD, pe, ec);
    if (U_FAILURE(ec) || t == nullptr) {
      printf("R\t%s\tERR\n", escape(r).c_str());
      continue;
    }
    printf("R\t%s\n", escape(r).c_str());
    apply(t, ruleInputs, numInputs);
    delete t;
  }
  return 0;
}
