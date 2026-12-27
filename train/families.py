"""The model families yomi trains. Each pairs a character set with the
languages its training lines draw from and the font folders it renders in."""
import os
from functools import partial

from charsets import ASCII, CAUCASIAN_ETHIOPIC, CJK, INDIC, PHONETIC, RTL, SEA, WESTERN
from synth import Generator, fonts
from textsrc import (CAUCASIAN_ETHIOPIC_LANGS, CJK_LANGS, INDIC_LANGS, RTL_LANGS, SEA_LANGS, SPELLED_LANGS,
                     WESTERN_LANGS, cjk_line, line, phonetic_line, rtl_label, rtl_line, rtl_marked_line, spelled_line)

# name: (charset, languages, line generator, {split: font folders})
# Families in SHAPED render through HarfBuzz, and their labels run in visual
# order.
FAMILIES = {
    "latin": (ASCII, {"en": 1}, line, {"train": ["train"], "heldout": ["heldout"]}),
    "western": (WESTERN, WESTERN_LANGS, line, {"train": ["train"], "heldout": ["heldout"]}),
    # Headlines in the line finder's own crops, for fine-tuning the western
    # model. The western set draws few, none in display fonts or with the
    # joined fi and fl that browsers set.
    "western-headline": (WESTERN, WESTERN_LANGS, line, {"train": ["train", "display", "web"], "heldout": ["heldout"]}),
    # Italics, most with serifs. The western set has them in two sans fonts only.
    # The model of these reads slanted lines beside the western one.
    "italic": (WESTERN, WESTERN_LANGS, line, {"train": ["italic"], "heldout": ["heldout"]}),
    # The letters and marks wordfreq's lists lose, such as ß, İ and ’, and links, for
    # fine-tuning the western model. The western set has none of them.
    "western-spelled": (WESTERN, SPELLED_LANGS, spelled_line, {"train": ["train", "web"], "heldout": ["heldout"]}),
    # Labels beside picture icons, and icons alone, for fine-tuning the western
    # model to read nothing where an icon is.
    "western-icons": (WESTERN, WESTERN_LANGS, line, {"train": ["train"], "heldout": ["heldout"]}),
    # Dictionary pronunciations. The held-out fonts have no phonetic letters,
    # so its held-out lines are ordinary text.
    "phonetic": (PHONETIC, {"en": 6, "fr": 1, "de": 1, "es": 1}, phonetic_line,
                 {"train": ["train"], "heldout": ["heldout"]}),
    "cjk": (CJK, CJK_LANGS, cjk_line, {"train": ["cjk-train", "cjk-hant"], "heldout": ["cjk-heldout"]}),
    # Traditional Chinese alone, in the Ming, older Hei, Kai, rounded and
    # Fangsong faces of Taiwan and Hong Kong screens, for fine-tuning the cjk
    # model, which drew Traditional mostly in Noto Sans TC.
    "cjk-hant": (CJK, {"zh-Hant": 1}, partial(cjk_line, punct=0.16, ascii_punct=0.05),
                 {"train": ["cjk-hant"], "heldout": ["cjk-heldout"]}),
    # CJK with twice the punctuation and less of it in ASCII, for fine-tuning
    # on the curly quotes and full-width marks interfaces set, which the cjk
    # set draws too rarely for the model to prefer them over ASCII.
    "cjk-punct": (CJK, CJK_LANGS, partial(cjk_line, punct=0.16, ascii_punct=0.05),
                  {"train": ["cjk-train"], "heldout": ["cjk-heldout"]}),
    "rtl": (RTL, RTL_LANGS, rtl_line, {"train": ["rtl-train"], "heldout": ["rtl-heldout"]}),
    # Urdu in Nastaliq only, mixed into the rtl family's training. Most rtl
    # fonts set Urdu in Naskh, as no Urdu reader's screen does.
    "rtl-urdu": (RTL, {"ur": 1}, rtl_line, {"train": ["rtl-nastaliq"], "heldout": ["rtl-heldout"]}),
    # Short right-to-left labels in the line finder's own crops, for fine-tuning
    # the rtl model. The rtl set crops every line by its font's height, and the
    # finder crops a word of low letters tighter.
    "rtl-tight": (RTL, {"ar": 5, "fa": 5, "ur": 2, "he": 2}, rtl_label, {"train": ["rtl-train"], "heldout": ["rtl-heldout"]}),
    # Arabic with its vowel signs, which wordfreq strips from every word.
    "rtl-marks": (RTL, {"ar": 5, "fa": 1, "ur": 0.5}, rtl_marked_line, {"train": ["rtl-train"], "heldout": ["rtl-heldout"]}),
    "indic": (INDIC, INDIC_LANGS, line, {"train": ["indic-train"], "heldout": ["indic-heldout"]}),
    # Devanagari alone, in UI sans weights, for fine-tuning the indic model on
    # Hindi interface text. Same alphabet as indic.
    "indic-deva": (INDIC, {"hi": 4, "mr": 1, "ne": 1}, line, {"train": ["indic-deva"], "heldout": ["indic-heldout"]}),
    "sea": (SEA, SEA_LANGS, line, {"train": ["sea-train"], "heldout": ["sea-heldout"]}),
    # Southeast Asian lines in the line finder's own crops, for fine-tuning the
    # sea model. The sea set crops every line by its font's height, and the
    # finder crops large type tighter. sea-bent has the curved Lao stems of
    # macOS, which no open font draws.
    "sea-tight": (SEA, {"th": 3, "lo": 3, "km": 2.5, "my": 3}, line,
                  {"train": ["sea-train", "sea-bent"], "heldout": ["sea-heldout"]}),
    "caucasian-ethiopic": (CAUCASIAN_ETHIOPIC, CAUCASIAN_ETHIOPIC_LANGS, line,
                           {"train": ["cau-train"], "heldout": ["cau-heldout"]}),
}
SHAPED = {"rtl", "rtl-urdu", "rtl-tight", "rtl-marks", "indic", "indic-deva", "sea", "sea-tight"}
# Cropped by ink, as the line finder does.
TIGHT = {"rtl-tight", "rtl-marks", "sea-tight", "western-headline", "italic"}
HEADLINE = {"western-headline"}  # large type
PICTURED = {"western-icons"}  # icons beside the text
SIGNED = {"rtl-marks"}  # half cropped as the engine does for vowel signs


