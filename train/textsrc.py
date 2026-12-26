"""Training text. Words come from wordfreq (code Apache-2.0, word lists
CC-BY-SA 4.0 from its sources). A hash split holds out a fifth of every
language's words, so held-out words never appear in training. Lines mix those
words with the tokens UI text is full of (numbers, dates, versions, paths,
identifiers, acronyms, signs) and with random strings, so the model learns
letters rather than a word list.
"""
import functools
import random
import re
import unicodedata
import zlib

import wordfreq

from charsets import ASCII, UI_SIGNS

# wordfreq languages per script family, with a weight for how often a line
# draws from each.
WESTERN_LANGS = {
    "en": 8, "de": 3, "fr": 3, "es": 3, "it": 2, "pt": 2, "nl": 1.5, "sv": 1, "da": 1,
    "nb": 1, "fi": 1, "is": 0.5, "pl": 2, "cs": 1.5, "sk": 1, "sl": 1, "hu": 1.5, "ro": 1.5,
    "tr": 2, "ca": 1, "lt": 1, "lv": 1, "id": 1, "ms": 1, "fil": 0.5, "vi": 5, "sh": 1,
    "ru": 6, "uk": 4, "bg": 1.5, "mk": 0.5, "el": 3,
}

_ACRONYMS = ("API CLI UI UX ID IDE IO AI GUI URL URI HTTP HTTPS HTML CSS JSON XML SQL SSH DNS VPN "
             "CPU GPU RAM SSD USB PDF PNG JPEG SVG GIF ZIP OK FAQ IT HR CEO VIP IBM MIT ISO UTC GMT "
             "iOS macOS iPadOS iPhone iPad iCloud AirDrop WiFi Wi-Fi LLC Inc Ltd PhD").split()
_UI = ("Settings Profile Account Billing Export Import Share Invite Archive Delete Rename Move Copy "
       "Upload Download Preview Publish Draft Review Merge Branch Commit Deploy Release Search Filter "
       "Sort Refresh Notes Inbox Sent Trash Calendar People Files Photos Music Videos Cancel OK Save "
       "Open Close Help Edit View Window File Tools Options Advanced General Privacy Security").split()


def _held_out(word):
    return zlib.crc32(word.encode()) % 5 == 0


def _fix(lang, w):
    # wordfreq folds Greek final sigma to σ.
    if lang == "el" and w.endswith("σ"):
        w = w[:-1] + "ς"
    return unicodedata.normalize("NFC", w)


def _wiki(lang, n):
    import os
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "data", "wiki", lang + ".txt")
    with open(path, encoding="utf-8") as f:
        return f.read().split("\n")[:n]


class Words:
    """One language's words, train or held-out half, ordered by frequency:
    wordfreq's list, or the Wikipedia list wikitext.py fetched for languages
    wordfreq lacks."""

    _cache = {}

    def __init__(self, lang, split, charset, n=40000):
        key = (lang, split, n)
        if key not in Words._cache:
            source = wordfreq.top_n_list(lang, n) if lang in wordfreq.available_languages() else _wiki(lang, n)
            ws = []
            for w in source:
                w = _fix(lang, w)
                if w and all(c in charset for c in w) and (_held_out(w) == (split == "heldout")):
                    ws.append(w)
            Words._cache[key] = ws
        self.lang, self.words = lang, Words._cache[key]

    def pick(self, rng):
        # Frequent words more often: the index skews toward the head.
        return self.words[min(len(self.words) - 1, int(len(self.words) * rng.random() ** 2.5))]


def _upper(w, lang):
    # Turkish i keeps its dot as a capital.
    return (w.replace("i", "İ") if lang == "tr" else w).upper()


def _case(rng, w, lang):
    r = rng.random()
    if r < 0.55:
        return w
    if r < 0.88:
        # Georgian capitals (Mtavruli) set whole words in headings, never the
        # first letter of a sentence or a name.
        return w if "\u10d0" <= w[:1] <= "\u10ff" else _upper(w[:1], lang) + w[1:]
    up = _upper(w, lang)
    if lang == "el":  # Greek capitals drop the accent in all-caps text
        up = "".join(c for c in unicodedata.normalize("NFD", up) if unicodedata.category(c) != "Mn")
        up = unicodedata.normalize("NFC", up)
    return up


