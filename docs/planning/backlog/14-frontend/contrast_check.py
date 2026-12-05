"""WCAG 2.2 contrast audit for the maintainerd palettes (current and proposed).

Colours are hex, rgba() over a backdrop, or oklch(). OKLCH is converted with the
Ottosson matrices; out-of-sRGB values are flagged and clipped (what an sRGB
screen shows).
"""
import math, re, sys

def srgb_to_lin(c):
    return c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4

def lin_to_srgb(c):
    return 12.92 * c if c <= 0.0031308 else 1.055 * c ** (1 / 2.4) - 0.055

def oklch_to_rgb(L, C, H):
    a, b = C * math.cos(math.radians(H)), C * math.sin(math.radians(H))
    l_ = L + 0.3963377774 * a + 0.2158037573 * b
    m_ = L - 0.1055613458 * a - 0.0638541728 * b
    s_ = L - 0.0894841775 * a - 1.2914855480 * b
    l, m, s = l_ ** 3, m_ ** 3, s_ ** 3
    r = +4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s
    g = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s
    bl = -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s
    lin = (r, g, bl)
    in_gamut = all(-1e-4 <= x <= 1 + 1e-4 for x in lin)
    rgb = tuple(min(1, max(0, lin_to_srgb(min(1, max(0, x))))) for x in lin)
    return rgb, in_gamut

def rgb_to_oklch(rgb):
    r, g, b = (srgb_to_lin(x) for x in rgb)
    l = 0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b
    m = 0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b
    s = 0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b
    l_, m_, s_ = l ** (1 / 3), m ** (1 / 3), s ** (1 / 3)
    L = 0.2104542553 * l_ + 0.7936177850 * m_ - 0.0040720468 * s_
    a = 1.9779984951 * l_ - 2.4285922050 * m_ + 0.4505937099 * s_
    bb = 0.0259040371 * l_ + 0.7827717662 * m_ - 0.8086757660 * s_
    C = math.hypot(a, bb)
    H = math.degrees(math.atan2(bb, a)) % 360
    return L, C, H

def parse(v, under=None):
    """Return (rgb tuple 0..1, in_gamut). rgba()/alpha composited over `under`."""
    v = v.strip()
    m = re.fullmatch(r"#([0-9a-fA-F]{6})", v)
    if m:
        h = m.group(1)
        return tuple(int(h[i:i + 2], 16) / 255 for i in (0, 2, 4)), True
    m = re.fullmatch(r"oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*(?:/\s*([\d.]+)%?)?\s*\)", v)
    if m:
        rgb, g = oklch_to_rgb(float(m.group(1)), float(m.group(2)), float(m.group(3)))
        if m.group(4):
            a = float(m.group(4)); a = a / 100 if a > 1 else a
            return blend(rgb, a, under), g
        return rgb, g
    m = re.fullmatch(r"rgba\((\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\)", v)
    if m:
        rgb = tuple(int(m.group(i)) / 255 for i in (1, 2, 3))
        return blend(rgb, float(m.group(4)), under), True
    m = re.fullmatch(r"(.+?)\s*@\s*([\d.]+)", v)  # "<colour> @ 0.5" = alpha
    if m:
        rgb, g = parse(m.group(1))
        return blend(rgb, float(m.group(2)), under), g
    raise ValueError(v)

def blend(rgb, a, under):
    assert under is not None, "alpha colour needs a backdrop"
    ub, _ = parse(under)
    return tuple(a * x + (1 - a) * y for x, y in zip(rgb, ub))

def lum(rgb):
    r, g, b = (srgb_to_lin(x) for x in rgb)
    return 0.2126 * r + 0.7152 * g + 0.0722 * b

def ratio(fg, bg):
    if " over " in bg:  # "<colour> @ a over <backdrop>"
        top, under = bg.split(" over ")
        bg = hexof(top, under)
    bgc, _ = parse(bg)
    fgc, _ = parse(fg, under=bg)
    a, b = sorted((lum(fgc), lum(bgc)), reverse=True)
    return (a + 0.05) / (b + 0.05)

