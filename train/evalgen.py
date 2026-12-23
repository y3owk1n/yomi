"""Writes evaluation pages: UI-like HTML in the macOS system font and SF Mono,
light and dark, 11 to 16 px, each page in one language. render.swift renders
them in WebKit and collects each word's exact box and text.

Sources:
  ui:fr,de,ru,...   interface strings of this Mac's apps (uistrings.py), never
                    used in training
  heldout:FAMILY    training-style lines over the held-out half of the words
  open:fr,hi,...    Firefox's interface strings (openstrings.py) in the
                    held-out open fonts, for the open set render_pw.py renders
                    on any platform
  phonetic:en,zh,.. dictionary entries with real pronunciations (phonetics.py)

Usage: python evalgen.py OUTDIR SOURCE [PAGES_PER_LANG] [SEED]
"""
import html
import json
import os
import random
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from families import FAMILIES  # noqa: E402
from synth import coverage_of  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))


class UIStrings:
    def __init__(self, lang):
        self.strings = json.load(open(os.path.join(HERE, "data", "uistrings.json")))[lang]

    def phrase(self, rng, n):
        words = []
        while len(words) < n:
            words += rng.choice(self.strings).split()
        return " ".join(words[:n])

    def token(self, rng):
        return rng.choice([s for s in (rng.choice(self.strings) for _ in range(8)) if len(s.split()) <= 2] or ["OK"]).split()[0]


# The held-out font each language's open pages are set in. IBM Plex Sans,
# held out too, follows it for the Latin letters a string borrows.
OPEN_FONTS = {
    **{k: "heldout/IBMPlexSanswdth_wght.ttf" for k in
       ("cs", "de", "el", "en", "es", "fr", "hu", "it", "nl", "pl", "pt_BR", "ro", "ru", "sv", "tr", "uk", "vi")},
    "zh_CN": "cjk-heldout/NotoSansHKwght.ttf", "zh_TW": "cjk-heldout/NotoSansHKwght.ttf",
    "ja": "cjk-heldout/IBMPlexSansJP-Regular.ttf", "ko": "cjk-heldout/IBMPlexSansKR-Regular.ttf",
    "ar": "rtl-heldout/IBMPlexSansArabic-Regular.ttf", "fa": "rtl-heldout/IBMPlexSansArabic-Regular.ttf",
    "ur": "rtl-heldout/IBMPlexSansArabic-Regular.ttf", "he": "rtl-heldout/IBMPlexSansHebrew-Regular.ttf",
    "hi": "indic-heldout/IBMPlexSansDevanagari-Regular.ttf", "mr": "indic-heldout/IBMPlexSansDevanagari-Regular.ttf",
    "ne": "indic-heldout/IBMPlexSansDevanagari-Regular.ttf", "bn": "indic-heldout/NotoSerifBengaliwdth_wght.ttf",
    "gu": "indic-heldout/NotoSerifGujaratiwght.ttf", "pa": "indic-heldout/NotoSerifGurmukhiwght.ttf",
    "kn": "indic-heldout/NotoSerifKannadawght.ttf", "ml": "indic-heldout/NotoSerifMalayalamwght.ttf",
    "si": "indic-heldout/NotoSerifSinhalawdth_wght.ttf", "ta": "indic-heldout/NotoSerifTamilwdth_wght.ttf",
    "te": "indic-heldout/NotoSerifTeluguwght.ttf", "th": "sea-heldout/IBMPlexSansThai-Regular.ttf",
    "lo": "sea-heldout/NotoSerifLaowdth_wght.ttf", "km": "sea-heldout/NotoSerifKhmerwdth_wght.ttf",
    "my": "sea-heldout/NotoSerifMyanmar-Regular.ttf", "ka": "cau-heldout/NotoSerifGeorgianwdth_wght.ttf",
    "hy": "cau-heldout/NotoSerifArmenianwdth_wght.ttf",
}
OPEN_LATIN = "heldout/IBMPlexSanswdth_wght.ttf"
OPEN_MONO = "heldout/IBMPlexMono-Regular.ttf"


class OpenStrings(UIStrings):
    """Firefox's strings for lang that its open fonts draw in full, so no page
    falls back to a font of the machine rendering it."""

    def __init__(self, lang):
        have = coverage_of(os.path.join(HERE, "fonts", OPEN_FONTS[lang])) | coverage_of(os.path.join(HERE, "fonts", OPEN_LATIN))
        with open(os.path.join(HERE, "data", "openstrings.json"), encoding="utf-8") as f:
            strings = json.load(f)[lang]
        self.strings = [t for t in strings if all(ord(c) in have for c in t if not c.isspace())]