def ui_token(rng, words):
    """A whitespace-free token of the kind UI text is full of."""
    r = rng.random()
    if r < 0.14:
        return str(rng.choice([rng.randint(0, 99), rng.randint(100, 99999), rng.randint(1, 31)]))
    if r < 0.20:
        return rng.choice([f"{rng.randint(1, 12)}/{rng.randint(1, 28)}/{rng.randint(2000, 2030)}",
                           f"{rng.randint(1, 28)}.{rng.randint(1, 12):02d}.{rng.randint(2000, 2030)}",
                           f"{rng.randint(2000, 2030)}-{rng.randint(1, 12):02d}-{rng.randint(1, 28):02d}"])
    if r < 0.25:
        return f"v{rng.randint(0, 9)}.{rng.randint(0, 30)}.{rng.randint(0, 99)}"
    if r < 0.32:
        parts = [words.pick(rng).lower() for _ in range(rng.randint(1, 3))]
        return rng.choice(["~/", "/", "./", ""]) + "/".join(parts) + rng.choice(["", ".go", ".md", ".txt", ".png", ".pdf"])
    if r < 0.38:
        a, b = words.pick(rng), words.pick(rng)
        return rng.choice([f"{a}{b.capitalize()}", f"{a}_{b}", f"{a}-{b}", f"{a}.{b}()"])
    if r < 0.44:
        return f"{rng.randint(1, 12)}:{rng.randint(0, 59):02d}" + rng.choice(["", "", " AM", " PM"]).replace(" ", "")
    if r < 0.50:
        sign = rng.choice("$€£¥₽%#@+-−±×")
        num = rng.choice([str(rng.randint(1, 999)), f"{rng.randint(1, 99)},{rng.randint(0, 99):02d}",
                          f"{rng.randint(1, 9)}.{rng.randint(0, 999):03d}"])
        return sign + num if sign not in "%" else num + sign
    if r < 0.62:
        return rng.choice(_ACRONYMS)
    if r < 0.68:
        return rng.choice(_UI)
    if r < 0.76:
        return rng.choice(UI_SIGNS)
    # A random string over ASCII and the family's letters, in no word order.
    letters = "".join(words.words[rng.randrange(len(words.words))] for _ in range(3))
    pool = ASCII + letters
    return "".join(rng.choice(pool) for _ in range(rng.randint(2, 9)))


def word_token(rng, words):
    w = _case(rng, words.pick(rng), words.lang)
    if rng.random() < 0.15:
        w += rng.choice(".,:;!?)…")
    if rng.random() < 0.05:
        w = rng.choice("(\"'«„“‘[") + w + rng.choice(["", "\"", "»", "“", "”", "’", "]", ")"])
    return w


# The parts of made-up syllables, so the model learns the letters and not a
# word list. _OTHER has the sounds English lacks.
_ONSETS = ("p b t d k g f v s z h m n l r w j θ ð ʃ ʒ tʃ dʒ pl bl kl gl fl sl pr br tr dr kr gr fr θr ʃr sp st sk str skr "
           "kw tw sw sm sn").split()
_VOWELS = "ə ə ə ɪ ɪ ɪ i iː e ɛ æ æ ʌ ɒ ɑː ɑ ɔː ɔ ʊ u uː ɜː ɝ ɚ eɪ aɪ ɔɪ aʊ əʊ oʊ ɪə eə ʊə i ᵊ".split()
_CODAS = "p b t d k g f v s z m n n ŋ l r θ ð ʃ ʒ tʃ dʒ nt nd ŋk st ks lt ld mp ns əʳ ʳ ɹ ɫ ɾ ʔ".split()
_OTHER = "ʁ ʀ ɲ ʎ ɣ β x ç χ ɥ y ʏ ø œ ɐ ɯ ɨ ʉ ɕ ʑ tɕ ʂ ʐ tʂ ɬ ɾ pʰ tʰ kʰ tʲ nʲ dʲ kʷ gʷ ʒ ɔ ɛ ts pf".split()


