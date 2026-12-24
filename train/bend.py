"""Bends the letters of open Lao fonts, so their upright stems curve as they do in
the Lao type macOS and some print faces use. No open font we know of has that
style. Each of FONTS, from fonts/sea-train, gives one font per strength, in
fonts/sea-bent.

Usage: python bend.py
"""
import os

from fontTools.misc.bezierTools import splitCubicAtT, splitQuadraticAtT
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

HERE = os.path.dirname(os.path.abspath(__file__))
FONTS = ("Dhyana-Regular", "Dhyana-Bold", "Souliyo-Regular", "Phetsarath-Regular", "NotoSansLaoLoopedwdth_wght")
STRENGTHS = (0.25, 0.4, 0.55)
STEPS = 6  # straight pieces per curve or stem
LAO = range(0x0E80, 0x0F00)


def points(pen):
    """Each contour of a recorded glyph as a list of points."""
    out, cur = [], []
    ts = [i / STEPS for i in range(1, STEPS)]
    for op, args in pen.value:
        if op == "moveTo":
            cur = [args[0]]
        elif op == "lineTo":
            (x0, y0), (x1, y1) = cur[-1], args[0]
            cur += [(x0 + (x1 - x0) * i / STEPS, y0 + (y1 - y0) * i / STEPS) for i in range(1, STEPS + 1)]
        elif op == "qCurveTo":
            offs, end = list(args[:-1]), args[-1]
            if end is None:  # a contour with no point on it
                end = tuple((a + b) / 2 for a, b in zip(offs[-1], offs[0]))
                cur = [end]
            for i, c in enumerate(offs):
                to = end if i == len(offs) - 1 else tuple((a + b) / 2 for a, b in zip(c, offs[i + 1]))
                cur += [p[-1] for p in splitQuadraticAtT(cur[-1], c, to, *ts)]
        elif op == "curveTo":
            cur += [p[-1] for p in splitCubicAtT(cur[-1], *args, *ts)]
        elif op in ("closePath", "endPath") and cur:
            (x0, y0), (x1, y1) = cur[-1], cur[0]
            cur += [(x0 + (x1 - x0) * i / STEPS, y0 + (y1 - y0) * i / STEPS) for i in range(1, STEPS)]
            out.append(cur)
            cur = []
    return out


def bend(path, strength, out):
    f = TTFont(path)
    if "fvar" in f:
        f = instantiateVariableFont(f, {a.axisTag: a.defaultValue for a in f["fvar"].axes})
    glyphs, cmap = f.getGlyphSet(), f.getBestCmap()
    glyf = f["glyf"]
    ref = glyf[cmap[0x0E99]]  # no, a letter with neither an ascender nor a tail
    mid, half = (ref.yMin + ref.yMax) / 2, (ref.yMax - ref.yMin) / 2
    bent = {}
    for name in {n for c, n in cmap.items() if c in LAO}:
        pen = DecomposingRecordingPen(glyphs)
        glyphs[name].draw(pen)
        shape = points(pen)
        if not shape:
            continue
        ys = [y for c in shape for _, y in c]
        if max(ys) < mid - half or min(ys) > mid + half:
            continue  # a mark above or below
        xs = [x for c in shape for x, _ in c]
        cx = (min(xs) + max(xs)) / 2
        tt = TTGlyphPen(None)
        for c in shape:
            moved = [(round(cx + (x - cx) * (1 - strength * min(1.2, ((y - mid) / half) ** 2))), round(y)) for x, y in c]
            tt.moveTo(moved[0])
            for p in moved[1:]:
                tt.lineTo(p)
            tt.closePath()
        bent[name] = tt.glyph()
    for name, g in bent.items():
        glyf[name] = g
        g.recalcBounds(glyf)
        f["hmtx"][name] = (f["hmtx"][name][0], g.xMin)
    for t in ("fpgm", "prep", "cvt ", "gasp", "hdmx", "VDMX", "LTSH", "DSIG"):
        if t in f:
            del f[t]
    f.save(out)


if __name__ == "__main__":
    dst = os.path.join(HERE, "fonts", "sea-bent")
    os.makedirs(dst, exist_ok=True)
    for font in FONTS:
        for s in STRENGTHS:
            name = f"{font}-bent{round(s * 100)}.ttf"
            bend(os.path.join(HERE, "fonts", "sea-train", font + ".ttf"), s, os.path.join(dst, name))
            print(name)
