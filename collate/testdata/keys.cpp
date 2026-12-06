// keys.cpp writes the test data of package collate with ICU4C:
//
//	P=$(brew --prefix icu4c@79)
//	clang++ -std=c++17 -I$P/include -L$P/lib -Wl,-rpath,$P/lib \
//		-licui18n -licuuc -licudata -o /tmp/keys keys.cpp
//	/tmp/keys > keys.txt

#include <unicode/ucol.h>
#include <unicode/uloc.h>
#include <unicode/ures.h>
#include <unicode/ustring.h>
#include <unicode/utf16.h>
#include <unicode/uversion.h>

#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <set>
#include <string>
#include <vector>

// Strings that tailorings and settings sort apart.
static const std::vector<std::u32string> extras = {
    U"ab", U"Ab", U"aB", U"AB", U"a b", U"a-b", U"a_b", U"a1", U"a10", U"a9", U"a2",
    U"1", U"10", U"2", U"02", U"100", U"1.5", U"１", U"٣", U"á", U"à", U"ä", U"ö",
    U"ü", U"ae", U"oe", U"ue", U"ss", U"ß", U"ch", U"Ch", U"cH", U"ll", U"ñ",
    U"n\u0303", U"cz", U"dz", U"dž", U"lj", U"nj", U"ng", U"aa", U"Aa", U"å", U"æ",
    U"ø", U"þ", U"ð", U"th", U"ij", U"IJ", U"ĳ", U"i\u0307", U"ı", U"İ", U"u\u0308",
    U"ő", U"ű", U"ŋ", U"ə", U"ǆ", U"ǅ", U"x\u0323\u0301", U"e\u0323\u0301",
    U"がっこう", U"カタカナ", U"ｶﾀｶﾅ", U"ー", U"ゝ", U"中文", U"漢字", U"한국어", U"가나",
    U"ㄱ", U"€", U"$", U"%", U"@", U"&", U"´", U"`", U"'", U"\"", U"-", U"–", U"—",
    U"\t", U" ", U"\u00a0", U"\u200b", U"",
};

static std::u16string utf16(const std::u32string &s) {
  std::u16string t;
  for (char32_t c : s) {
    UChar buf[2];
    int32_t n = 0;
    U16_APPEND_UNSAFE(buf, n, c);
    t.append((const char16_t *)buf, n);
  }
  return t;
}

static std::u32string utf32(const std::u16string &s) {
  std::u32string t;
  for (int32_t i = 0; i < (int32_t)s.size();) {
    UChar32 c;
    U16_NEXT(s.data(), i, (int32_t)s.size(), c);
    t.push_back(c);
  }
  return t;
}

static std::u32string upper(const std::u32string &s) {
  std::u16string u = utf16(s);
  UChar buf[256];
  UErrorCode ec = U_ZERO_ERROR;
  int32_t n = u_strToUpper(buf, 256, (const UChar *)u.data(), u.size(), "", &ec);
  return utf32(std::u16string((const char16_t *)buf, n));
}

// probes returns the strings whose keys the test data holds: letters of many
// scripts, and the extras with their uppercase.
static std::vector<std::u32string> probes() {
  std::set<std::u32string> set;
  static const char32_t ranges[][2] = {
      {0x20, 0x17f},    {0x1e00, 0x1eff}, {0x370, 0x3ff},   {0x400, 0x45f},
      {0x5d0, 0x5ea},   {0x621, 0x64a},   {0x905, 0x939},   {0xe01, 0xe2e},
      {0x3041, 0x3096}, {0x30a1, 0x30fa}, {0x1100, 0x1112}, {0x1161, 0x1175},
      {0x4e00, 0x4e80}, {0x5b57, 0x5b60}, {0x9f8d, 0x9fa0}, {0x20000, 0x20010},
  };
  for (auto &r : ranges) {
    for (char32_t c = r[0]; c <= r[1]; c++) set.insert(std::u32string(1, c));
  }
  for (char32_t c = 0xac00; c < 0xd7a4; c += 97) set.insert(std::u32string(1, c));
  for (auto &s : extras) {
    set.insert(s);
    set.insert(upper(s));
  }
  return std::vector<std::u32string>(set.begin(), set.end());
}

static std::string hex(const std::u32string &s) {
  std::string t;
  char buf[16];
  for (char32_t c : s) {
    snprintf(buf, sizeof buf, t.empty() ? "%X" : " %X", (unsigned)c);
    t += buf;
  }
  return t;
}