def _pronunciation(rng):
    n = rng.choice([1, 1, 2, 2, 2, 3, 3, 4])
    stress = rng.randrange(n)
    foreign = rng.random() < 0.2
    dots = rng.random() < 0.15
    out = []
    for i in range(n):
        s = ""
        if n > 1 and i == stress or n == 1 and rng.random() < 0.15:
            s = "ˈ"
        elif n > 2 and rng.random() < 0.25:
            s = "ˌ"
        elif dots and i:
            s = "."
        if rng.random() < 0.85:
            s += rng.choice(_OTHER if foreign and rng.random() < 0.6 else _ONSETS)
        s += rng.choice(_VOWELS)
        if rng.random() < 0.6:
            s += rng.choice(_OTHER if foreign and rng.random() < 0.4 else _CODAS)
        out.append(s)
    return "".join(out)


def phonetic_line(rng, langs, charset, split="train", n=None):
    """One line of a dictionary entry: pronunciations bare, in slashes or in
    brackets, with the headword, region labels and parts of speech around
    them. A held-out line is ordinary text (see families.py)."""
    if split != "train":
        return line(rng, langs, charset, split, n)
    names, weights = zip(*langs.items())
    words = Words(rng.choices(names, weights)[0], split, charset)
    left, right = rng.choice([("/", "/"), ("/", "/"), ("[", "]"), ("", ""), ("", ""), ("|", "|"), ("(", ")")])
    regions = rng.choice([["BrE", "AmE"], ["UK", "US"], ["Brit.", "Amer."], ["British", "American"], [], [], []])
    out = [word_token(rng, words) for _ in range(rng.choice([0, 0, 1, 1, 2]))]
    for i in range(n or rng.choice([1, 1, 2, 2, 3])):
        if regions:
            out.append(regions[i % 2])
        said = " ".join(_pronunciation(rng) for _ in range(rng.choice([1, 1, 1, 2])))
        out.append(left + said + right + rng.choice(["", "", "", ",", ";"]))
    if rng.random() < 0.3:
        out.append(rng.choice(["noun", "verb", "adjective", "adverb", "n.", "v.", "adj.", "N-COUNT", "N-UNCOUNT", "★★★☆☆"]))
    if rng.random() < 0.2:
        out.append(word_token(rng, words))
    return " ".join(out)


_DANDA = {"hi", "mr", "ne", "bn", "pa"}


def line(rng, langs, charset, split="train", n=None):
    """One line of text: mostly words of one language, with UI tokens and the
    occasional English word mixed in."""
    names, weights = zip(*langs.items())
    lang = rng.choices(names, weights)[0]
    words = Words(lang, split, charset)
    en = Words("en", split, charset)
    n = n or rng.choice([1, 1, 1, 2, 2, 2, 3, 3, 4, 5, 6, 8, 10])
    out = []
    for _ in range(n):
        r = rng.random()
        if r < 0.70:
            out.append(word_token(rng, words))
        elif r < 0.78:
            out.append(word_token(rng, en))
        else:
            out.append(ui_token(rng, words))
    if lang in _DANDA and rng.random() < 0.3:
        # These languages end a sentence with a danda, written against the word.
        out[-1] = out[-1].rstrip(".,:;!?") + "।"
    if lang in ("es", "ca") and rng.random() < 0.25:
        # Spanish opens a question or exclamation with an inverted mark.
        mark = rng.choice("?!")
        out[0] = {"?": "¿", "!": "¡"}[mark] + out[0]
        out[-1] = out[-1].rstrip(".,:;!?") + mark
    return " ".join(out)


# What wordfreq's word lists lose. It writes ß as ss, i for İ and ' for ’.
SPELLED_LANGS = {"de": 5, "tr": 4, "en": 6, "fr": 2, "it": 2, "ro": 1, "uk": 1, "ca": 0.5, "nl": 0.5}
_SPELLED = {
    "de": lambda w: "ß" in w,
    "tr": lambda w: w[0] == "i" or "'" in w,
    "ro": lambda w: "ș" in w,
}
_HOSTS = "com org net io dev de fr it com.tr co.uk edu gov app".split()
_DOUBLED = ":: // == && || -- ;; ... ++ << >> ?? ** __".split()