def hexof(v, under=None):
    if " over " in v:
        v, under = v.split(" over ")
    rgb, _ = parse(v, under)
    return "#" + "".join(f"{round(x * 255):02x}" for x in rgb)

def okfmt(v):
    rgb, _ = parse(hexof(v))
    L, C, H = rgb_to_oklch(rgb)
    return f"oklch({L:.3f} {C:.3f} {H:.1f})"

def report(title, pairs):
    print(f"\n## {title}")
    print("| Pair | Foreground | Background | Ratio | Need | Result |")
    print("|---|---|---|---|---|---|")
    fails = 0
    for name, fg, bg, need in pairs:
        r = ratio(fg, bg)
        ok = r >= need
        fails += not ok
        print(f"| {name} | `{fg}` | `{bg}` | {r:.2f} | {need} | {'pass' if ok else '**FAIL**'} |")
    return fails

# ---------------------------------------------------------------- CURRENT
W = "#ffffff"
CUR_LIGHT = [
    ("foreground / background", "#1f252e", "#f6f7f9", 4.5),
    ("foreground / card", "#1f252e", W, 4.5),
    ("muted-foreground / background", "#647084", "#f6f7f9", 4.5),
    ("muted-foreground / card", "#647084", W, 4.5),
    ("muted-foreground / muted", "#647084", "#f0f2f5", 4.5),
    ("muted-foreground / accent (hover row, selected)", "#647084", "#e9edf3", 4.5),
    ("side section label #667085 / side panel", "#667085", "#f6f7f9", 4.5),
    ("side sub-item #5b677a / hover #edf1f6", "#5b677a", "#edf1f6", 4.5),
    ("side chevron #7b8797 / side panel (icon)", "#7b8797", "#f6f7f9", 3),
    ("side active icon / active bg", "#2563eb", "#e4eaf2", 3),
    ("primary-fg / primary (CSS fallback, v4 blue-600)", "oklch(0.985 0 0)", "oklch(0.546 0.245 262.881)", 4.5),
    ("white / primary (branding #2563eb)", W, "#2563eb", 4.5),
    ("white / primary hover #1d4ed8", W, "#1d4ed8", 4.5),
    ("primary as link / card", "#2563eb", W, 4.5),
    ("white / destructive (CSS, v4 red-600)", W, "oklch(0.577 0.245 27.325)", 4.5),
    ("white / destructive button #dc2626", W, "#dc2626", 4.5),
    ("text-destructive / card", "oklch(0.577 0.245 27.325)", W, 4.5),
    ("text-red-500 (field errors) / card", "oklch(0.637 0.237 25.331)", W, 4.5),
    ("input border #d1d8e2 / card", "#d1d8e2", W, 3),
    ("border #dce1e8 / card (decorative)", "#dce1e8", W, 3),
    ("switch off #d1d8e2 / card", "#d1d8e2", W, 3),
    ("switch thumb #f6f7f9 / switch off", "#f6f7f9", "#d1d8e2", 3),
    ("focus ring ring/50 / card", "oklch(0.546 0.245 262.881 / 50%)", W, 3),
    ("focus ring ring/50 / background", "oklch(0.546 0.245 262.881 / 50%)", "#f6f7f9", 3),
    ("status dot positive #00bc7d / badge bg", "#00bc7d", "#f6f7f9", 3),
    ("status dot in-progress #f0b100 / badge bg", "#f0b100", "#f6f7f9", 3),
    ("status dot negative #fb2c36 / badge bg", "#fb2c36", "#f6f7f9", 3),
    ("text-emerald-600 / card", "oklch(0.596 0.145 163.225)", W, 4.5),
    ("text-emerald-600 / emerald-500/10 on card", "oklch(0.596 0.145 163.225)", "oklch(0.696 0.17 162.48) @ 0.1 over #ffffff", 4.5),
    ("text-amber-600 / card", "oklch(0.666 0.179 58.318)", W, 4.5),
    ("text-amber-600 / amber-500/10 on card", "oklch(0.666 0.179 58.318)", "oklch(0.769 0.188 70.08) @ 0.1 over #ffffff", 4.5),
    ("text-green-600 / card", "oklch(0.627 0.194 149.214)", W, 4.5),
    ("top panel text #cbd5e1 / control on #0f172a", "#cbd5e1", "rgba(255,255,255,0.05) over #0f172a", 4.5),
    ("toastify light text #757575 / white", "#757575", W, 4.5),
]
# rgba(255,255,255,0.05) over #0f172a = #1a2233 (precomputed below as check)