static UCollator *open(const std::string &tag) {
  char id[256];
  int32_t parsed;
  UErrorCode ec = U_ZERO_ERROR;
  uloc_forLanguageTag(tag.c_str(), id, sizeof id, &parsed, &ec);
  UCollator *coll = ucol_open(id, &ec);
  if (U_FAILURE(ec)) {
    fprintf(stderr, "%s: %s\n", tag.c_str(), u_errorName(ec));
    exit(1);
  }
  return coll;
}

// key returns the sort key of s, without the terminating 0.
static std::string key(UCollator *coll, const std::u32string &s) {
  std::u16string u = utf16(s);
  uint8_t buf[4096];
  int32_t n = ucol_getSortKey(coll, (const UChar *)u.data(), u.size(), buf, sizeof buf);
  return std::string((const char *)buf, n - 1);
}

static std::string tagOf(const char *id) {
  if (std::string(id) == "root") return "und";
  char tag[256];
  UErrorCode ec = U_ZERO_ERROR;
  uloc_toLanguageTag(id, tag, sizeof tag, true, &ec);
  return tag;
}

// tags returns the tags of the locales of ICU's collation data, each alone
// and with the keyword co of each of its collation types, then tags that
// fall back to them and tags with the other keywords.
static std::vector<std::string> tags() {
  std::vector<std::string> tags;
  UErrorCode ec = U_ZERO_ERROR;
  UResourceBundle *index = ures_openDirect(U_ICUDATA_NAME "-coll", "res_index", &ec);
  UResourceBundle *installed = ures_getByKey(index, "InstalledLocales", nullptr, &ec);
  std::vector<std::string> ids = {"root"};
  while (ures_hasNext(installed)) {
    UResourceBundle *r = ures_getNextResource(installed, nullptr, &ec);
    ids.push_back(ures_getKey(r));
    ures_close(r);
  }
  ures_close(installed);
  ures_close(index);
  for (auto &id : ids) {
    std::string tag = tagOf(id.c_str());
    tags.push_back(tag);
    if (tag.find("-u-") != std::string::npos) continue;
    UEnumeration *types = ucol_getKeywordValuesForLocale("collation", id.c_str(), false, &ec);
    std::set<std::string> names;
    while (const char *t = uenum_next(types, nullptr, &ec)) {
      if (std::string(t).rfind("private-", 0) != 0) names.insert(t);
    }
    uenum_close(types);
    for (auto &t : names) {
      tags.push_back(tag + "-u-co-" + uloc_toUnicodeLocaleType("co", t.c_str()));
    }
  }
  for (const char *tag : {
           "zh-TW", "zh-HK", "zh-MO", "zh-SG", "zh-Hant-TW", "yue", "yue-CN", "yue-HK",
           "nb", "nn", "no-NO", "nb-NO", "sr-ME", "sr-Latn-RS", "sr-RS", "kk-CN", "de-AT",
           "de-CH", "es-MX", "ja-JP", "ko-KR", "az-Arab", "hi-Latn", "en-IN", "pt-PT",
           "ff-Adlm-GN", "bs-Cyrl-BA", "de-u-co-pinyin", "sv-u-co-trad", "ko-u-co-searchjl",
           "es-u-co-searchjl", "ja-u-co-unihan", "zh-u-co-big5han",
           "de-u-ks-level1", "de-u-ks-level2", "en-u-ks-level4", "en-u-ka-shifted",
           "en-u-ka-shifted-ks-level4", "en-u-kn", "en-u-kn-true", "en-u-kf-upper",
           "en-u-kf-lower", "en-u-kc", "en-u-kc-ks-level1", "fr-u-kb", "en-u-kr-grek-latn",
           "en-u-kr-digit-latn", "en-u-kr-zzzz-latn", "en-u-kr-latn-digit",
           "en-u-ks-identic", "en-u-kv-space-ka-shifted", "en-u-kv-currency-ka-shifted",
           "da-u-kf-false", "el-u-kr-latn", "ru-u-kr-latn-cyrl", "hi-u-kn-kr-deva-latn",
           "th-u-ka-shifted", "ja-u-ks-level4", "ja-u-kf-upper", "de-u-kk", "vi-u-kb-false",
           "fr-CA-u-kb-false",
       }) {
    tags.push_back(tag);
  }
  return tags;
}