@functools.lru_cache(maxsize=None)
def _spelled_words(lang, split, charset):
    """A language's words, and those of them that wordfreq would misspell."""
    words = Words(lang, split, charset)
    if lang != "de":
        return words, [w for w in words.words if _SPELLED.get(lang, lambda w: "'" in w)(w)]
    # The Wikipedia list keeps the case of a word, and its ß.
    return words, [w for w in _wiki("de", None) if "ß" in w and all(c in charset for c in w)
                   and _held_out(w.lower()) == (split == "heldout")]


def _link(rng, words):
    parts = [words.pick(rng).lower().replace("'", "") for _ in range(rng.randint(1, 4))]
    host = rng.choice(["", "", "www.", "docs."]) + parts[0] + "." + rng.choice(_HOSTS)
    if rng.random() < 0.1:
        host = f"localhost:{rng.randint(1000, 9999)}"
    path = "/".join([""] + parts[1:]) + rng.choice(["", "", "/", ".html", f"?id={rng.randint(1, 999)}"])
    return rng.choice(["https", "https", "https", "http"]) + "://" + host + path


def _curl(rng, text):
    return re.sub(r"(?<=\w)'(?=\w)", "’", text) if rng.random() < 0.6 else text


def spelled_line(rng, langs, charset, split="train", n=None):
    """One line heavy in the spellings wordfreq loses, in links and in the
    doubled marks of code."""
    names, weights = zip(*langs.items())
    lang = rng.choices(names, weights)[0]
    words, lost = _spelled_words(lang, split, frozenset(charset))
    if n is None and rng.random() < 0.35:
        # A sentence, in lower case as most text is. word_token sets half its words in capitals.
        # The power makes half of them among the 500 most common words.
        out = [words.words[int(len(words.words) * rng.random() ** 6)] for _ in range(rng.randint(2, 9))]
        if rng.random() < 0.4:
            out[0] = _upper(out[0][:1], lang) + out[0][1:]
        out[-1] += rng.choice(["", "", ".", ",", ":"])
        return _curl(rng, " ".join(out))
    out = []
    for _ in range(n or rng.choice([1, 1, 1, 2, 2, 3, 3, 4, 5, 6])):
        r = rng.random()
        if r < 0.06:
            out.append(_link(rng, Words("en", split, charset)))
        elif r < 0.14:
            a, b = words.pick(rng), words.pick(rng)
            out.append(rng.choice([a + rng.choice(_DOUBLED) + b, rng.choice(_DOUBLED), a + b.capitalize()]))
        elif r < 0.24:
            out.append(ui_token(rng, words))
        elif r < 0.60 and lost:
            w = lost[int(len(lost) * rng.random() ** 1.5)]
            # The Wikipedia list has a word's own capitals.
            out.append(w if lang == "de" and rng.random() < 0.8 else _case(rng, w, lang))
        else:
            out.append(word_token(rng, words))
    return "".join(c for c in _curl(rng, " ".join(out)) if c in charset or c == " ")


# CJK lines. wordfreq's zh list is Simplified, and OpenCC converts it to
# Taiwan and Hong Kong Traditional with their own wording.
CJK_LANGS = {"zh-Hans": 4, "zh-Hant": 3, "ja": 4, "ko": 3}
# Each language's own punctuation, wide or narrow as its interfaces set it.
# Chinese quotes with curly marks, Taiwan and Japan with corner brackets, and
# Korean uses narrow ASCII marks. Interfaces in all four also mix in ASCII.
_CJK_PUNCT = {
    "zh-Hans": "，。、：；！？（）“”‘’《》…·",
    "zh-Hant": "，。、：；！？（）「」『』“”《》…",
    "ja": "、。：！？（）「」『』【】…・",
    "ko": ".,?!():;“”‘’…·",
}
_ASCII_PUNCT = ".,;:!?()\"'/"
_PAIRS = {"“": "”", "‘": "’", "「": "」", "『": "』", "（": "）", "(": ")", "《": "》", "【": "】"}
# Every Han character. A Simplified word may convert to Traditional
# characters in the set, so the Chinese list keeps any Han character and the
# final filter drops what the set lacks.
_HAN = frozenset(chr(c) for c in range(0x4E00, 0xA000))