CUR_DARK_CSS = [  # .dark in index.css / palette-dark.css (never applied: no code sets .dark)
    ("foreground / background", "oklch(0.984 0.003 247.858)", "oklch(0.129 0.042 264.695)", 4.5),
    ("muted-foreground / card", "oklch(0.704 0.04 264.052)", "oklch(0.208 0.042 264.695)", 4.5),
    ("muted-foreground / muted", "oklch(0.704 0.04 264.052)", "oklch(0.279 0.041 260.031)", 4.5),
    ("primary-fg / primary (blue-500)", "oklch(0.985 0 0)", "oklch(0.623 0.214 259.815)", 4.5),
    ("white / destructive/60 on card", W, "oklch(0.704 0.191 22.216) @ 0.6 over oklch(0.208 0.042 264.695)", 4.5),
    ("border 10% / card", "oklch(1 0 0 / 10%)", "oklch(0.208 0.042 264.695)", 3),
    ("input 15% / card", "oklch(1 0 0 / 15%)", "oklch(0.208 0.042 264.695)", 3),
]

CUR_DARK_THEME = [  # backend system theme "dark" (branding_theme_defaults.go:136-191)
    ("text #f1f5f9 / app bg #0d1117", "#f1f5f9", "#0d1117", 4.5),
    ("text #f1f5f9 / card #171e2c", "#f1f5f9", "#171e2c", 4.5),
    ("muted #94a3b8 / card #171e2c", "#94a3b8", "#171e2c", 4.5),
    ("muted #94a3b8 / accent #1f2a3a", "#94a3b8", "#1f2a3a", 4.5),
    ("white / primary #3b82f6", W, "#3b82f6", 4.5),
    ("white / primary hover #2563eb", W, "#2563eb", 4.5),
    ("primary #3b82f6 as link / card", "#3b82f6", "#171e2c", 4.5),
    ("border #1f2937 / card #171e2c", "#1f2937", "#171e2c", 3),
    ("input border #334155 / card #171e2c", "#334155", "#171e2c", 3),
    ("switch off #334155 / card", "#334155", "#171e2c", 3),
    ("text-emerald-600 (no dark variant) / card", "oklch(0.596 0.145 163.225)", "#171e2c", 4.5),
    ("text-amber-600 (no dark variant) / card", "oklch(0.666 0.179 58.318)", "#171e2c", 4.5),
    ("text-destructive (light value kept) / card", "oklch(0.577 0.245 27.325)", "#171e2c", 4.5),
    ("CSS --input #d1d8e2 kept in dark (console never remaps it) / card", "#d1d8e2", "#171e2c", 3),
]