def open_css(out, lang):
    """@font-face rules for lang's open fonts, copied next to the pages."""
    import shutil
    os.makedirs(os.path.join(out, "fonts"), exist_ok=True)
    faces = []
    for name, rel in (("open-text", OPEN_FONTS[lang]), ("open-latin", OPEN_LATIN), ("open-mono", OPEN_MONO)):
        base = os.path.basename(rel)
        shutil.copyfile(os.path.join(HERE, "fonts", rel), os.path.join(out, "fonts", base))
        faces.append(f"@font-face{{font-family:{name};src:url('fonts/{base}')}}")
    return "".join(faces) + ("body{font-family:open-text,open-latin}"
                             ".mono{font-family:open-mono,open-text,open-latin}")


class HeldOut:
    def __init__(self, family, lang):
        charset, _, self.line_fn, _ = FAMILIES[family]
        self.charset, self.langs = set(charset), {lang: 1}

    def phrase(self, rng, n):
        return self.line_fn(rng, self.langs, self.charset, "heldout", n)

    def token(self, rng):
        return self.line_fn(rng, self.langs, self.charset, "heldout", 1)


def entries(rng, lang, size, dark):
    """A dictionary page: the entry lines of phonetics.py in two columns."""
    from phonetics import lines
    rows = lines(lang)
    start = rng.randrange(0, len(rows), 2)
    rows = rows[start:] + rows[:start]
    # In zh a gloss follows its entry, so its columns split at the middle.
    columns = (rows[:len(rows) // 2], rows[len(rows) // 2:]) if lang == "zh" else (rows[0::2], rows[1::2])
    cols = "".join(f"<div style='position:absolute;top:14px;left:{x}px;width:600px'>"
                   + "".join(f"<p style='white-space:nowrap'>{esc(t)}</p>" for t in col) + "</div>"
                   for x, col in zip((20, 650), columns))
    return (f"<!doctype html><html lang={lang}><head><meta charset=utf-8><style>{CSS} body{{font-size:{size}px}}</style>"
            f"<script>{JS}</script></head><body class='{'dark' if dark else ''}'>{cols}</body></html>")


JS = r"""
window.__words = () => {
  const out = [];
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = walk.nextNode())) {
    const p = n.parentElement;
    if (!p || p.closest("script,style")) continue;
    const cs = getComputedStyle(p);
    const t = n.textContent;
    const re = /\S+/g; let m;
    while ((m = re.exec(t))) {
      const r = document.createRange();
      r.setStart(n, m.index); r.setEnd(n, m.index + m[0].length);
      const rects = r.getClientRects();
      // A token that wraps, as a CJK sentence with no spaces does, becomes a
      // word per line it sits on, from its characters' own boxes.
      const parts = [];
      if (rects.length === 1) {
        parts.push([m[0], rects[0]]);
      } else {
        let run = "", box = null, i = m.index;
        for (const ch of m[0]) {
          const cr = document.createRange();
          cr.setStart(n, i); cr.setEnd(n, i + ch.length);
          i += ch.length;
          const cb = cr.getClientRects()[0];
          if (!cb) continue;
          if (box && Math.abs(cb.top - box.top) < box.height / 2) {
            run += ch;
            box = {left: box.left, top: Math.min(box.top, cb.top), right: Math.max(box.right, cb.right),
                   bottom: Math.max(box.bottom, cb.bottom), height: box.height};
          } else {
            if (box) parts.push([run, box]);
            run = ch;
            box = {left: cb.left, top: cb.top, right: cb.right, bottom: cb.bottom, height: cb.height};
          }
        }
        if (box) parts.push([run, box]);
      }
      for (const [t2, b0] of parts) {
        const b = {left: b0.left, top: b0.top, right: b0.right, bottom: b0.bottom,
                   width: b0.right - b0.left, height: b0.bottom - b0.top};
        if (b.width < 2 || b.right > innerWidth || b.bottom > innerHeight || b.top < 0 || b.left < 0) continue;
        out.push({t: t2, x: b.left, y: b.top, w: b.width, h: b.height,
                  size: parseFloat(cs.fontSize), mono: cs.fontFamily.includes("mono")});
      }
    }
  }
  return JSON.stringify(out);
};
"""

CSS = """
*{box-sizing:border-box} body{margin:0;width:1280px;height:800px;overflow:hidden;
 font-family:-apple-system,system-ui,sans-serif;background:var(--bg);color:var(--fg)}
body{--bg:#fff;--fg:#1d1d1f;--mut:#6e6e73;--line:#e5e5e7;--acc:#0a66d6;--card:#f5f5f7}
body.dark{--bg:#1e1e1e;--fg:#e8e8e8;--mut:#9a9a9a;--line:#333;--acc:#3a8ef6;--card:#2a2a2a}
.mono{font-family:ui-monospace,"SF Mono",Menlo,monospace}
nav{position:absolute;left:0;top:0;bottom:0;width:230px;border-right:1px solid var(--line);padding:10px}
nav div{padding:5px 8px;border-radius:6px} nav div.on{background:var(--acc);color:#fff}
main{position:absolute;left:250px;top:0;right:0;bottom:0;padding:14px 20px}
.mut{color:var(--mut)} a{color:var(--acc);text-decoration:none}
.btn{display:inline-block;padding:4px 12px;border-radius:6px;border:1px solid var(--line);margin:4px 6px 4px 0}
.pri{background:var(--acc);color:#fff;border-color:var(--acc)}
.card{background:var(--card);border-radius:8px;padding:8px 12px;margin:8px 0}
table{border-collapse:collapse} td{padding:3px 12px 3px 0;border-bottom:1px solid var(--line);white-space:nowrap}
p{margin:6px 0;line-height:1.35}
"""


def esc(s):
    return html.escape(s, quote=False)


def page(rng, src, lang, size, dark, css=""):
    ph, tok = src.phrase, src.token
    nav = "".join(f'<div class="{"on" if i == 3 else ""}">{esc(ph(rng, rng.randint(1, 2)))}</div>'
                  for i in range(rng.randint(10, 22)))
    body = [f"<h3 style='margin:4px 0'>{esc(ph(rng, rng.randint(2, 4)))}</h3>"]
    for _ in range(rng.randint(2, 3)):
        body.append(f"<p>{esc(ph(rng, rng.randint(14, 30)))} <a href=#>{esc(ph(rng, 2))}</a> "
                    f"<span class=mut>{esc(ph(rng, rng.randint(4, 10)))}</span></p>")
    body.append("<div>" + "".join(f'<span class="btn {"pri" if i == 0 else ""}">{esc(ph(rng, rng.randint(1, 2)))}</span>'
                                  for i in range(rng.randint(3, 6))) + "</div>")
    rows = "".join("<tr>" + "".join(f"<td{' class=mono' if c == 2 else ''}>{esc(tok(rng))}</td>" for c in range(5)) + "</tr>"
                   for _ in range(rng.randint(5, 9)))
    body.append(f"<table>{rows}</table>")
    body.append("<div class='card mono'>" + "<br>".join(esc(ph(rng, rng.randint(3, 8))) for _ in range(rng.randint(3, 5))) + "</div>")
    body.append(f"<p class=mut>{esc(ph(rng, rng.randint(10, 20)))}</p>")
    cls = "dark" if dark else ""
    return (f"<!doctype html><html lang={lang}><head><meta charset=utf-8><style>{CSS} {css} body{{font-size:{size}px}}</style>"
            f"<script>{JS}</script></head><body class='{cls}'><nav>{nav}</nav><main>{''.join(body)}</main></body></html>")


def main():
    out, source = sys.argv[1], sys.argv[2]
    per = int(sys.argv[3]) if len(sys.argv) > 3 else 2
    rng = random.Random(int(sys.argv[4]) if len(sys.argv) > 4 else 20261122)
    kind, arg = source.split(":", 1)
    os.makedirs(out, exist_ok=True)
    if kind == "phonetic":
        langs = arg.split(",")
        make = None
    elif kind in ("ui", "open"):
        langs = arg.split(",")
        make = UIStrings if kind == "ui" else OpenStrings
    else:
        family = arg
        langs = list(FAMILIES[family][1])
        make = lambda lang: HeldOut(family, lang)  # noqa: E731
    sizes = [11, 12, 13, 14, 16]
    names = []
    for lang in langs:
        src = make(lang) if make else None
        css = open_css(out, lang) if kind == "open" else ""
        for i in range(per):
            size, dark = rng.choice(sizes), i % 2 == 1
            name = f"{lang}-{i}-{size}px{'-dark' if dark else ''}"
            html = page(rng, src, lang.split("_")[0], size, dark, css) if make else entries(rng, lang, size, dark)
            with open(os.path.join(out, name + ".html"), "w") as f:
                f.write(html)
            names.append(name)
    with open(os.path.join(out, "pages.txt"), "w") as f:
        f.write("\n".join(names) + "\n")
    print(len(names), "pages in", out)


if __name__ == "__main__":
    main()