// The tags whose keys the test data holds for the extras.
static const std::vector<std::string> keyTags = {
    "und", "en-u-ks-identic", "en-u-ka-shifted-ks-level4", "en-u-kc-ks-level1",
    "en-u-kc-kf-upper", "en-u-kf-upper", "en-u-kn", "en-u-kr-grek-latn", "fr-CA",
    "cs", "da", "de-u-co-phonebk", "es-u-co-trad", "ja", "ko", "th", "zh-u-co-stroke",
};

// The tags of the comparisons of ill-formed UTF-8.
static const std::vector<std::string> utf8Tags = {
    "en", "en-u-ks-identic", "de-u-kk", "cs", "en-u-ka-shifted-ks-level4", "fr-CA",
};

int main() {
  printf("# The sort keys of ICU %s with CLDR 49:\n#\n#\t/tmp/keys > keys.txt\n#\n",
         U_ICU_VERSION);
  printf("# Each probe line holds a string as hexadecimal code points.\n");
  std::vector<std::u32string> ps = probes();
  for (auto &p : ps) printf("probe\t%s\n", hex(p).c_str());

  printf("#\n# Each hash line holds a tag, the locale of its data in ICU, and the\n");
  printf("# FNV-1a hash of the sort keys of the probes, each with its terminating 0.\n");
  for (auto &tag : tags()) {
    UCollator *coll = open(tag);
    UErrorCode ec = U_ZERO_ERROR;
    const char *actual = ucol_getLocaleByType(coll, ULOC_ACTUAL_LOCALE, &ec);
    uint64_t h = 14695981039346656037ull;
    for (auto &p : ps) {
      std::string k = key(coll, p);
      k.push_back(0);
      for (unsigned char b : k) {
        h ^= b;
        h *= 1099511628211ull;
      }
    }
    printf("hash\t%s\t%s\t%016llx\n", tag.c_str(), actual, (unsigned long long)h);
    ucol_close(coll);
  }

  printf("#\n# Each key line holds a tag, a string and its sort key in hexadecimal.\n");
  for (auto &tag : keyTags) {
    UCollator *coll = open(tag);
    std::set<std::u32string> strs;
    for (auto &s : extras) {
      strs.insert(s);
      strs.insert(upper(s));
    }
    for (auto &s : strs) {
      printf("key\t%s\t%s\t", tag.c_str(), hex(s).c_str());
      for (unsigned char b : key(coll, s)) printf("%02x", b);
      printf("\n");
    }
    ucol_close(coll);
  }

  printf("#\n# Each utf8 line holds two strings of bytes in hexadecimal, many\n");
  printf("# ill-formed, and how they compare in each tag of the utf8tags line.\n");
  printf("utf8tags");
  std::vector<UCollator *> colls;
  for (auto &tag : utf8Tags) {
    printf("\t%s", tag.c_str());
    colls.push_back(open(tag));
  }
  printf("\n");
  static const uint8_t alphabet[] = {'a', 'b', 'c', 'h', 0xe2, 0x82, 0xac, 0xf0, 0x90,
                                     0x80, 0x9f, 0xed, 0xa0, 0xc3, 0xa9, 0xcc, 0x81, 0xff,
                                     0xc0, 0xf4, 0x8f, 0xbf, 0xe0, 0xc2, 0xef, 0xbd};
  uint64_t state = 1;
  auto next = [&](uint64_t n) {
    state ^= state << 13;
    state ^= state >> 7;
    state ^= state << 17;
    return state % n;
  };
  for (int i = 0; i < 2000; i++) {
    std::string s[2];
    for (auto &t : s) {
      for (uint64_t n = next(7); n > 0; n--) t.push_back(alphabet[next(sizeof alphabet)]);
    }
    printf("utf8\t");
    for (unsigned char b : s[0]) printf("%02x", b);
    printf("\t");
    for (unsigned char b : s[1]) printf("%02x", b);
    for (UCollator *coll : colls) {
      UErrorCode ec = U_ZERO_ERROR;
      printf("\t%d", ucol_strcollUTF8(coll, s[0].data(), s[0].size(), s[1].data(),
                                      s[1].size(), &ec));
    }
    printf("\n");
  }
  for (UCollator *coll : colls) ucol_close(coll);
}