# ---------------------------------------------------------------- PROPOSED
P = {}
P["light"] = {
    # Neutrals: the owner's values are kept wherever they pass; only failing or
    # off-family values move. Scale names are in DESIGN-SYSTEM.md.
    "background": "#f6f7f9",                        # n25  (kept)
    "card": "#ffffff",                              # n0   (kept)
    "popover": "#ffffff",
    "foreground": "#1f252e",                        # n900 (kept)
    "secondary": "#f0f2f5",                         # n50  (was #eef1f5, merged with muted)
    "secondary-foreground": "#2d3748",              # n800 (kept)
    "muted": "#f0f2f5",                             # n50  (kept)
    "muted-foreground": "oklch(0.505 0.03 258)",    # n600 (was #647084: fails on muted/accent)
    "accent": "#e9edf3",                            # n100 (kept)
    "accent-foreground": "#1f252e",
    "selected": "#e4eaf2",                          # n150 (kept, sidebar active)
    "border": "#dce1e8",                            # n200 (kept, decorative)
    "border-strong": "#cfd6e0",                     # n300 (kept, sidebar/divider)
    "input": "oklch(0.635 0.022 258)",              # n400 (was #d1d8e2 = 1.44:1)
    "icon": "#7b8797",                              # n500 (kept)
    "primary": "#2563eb",                           # brand-600 = logo
    "primary-hover": "#1d4ed8",                     # brand-700 (kept)
    "primary-active": "#1e40af",                    # brand-800 = logo 2nd colour
    "primary-foreground": "#ffffff",
    "primary-subtle": "oklch(0.965 0.015 262)",     # brand-50
    "primary-subtle-foreground": "oklch(0.45 0.17 264)",
    "ring": "#2563eb",
    "destructive": "oklch(0.545 0.19 27)",
    "destructive-hover": "oklch(0.48 0.17 27)",
    "destructive-foreground": "#ffffff",
    "destructive-subtle": "oklch(0.97 0.013 20)",
    "destructive-text": "oklch(0.51 0.18 27)",
    "success": "oklch(0.60 0.12 160)",
    "success-subtle": "oklch(0.965 0.02 160)",
    "success-text": "oklch(0.46 0.09 160)",
    "warning": "oklch(0.65 0.135 62)",
    "warning-subtle": "oklch(0.97 0.03 85)",
    "warning-text": "oklch(0.48 0.10 60)",
    "info": "#2563eb",
    "info-subtle": "oklch(0.965 0.015 262)",
    "info-text": "oklch(0.45 0.17 264)",
    "neutral-dot": "#7b8797",
    "chrome": "#0f172a",                            # top panel (kept)
    "chrome-foreground": "#ffffff",
    "chrome-muted": "#cbd5e1",
    "chrome-control": "rgba(255,255,255,0.05) over #0f172a",
}
P["dark"] = {
    "background": "#0d1117",                        # (kept from the 'dark' theme)
    "card": "oklch(0.215 0.016 258)",               # was #171e2c (bluer, chroma .029)
    "popover": "oklch(0.245 0.016 258)",
    "foreground": "oklch(0.955 0.006 255)",
    "secondary": "oklch(0.27 0.016 258)",
    "secondary-foreground": "oklch(0.93 0.006 255)",
    "muted": "oklch(0.265 0.016 258)",
    "muted-foreground": "oklch(0.72 0.022 257)",
    "accent": "oklch(0.29 0.017 258)",
    "accent-foreground": "oklch(0.955 0.006 255)",
    "selected": "oklch(0.31 0.03 262)",
    "border": "oklch(0.32 0.015 258)",
    "border-strong": "oklch(0.37 0.016 258)",
    "input": "oklch(0.53 0.02 258)",
    "icon": "oklch(0.66 0.02 257)",
    "primary": "oklch(0.72 0.13 262)",
    "primary-hover": "oklch(0.77 0.11 262)",
    "primary-active": "oklch(0.67 0.14 262)",
    "primary-foreground": "oklch(0.18 0.035 262)",
    "primary-subtle": "oklch(0.28 0.05 262)",
    "primary-subtle-foreground": "oklch(0.82 0.08 262)",
    "ring": "oklch(0.72 0.13 262)",
    "destructive": "oklch(0.70 0.15 25)",
    "destructive-hover": "oklch(0.75 0.13 25)",
    "destructive-foreground": "oklch(0.18 0.03 25)",
    "destructive-subtle": "oklch(0.28 0.06 25)",
    "destructive-text": "oklch(0.76 0.13 25)",
    "success": "oklch(0.70 0.12 160)",
    "success-subtle": "oklch(0.27 0.04 160)",
    "success-text": "oklch(0.78 0.11 160)",
    "warning": "oklch(0.80 0.13 80)",
    "warning-subtle": "oklch(0.28 0.04 75)",
    "warning-text": "oklch(0.83 0.12 80)",
    "info": "oklch(0.72 0.13 262)",
    "info-subtle": "oklch(0.28 0.05 262)",
    "info-text": "oklch(0.82 0.08 262)",
    "neutral-dot": "oklch(0.66 0.02 257)",
    "chrome": "oklch(0.19 0.014 258)",
    "chrome-foreground": "oklch(0.955 0.006 255)",
    "chrome-muted": "oklch(0.75 0.02 257)",
    "chrome-control": "rgba(255,255,255,0.05) over oklch(0.19 0.014 258)",
}