class TraditionalWords:
    """wordfreq's Chinese list converted once to Taiwan or Hong Kong
    Traditional, with their wording, in one OpenCC call."""

    _cache = {}

    def __init__(self, region, split, charset):
        key = (region, split)
        if key not in TraditionalWords._cache:
            import opencc
            simplified = Words("zh", split, _sets(charset)[1], n=60000).words
            converted = opencc.OpenCC("s2twp" if region == "tw" else "s2hk").convert("\n".join(simplified))
            TraditionalWords._cache[key] = [w for w in converted.split("\n") if w and all(c in charset for c in w)]
        self.lang, self.words = "zh", TraditionalWords._cache[key]

    def pick(self, rng):
        return self.words[min(len(self.words) - 1, int(len(self.words) * rng.random() ** 2.5))]


_frozen = {}


def _sets(charset):
    """The family's charset frozen, and with every Han character added, made
    once per charset object."""
    key = id(charset)
    if key not in _frozen:
        f = frozenset(charset)
        _frozen[key] = (charset, f, f | _HAN)
    return _frozen[key][1], _frozen[key][2]


def cjk_line(rng, langs, charset, split="train", n=None, punct=0.08, ascii_punct=0.2):
    """One line of Chinese, Japanese or Korean UI-like text: words run
    together (Korean mostly spaced), the language's punctuation with quotes and
    brackets around a word, and Latin tokens (numbers, acronyms, English words)
    mixed in, as CJK interfaces write them. punct is the share of tokens that
    are punctuation, and ascii_punct the share of those in ASCII."""
    names, weights = zip(*langs.items())
    lang = rng.choices(names, weights)[0]
    charset, with_han = _sets(charset)
    if lang == "zh-Hant":
        words = TraditionalWords("tw" if rng.random() < 0.7 else "hk", split, charset)
    elif lang == "zh-Hans":
        words = Words("zh", split, with_han, n=60000)
    else:
        words = Words(lang, split, charset, n=60000)
    en = Words("en", split, charset)
    n = n or rng.choice([1, 2, 2, 3, 4, 5, 6, 8, 10, 14, 18])
    parts = []
    for i in range(n):
        r = rng.random()
        if r < 0.86 - punct:
            tok = words.pick(rng)
        elif r < 0.86:
            tok = rng.choice(_ASCII_PUNCT if rng.random() < ascii_punct else _CJK_PUNCT[lang])
            if tok in _PAIRS:
                tok += words.pick(rng) + _PAIRS[tok]
            elif tok in _PAIRS.values():
                continue
        elif r < 0.93:
            tok = " " + ui_token(rng, en) + " "
        else:
            tok = " " + word_token(rng, en) + " "
        sep = " " if lang == "ko" and rng.random() < 0.6 and i else ""
        parts.append(sep + tok)
    text = " ".join("".join(parts).split())
    return "".join(c for c in text if c in charset or c == " ")


# Right-to-left lines: Arabic, Persian, Urdu and Hebrew words, with Latin
# words, digits (Arabic-Indic in Arabic, Persian in Persian and Urdu, European
# in all) and UI tokens mixed in, as such interfaces write them.
RTL_LANGS = {"ar": 5, "fa": 3, "ur": 2, "he": 4}
_RTL_DIGITS = {"ar": "٠١٢٣٤٥٦٧٨٩", "fa": "۰۱۲۳۴۵۶۷۸۹", "ur": "۰۱۲۳۴۵۶۷۸۹"}


def rtl_line(rng, langs, charset, split="train", n=None):
    names, weights = zip(*langs.items())
    lang = rng.choices(names, weights)[0]
    words = Words(lang, split, charset)
    en = Words("en", split, charset)
    n = n or rng.choice([1, 1, 2, 2, 3, 3, 4, 5, 6, 8, 10])
    out = []
    for _ in range(n):
        r = rng.random()
        if r < 0.75:
            w = words.pick(rng)
            if rng.random() < 0.1:
                w += rng.choice("،.:؟!" if lang != "he" else ".,:?!")
            out.append(w)
        elif r < 0.83:
            out.append(word_token(rng, en))
        elif r < 0.92 and lang in _RTL_DIGITS and rng.random() < 0.7:
            d = _RTL_DIGITS[lang]
            out.append("".join(rng.choice(d) for _ in range(rng.randint(1, 4))))
        else:
            out.append(ui_token(rng, en))
    return "".join(c for c in " ".join(out) if c in charset or c == " ")