def generator(family, split="train", blank_rate=0.08):
    charset, langs, line_fn, folders = FAMILIES[family]
    return Generator(charset, langs, line_fn, folders[split], blank_rate, split, family in SHAPED, family in TIGHT,
                     family in HEADLINE, family in PICTURED, family in SIGNED)


# The router reads a line's script family, so the engine can pick the model
# without being told the language. Its classes are the families below, plus
# "none" for crops with no text.
ROUTED = ["western", "cjk", "rtl", "indic", "sea", "caucasian-ethiopic"]


class RouterGenerator:
    """Draws lines from every routed family for the router. Each line's label
    is the first routed family whose alphabet covers every character drawn, so
    a Latin-only line from any family counts as Western. Routing is scored the
    same way. None is the last index."""

    def __init__(self, split="train"):
        self.gens = [generator(f, split, blank_rate=0) for f in ROUTED]
        self.alphabets = [set(FAMILIES[f][0]) for f in ROUTED]
        self.split = split

    def sample(self, rng):
        if rng.random() < 0.08:
            from synth import blank
            from prep import prepare
            x = prepare(blank(rng, 1 if rng.random() < 0.5 else 2))
            return x, [len(ROUTED)], "none"
        i = rng.randrange(len(ROUTED))
        x, _, text = self.gens[i].sample(rng)
        drawn = {c for c in text if not c.isspace()}
        i = next((j for j, a in enumerate(self.alphabets) if drawn <= a), i)
        return x, [i], ROUTED[i]


# Thai fonts without the loops, whose letters look like Latin ones.
LOOPLESS = ("Prompt", "Kanit", "Mitr", "Sawasdee", "NotoSansThaiwdth", "Athiti", "Anuphan")


class RouterSeaGenerator:
    """Draws the lines the router was least sure of: one to six words of Burmese,
    of Thai, mostly without loops, and of Lao and Khmer, in the line finder's crop.
    A line is of the script for at least three quarters of its characters, or has
    none of it and counts as RouterGenerator counts it."""

    def __init__(self, split="train"):
        charset, _, line_fn, folders = FAMILIES["sea"]
        every = [f for d in folders[split] for f in fonts(d)]
        loopless = [f for f in every if os.path.basename(f).startswith(LOOPLESS)]

        def words(rng, langs, charset, split, n=None):
            return line_fn(rng, langs, charset, split, n or rng.choice([1, 1, 2, 2, 3, 4, 6]))

        self.gens, self.shares = [], [5, 3, 1, 1.5, 1.5]
        for lang, faces in [("my", every), ("th", loopless), ("th", every), ("lo", every), ("km", every)]:
            g = Generator(charset, {lang: 1}, words, [], 0, split, True, True)
            g.primaries = faces
            self.gens.append(g)
        self.alphabets = [set(FAMILIES[f][0]) for f in ROUTED]

    def sample(self, rng):
        sea = ROUTED.index("sea")
        while True:
            try:
                x, _, text = rng.choices(self.gens, self.shares)[0].sample(rng)
            except RuntimeError:  # no font has every character
                continue
            drawn = [c for c in text if not c.isspace()]
            script = sum(0x0E00 <= ord(c) < 0x1800 for c in drawn)
            if 0 < script < 0.75 * len(drawn):
                continue
            i = next((j for j, a in enumerate(self.alphabets) if set(drawn) <= a), sea)
            if i == sea or rng.random() < 0.5:
                return x, [i], ROUTED[i]


def router_generator(split="train", family="router"):
    return RouterSeaGenerator(split) if family == "router-sea" else RouterGenerator(split)