def proposed_pairs(t):
    p = P[t]
    return [
        ("foreground / background", p["foreground"], p["background"], 4.5),
        ("foreground / card", p["foreground"], p["card"], 4.5),
        ("foreground / popover", p["foreground"], p["popover"], 4.5),
        ("accent-foreground / accent (hover)", p["accent-foreground"], p["accent"], 4.5),
        ("foreground / selected (active nav)", p["foreground"], p["selected"], 4.5),
        ("muted-foreground / background", p["muted-foreground"], p["background"], 4.5),
        ("muted-foreground / card", p["muted-foreground"], p["card"], 4.5),
        ("muted-foreground / muted", p["muted-foreground"], p["muted"], 4.5),
        ("muted-foreground / accent", p["muted-foreground"], p["accent"], 4.5),
        ("muted-foreground / selected", p["muted-foreground"], p["selected"], 4.5),
        ("secondary-foreground / secondary", p["secondary-foreground"], p["secondary"], 4.5),
        ("primary-foreground / primary", p["primary-foreground"], p["primary"], 4.5),
        ("primary-foreground / primary-hover", p["primary-foreground"], p["primary-hover"], 4.5),
        ("primary-foreground / primary-active", p["primary-foreground"], p["primary-active"], 4.5),
        ("primary (link) / card", p["primary"], p["card"], 4.5),
        ("primary (link) / background", p["primary"], p["background"], 4.5),
        ("primary (active nav icon) / selected", p["primary"], p["selected"], 3),
        ("primary-subtle-fg / primary-subtle", p["primary-subtle-foreground"], p["primary-subtle"], 4.5),
        ("destructive-foreground / destructive", p["destructive-foreground"], p["destructive"], 4.5),
        ("destructive-foreground / destructive-hover", p["destructive-foreground"], p["destructive-hover"], 4.5),
        ("destructive-text / card", p["destructive-text"], p["card"], 4.5),
        ("destructive-text / background", p["destructive-text"], p["background"], 4.5),
        ("destructive-text / destructive-subtle", p["destructive-text"], p["destructive-subtle"], 4.5),
        ("success-text / card", p["success-text"], p["card"], 4.5),
        ("success-text / success-subtle", p["success-text"], p["success-subtle"], 4.5),
        ("warning-text / card", p["warning-text"], p["card"], 4.5),
        ("warning-text / warning-subtle", p["warning-text"], p["warning-subtle"], 4.5),
        ("info-text / info-subtle", p["info-text"], p["info-subtle"], 4.5),
        ("success dot / badge bg (background)", p["success"], p["background"], 3),
        ("warning dot / badge bg (background)", p["warning"], p["background"], 3),
        ("danger dot / badge bg (background)", p["destructive"], p["background"], 3),
        ("neutral dot / badge bg (background)", p["neutral-dot"], p["background"], 3),
        ("icon / background", p["icon"], p["background"], 3),
        ("input border / card", p["input"], p["card"], 3),
        ("input border / background", p["input"], p["background"], 3),
        ("switch off (= input) / card", p["input"], p["card"], 3),
        ("switch thumb (card) / switch off (input)", p["card"], p["input"], 3),
        ("ring / card", p["ring"], p["card"], 3),
        ("ring / background", p["ring"], p["background"], 3),
        ("ring / popover", p["ring"], p["popover"], 3),
        ("primary fill / card (checkbox, switch on)", p["primary"], p["card"], 3),
        ("chrome-foreground / chrome (top panel)", p["chrome-foreground"], p["chrome"], 4.5),
        ("chrome-muted / chrome-control", p["chrome-muted"], p["chrome-control"], 4.5),
        ("border / card (decorative, min 1.25 visible)", p["border"], p["card"], 1.25),
        ("border / background (decorative)", p["border"], p["background"], 1.15),
    ]

