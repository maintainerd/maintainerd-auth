// shortcut: @maintainerd/maintainerd-ui 0.1.0 ships this file but does not export it; import it from the package once a release exports it (UIX-210).
/**
 * WCAG 2.x contrast helpers for runtime branding: a tenant picks a fill colour,
 * and the text drawn on it must stay readable (UIX-204).
 */

const HEX = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i

/** Relative luminance of a `#rgb` or `#rrggbb` colour, or undefined for anything else. */
export function relativeLuminance(color: string): number | undefined {
  if (!HEX.test(color)) return undefined
  const hex = color.length === 4 ? [...color.slice(1)].map((d) => d + d).join("") : color.slice(1)
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = Number.parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

/** WCAG contrast ratio between two hex colours (1 to 21), or undefined if either is not hex. */
export function contrastRatio(a: string, b: string): number | undefined {
  const la = relativeLuminance(a)
  const lb = relativeLuminance(b)
  if (la === undefined || lb === undefined) return undefined
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** The candidate with the highest contrast on `background` (white or the navy ink by default). */
export function readableOn(background: string, candidates: readonly string[] = ["#ffffff", "#0f172a"]): string {
  let best = candidates[0]
  let bestRatio = -1
  for (const candidate of candidates) {
    const ratio = contrastRatio(candidate, background) ?? -1
    if (ratio > bestRatio) {
      best = candidate
      bestRatio = ratio
    }
  }
  return best
}