def rtl_label(rng, langs, charset, split="train", n=None):
    """One to three words, as a menu or a button holds."""
    return rtl_line(rng, langs, charset, split, n or rng.choice([1, 1, 1, 2, 2, 3]))


_VOWEL_SIGNS = "\u064e" * 9 + "\u0650" * 5 + "\u064f" * 4 + "\u0652" * 3  # fatha, kasra, damma, sukun
_SHADDA = "\u0651"
_TANWIN = "\u064b\u064c\u064d"
_HARAKAT = set(_VOWEL_SIGNS + _SHADDA + _TANWIN + "\u0670")


def _mark(rng, w):
    """w with vowel signs drawn at random, on one letter or on most. Real marked
    words repeat a few patterns, so some lines take these."""
    letters = [i for i, c in enumerate(w) if c not in "آىء"]
    if not letters:
        return w
    signs = {}
    # Most often the only sign is the double fatha of an adverb such as شكرًا, on the
    # letter before the alef or, in a third of Arabic Wikipedia, on the alef.
    alef = len(w) > 2 and w[-1] == "ا"
    end = len(w) - 1 - (alef and rng.random() < 0.65)
    if alef and rng.random() < 0.5:
        signs[end] = _TANWIN[0]
    elif rng.random() < 0.5:
        i = rng.choice(letters)
        signs[i] = _SHADDA if i and rng.random() < 0.6 else rng.choice(_VOWEL_SIGNS + _TANWIN)
    else:
        for i in letters:
            if w[i] in "اوي" and rng.random() < 0.8:
                continue
            signs[i] = rng.choice(_VOWEL_SIGNS) + (_SHADDA if i and rng.random() < 0.12 else "")
        if rng.random() < 0.3:
            signs[end] = _TANWIN[0] if alef else rng.choice(_TANWIN)
    return unicodedata.normalize("NFC", "".join(c + signs.get(i, "") for i, c in enumerate(w)))


def _marked_words(split, _cache={}):
    """The words of Arabic Wikipedia that have vowel signs, which wordfreq strips.
    They split by their bare spelling, as the words without signs do."""
    if split not in _cache:
        bare = str.maketrans("", "", "".join(_HARAKAT))
        _cache[split] = [w for w in _wiki("ar", None)
                         if _HARAKAT & set(w) and _held_out(w.translate(bare)) == (split == "heldout")]
    return _cache[split]


def rtl_marked_line(rng, langs, charset, split="train", n=None):
    """rtl_line with vowel signs on one word, on some or on all."""
    share = rng.choice([0, 0.5, 1])
    out = rtl_line(rng, langs, charset, split, n or rng.choice([1, 1, 2, 2, 3, 4, 6])).split()
    arabic = [i for i, w in enumerate(out) if all("\u0620" <= c <= "\u06d3" and c.isalpha() for c in w)]
    first = rng.choice(arabic) if arabic else None
    for i in arabic:
        if out[i][-1] == "ه" and rng.random() < 0.4:
            out[i] = out[i][:-1] + "ۀ"  # a Persian ending whose sign is no vowel
        elif i == first or rng.random() < share:
            out[i] = rng.choice(_marked_words(split)) if rng.random() < 0.7 else _mark(rng, out[i])
    return "".join(c for c in " ".join(out) if c in charset or c == " ")


INDIC_LANGS = {"hi": 4, "mr": 2, "ne": 1, "bn": 3, "pa": 1.5, "gu": 1.5, "ta": 2, "te": 2, "kn": 1.5, "ml": 1.5, "si": 1}
SEA_LANGS = {"th": 4, "lo": 1.5, "km": 2, "my": 2}
CAUCASIAN_ETHIOPIC_LANGS = {"ka": 2, "hy": 2, "am": 2}