def identity_contrast_color(hexv):
    """Port of identity/src/utils/branding.ts contrastColor() — as written."""
    rgb, _ = parse(hexv)
    L = lum(rgb)
    white = 1.05 / (L + 0.05)
    dark = (L + 0.05) / 0.007
    return "#ffffff" if white >= dark else "#0f172a"

if __name__ == "__main__":
    fails = 0
    assert abs(ratio("#000000", "#ffffff") - 21) < 1e-9
    assert abs(ratio("#767676", "#ffffff") - 4.54) < 0.01
    print("# Current palette")
    report("Current, light (CSS :root + default branding theme)", CUR_LIGHT)
    report("Current, dark CSS (.dark)", CUR_DARK_CSS)
    report("Current, backend 'dark' branding theme", CUR_DARK_THEME)
    print("\n## Gamut check of current oklch() values")
    for v in ["oklch(0.546 0.245 262.881)", "oklch(0.577 0.245 27.325)", "oklch(0.623 0.214 259.815)", "oklch(0.704 0.191 22.216)"]:
        rgb, g = parse(v)
        print(f"- `{v}` in sRGB: {g}; renders as {hexof(v)}")
    print("\n## identity contrastColor() as written vs real ratios")
    for h in ["#2563eb", "#3b82f6", "#1d4ed8", "#dc2626", "#64748b"]:
        pick = identity_contrast_color(h)
        print(f"- {h}: picks {pick}; white {ratio('#ffffff', h):.2f}, #0f172a {ratio('#0f172a', h):.2f}")
    print("\n## Current neutrals in OKLCH (hue drift)")
    for h in ["#f6f7f9", "#f0f2f5", "#eef1f5", "#e9edf3", "#edf1f6", "#e4eaf2", "#dce1e8", "#d1d8e2", "#cfd6e0",
              "#7b8797", "#667085", "#647084", "#5b677a", "#475569", "#2d3748", "#1f252e", "#1f2937", "#111827", "#0f172a",
              "#0d1117", "#171e2c", "#94a3b8", "#cbd5e1", "#f8fafc", "#f9fafb"]:
        print(f"- {h} {okfmt(h)}")
    print("\n# Proposed palette")
    for t in ("light", "dark"):
        fails += report(f"Proposed, {t}", proposed_pairs(t))
    print("\n## Proposed values (OKLCH -> hex)")
    for t in ("light", "dark"):
        print(f"\n### {t}")
        for k, v in P[t].items():
            g = True if " over " in v or v.startswith("#") else parse(v)[1]
            print(f"- {k}: `{okfmt(v)}` `{hexof(v)}`{'' if g else ' OUT-OF-GAMUT'}")
    print(f"\nPROPOSED FAILS: {fails}")
    sys.exit(1 if fails else 0)
