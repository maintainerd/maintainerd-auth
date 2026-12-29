/**
 * A theme is what an organization CHANGED, and nothing else. maintainerd-ui has the
 * look; a saved theme goes over it. So a theme that changed nothing is `{}`, and
 * a new version of the package improves every part that nobody changed.
 *
 * It is stored in the metadata of a branding record:
 *
 *   { "mode": "light", "colors": { "primary": "#0f766e" },
 *     "components": { "primaryButton": { "borderRadius": "999px" } } }
 */
import { readableOn, relativeLuminance } from "@maintainerd/maintainerd-ui"
import {
  BADGE_TONES,
  COLOR_DEFAULTS,
  COMPONENTS,
  FOLLOWING,
  THEME_SETTINGS,
  type Default,
  type ThemeMode,
} from "./settings"

/** What an app saves. Keys it does not know, such as an app's own texts, are left alone. */
type SavedTheme = {
  mode?: ThemeMode
  colors?: Record<string, string>
  font?: { family?: string }
  effects?: Record<string, string>
  components?: Record<string, unknown>
}

/** Every setting by its id, with the value it has now. What an editor works with. */
type ThemeValues = Record<string, string>

/** What CSS paints for `color-mix(in srgb, a share, b)`, for #rrggbb colours. */
function mixColors(a: string, b: string, share: number): string {
  const channel = (hex: string, at: number) => Number.parseInt(hex.slice(at, at + 2), 16)
  return `#${[1, 3, 5].map((at) => Math.round(channel(a, at) * share + channel(b, at) * (1 - share)).toString(16).padStart(2, "0")).join("")}`
}

const ON_PRIMARY = ["#ffffff", "#091121"] as const
const PRIMARY = "colors.primary"
const byMode = (value: Default, mode: ThemeMode) => (typeof value === "string" ? value : value[mode === "dark" ? 1 : 0])
const same = (a: string | undefined, b: string | undefined) => a?.trim().toLowerCase() === b?.trim().toLowerCase()

/** #rgb and #rrggbb as #rrggbb, anything else as it is not a colour to mix. */
function sixDigits(value: string): string | undefined {
  if (relativeLuminance(value) === undefined) return undefined
  return value.length === 4 ? `#${[...value.slice(1)].map((digit) => digit + digit).join("")}` : value
}

/** The colours the stylesheet makes from the main colour (tokens/palette.css). */
function madeFromPrimary(name: string, primary: string, mode: ThemeMode): string | undefined {
  const hex = sixDigits(primary)
  const isDark = mode === "dark"
  if (name === "onPrimary") {
    if (same(primary, byMode(COLOR_DEFAULTS[PRIMARY], mode))) return byMode(ON_PRIMARY, mode)
    return hex ? readableOn(hex) : byMode(ON_PRIMARY, mode)
  }
  if (name === "primaryHover") return hex ? (isDark ? mixColors(hex, "#ffffff", 0.83) : mixColors(hex, "#000000", 0.84)) : primary
  if (name === "tint") return hex ? (isDark ? mixColors(hex, "#101620", 0.15) : mixColors(hex, "#ffffff", 0.11)) : primary
  if (name === "tintText") return hex ? (isDark ? mixColors(hex, "#ffffff", 0.64) : mixColors(hex, "#0f172a", 0.62)) : primary
  return undefined
}

/** What every setting would be with these main colours and nothing else changed. */
function themeDefaults(values: ThemeValues, mode: ThemeMode): ThemeValues {
  const out: ThemeValues = {}
  for (const [id, value] of Object.entries(COLOR_DEFAULTS)) out[id] = values[id]?.trim() || byMode(value, mode)
  const resolve = (value: Default): string => {
    if (typeof value !== "string") return byMode(value, mode)
    if (value in out) return out[value]
    return madeFromPrimary(value, out[PRIMARY], mode) ?? value
  }
  // One that follows another one that follows stands after it (theme.test.ts).
  for (const [id, value] of Object.entries(FOLLOWING)) out[id] = resolve(value)
  return out
}

function readPath(source: unknown, id: string): string | undefined {
  let current: unknown = source
  for (const key of id.split(".")) {
    if (!current || typeof current !== "object" || !Object.hasOwn(current, key)) return undefined
    current = (current as Record<string, unknown>)[key]
  }
  return typeof current === "string" && current.trim() ? current.trim() : undefined
}

/** Light or dark: what the theme says, else dark when its page colour is dark. */
function themeMode(saved: SavedTheme | null | undefined): ThemeMode {
  if (saved?.mode === "light" || saved?.mode === "dark") return saved.mode
  return (relativeLuminance(saved?.colors?.appBackground ?? "") ?? 1) < 0.2 ? "dark" : "light"
}

/** Only the values the saved theme has. */
function storedValues(saved: SavedTheme | null | undefined): ThemeValues {
  const out: ThemeValues = {}
  for (const { id } of THEME_SETTINGS) {
    const value = readPath(saved, id)
    if (value !== undefined) out[id] = value
  }
  return out
}

/** Every setting with its value: the saved one, else the default. */
function themeValues(saved: SavedTheme | null | undefined): ThemeValues {
  const stored = storedValues(saved)
  return { ...themeDefaults(stored, themeMode(saved)), ...stored }
}

/** The settings that differ from the look they would have by default. */
function changedSettings(values: ThemeValues, mode: ThemeMode): string[] {
  const defaults = themeDefaults(values, mode)
  return THEME_SETTINGS.map((setting) => setting.id).filter((id) => {
    if (!values[id]?.trim()) return false
    return !same(values[id], id in COLOR_DEFAULTS ? byMode(COLOR_DEFAULTS[id], mode) : defaults[id])
  })
}

/** Everything that still had its default gets the default after a change. */
function follow(values: ThemeValues, next: ThemeValues, mode: ThemeMode, nextMode: ThemeMode, keep?: string): ThemeValues {
  const changed = new Set(changedSettings(values, mode))
  const kept: ThemeValues = {}
  for (const id of Object.keys(next)) if (changed.has(id) || id === keep) kept[id] = next[id]
  return { ...next, ...themeDefaults(kept, nextMode), ...kept }
}

/**
 * Change one setting. What follows it, such as the buttons that follow the main
 * colour, moves along unless it was changed itself. An empty value goes back to
 * the default.
 */
function setThemeValue(values: ThemeValues, mode: ThemeMode, id: string, value: string): ThemeValues {
  if (value.trim()) return follow(values, { ...values, [id]: value }, mode, mode, id)
  const without = { ...values }
  delete without[id]
  return follow(values, without, mode, mode)
}

/** Start from the light or the dark look; what was changed stays. */
function setThemeMode(values: ThemeValues, from: ThemeMode, to: ThemeMode): ThemeValues {
  return follow(values, values, from, to)
}

/** What to save: the mode, and only the settings that were changed. */
function toSavedTheme(values: ThemeValues, mode: ThemeMode): SavedTheme {
  const out: Record<string, unknown> = { mode }
  for (const id of changedSettings(values, mode)) {
    const path = id.split(".")
    let current = out
    for (const key of path.slice(0, -1)) current = (current[key] ??= {}) as Record<string, unknown>
    current[path[path.length - 1]] = values[id].trim()
  }
  return out as SavedTheme
}

const COLOR = /^(#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})|(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix|linear-gradient|radial-gradient)\([^;{}<>]+\)|[a-z]+)$/i

/** Whether a colour can be shown. A browser drops any other value without a word. */
const isThemeColor = (value: string) => value.trim() === "" || COLOR.test(value.trim())

/** A saved value is data from a person: nothing that ends the declaration or loads a file. */
const isSafe = (value: string) => value.length <= 240 && !/[;{}]|url\s*\(|image-set\s*\(|@import/i.test(value)

const SIZES: Record<string, readonly [height: string, paddingX: string, fontSize: string]> = {
  sm: ["2.25rem", "0.75rem", "0.75rem"],
  md: ["2.5rem", "0.875rem", "0.875rem"],
  lg: ["2.75rem", "1rem", "0.9375rem"],
}
const SWITCH_SIZES: Record<string, readonly [height: string, width: string, thumb: string]> = {
  sm: ["1rem", "1.75rem", "0.8125rem"],
  md: ["1.15rem", "2rem", "1rem"],
  lg: ["1.35rem", "2.375rem", "1.125rem"],
}
const BADGE_SIZES: Record<string, readonly [paddingX: string, fontSize: string, dot: string]> = {
  sm: ["0.5rem", "0.75rem", "0.375rem"],
  md: ["0.625rem", "0.8125rem", "0.4375rem"],
  lg: ["0.75rem", "0.875rem", "0.5rem"],
}
const FIELD_VARIABLES: Record<string, string> = {
  background: "bg",
  hoverColor: "hover",
  borderColor: "border",
  borderThickness: "border-width",
  borderRadius: "radius",
  textColor: "text",
  uncheckedBackground: "unchecked-bg",
  thumbColor: "thumb-bg",
  dotColor: "dot",
}
const COLOR_VARIABLES: Record<string, readonly string[]> = {
  primary: ["--primary"],
  secondary: ["--secondary"],
  accent: ["--accent", "--muted", "--sidebar-accent"],
  appBackground: ["--background", "--sidebar"],
  cardBackground: ["--card", "--popover"],
  textPrimary: ["--foreground", "--card-foreground", "--popover-foreground", "--secondary-foreground", "--accent-foreground", "--sidebar-foreground", "--sidebar-accent-foreground"],
  textMuted: ["--muted-foreground"],
  border: ["--border", "--sidebar-border"],
  topPanelBackground: ["--md-top-panel-bg"],
  topPanelBorder: ["--md-top-panel-border"],
  topPanelText: ["--md-top-panel-text"],
  sidePanelBackground: ["--sidebar", "--md-side-panel-bg"],
  sidePanelBorder: ["--md-side-panel-border"],
  sidePanelSectionText: ["--md-side-panel-section-text"],
  sidePanelItemIcon: ["--md-side-panel-item-icon"],
  sidePanelItemIconHover: ["--md-side-panel-item-icon-hover"],
  sidePanelItemActiveIcon: ["--md-side-panel-item-active-icon"],
  sidePanelItemHoverText: ["--md-side-panel-item-hover-text"],
  sidePanelChevron: ["--md-side-panel-chevron"],
  authPageBackground: ["--md-auth-page-bg"],
  authFormPanelBackground: ["--md-auth-form-bg"],
  authFormPanelBorder: ["--md-auth-form-border"],
  authFormPanelText: ["--md-auth-form-text"],
}

/** The variables a saved theme sets: only those of the parts it changed. */
function themeVariables(saved: SavedTheme | null | undefined): Record<string, string> {
  const stored = storedValues(saved)
  const out: Record<string, string> = {}
  const set = (name: string, value: string | undefined) => {
    if (value && isSafe(value)) out[name] = value
  }

  for (const [name, variables] of Object.entries(COLOR_VARIABLES)) {
    const value = stored[`colors.${name}`]
    if (value && isThemeColor(value)) variables.forEach((variable) => set(variable, value))
  }
  if (out["--primary"]) {
    const text = madeFromPrimary("onPrimary", stored[PRIMARY], themeMode(saved))
    set("--primary-foreground", text)
    set("--sidebar-primary-foreground", text)
  }
  set("--md-font-family", stored["font.family"])
  set("--md-auth-form-shadow", stored["effects.authFormPanelShadow"])

  const part = (path: string, prefix: string, field: string, value: string | undefined) => {
    if (field in FIELD_VARIABLES && (!/color|background/i.test(field) || isThemeColor(value ?? ""))) set(`${prefix}-${FIELD_VARIABLES[field]}`, value)
    if (field !== "size" || !value) return
    const isBadge = path.startsWith("badges.")
    const names = isBadge ? ["padding-x", "font-size", "dot-size"] : ["height", "padding-x", "font-size"]
    ;(isBadge ? BADGE_SIZES : SIZES)[value]?.forEach((size, i) => set(`${prefix}-${names[i]}`, size))
    if (path === "switch") SWITCH_SIZES[value]?.forEach((size, i) => set(`--md-switch-${["height", "width", "thumb-size"][i]}`, size))
  }
  for (const [id, value] of Object.entries(stored)) {
    const match = id.match(/^components\.(badges\.[^.]+|[^.]+)\.([^.]+)$/)
    if (!match) continue
    const [, path, field] = match
    if (path.startsWith("badges.")) {
      BADGE_TONES[path.slice("badges.".length)].statuses.forEach((status) => part(path, `--md-status-${status}`, field, value))
      continue
    }
    part(path, COMPONENTS[path].variable, field, value)
    // The icon of a list card has no setting of its own, and inputs share one edge.
    if (path === "iconContainer") part(path, "--md-listing-icon", field, value)
    if (path === "input" && field === "borderColor") set("--input", value)
    if (path === "destructiveButton" && field === "background") set("--destructive", value)
  }
  return out
}

const applied = new WeakMap<HTMLElement, string[]>()

/**
 * Put a saved theme over the look of the page. It takes away what the call before
 * set, so `applyTheme(null)` goes back to the package's own look, and
 * `applyTheme(next)` changes from one theme to the next.
 */
function applyTheme(saved: SavedTheme | null | undefined, root: HTMLElement = document.documentElement): void {
  for (const name of applied.get(root) ?? []) root.style.removeProperty(name)
  const variables = themeVariables(saved)
  for (const [name, value] of Object.entries(variables)) root.style.setProperty(name, value)
  applied.set(root, Object.keys(variables))
  const mode = themeMode(saved)
  root.classList.toggle("dark", mode === "dark")
  root.style.setProperty("color-scheme", mode)
}

/** The parts of a theme's metadata that are its look; the rest are the names and texts of the sign-in page. */
const THEME_KEYS = ["mode", "colors", "font", "effects", "components"] as const

/** The first themes kept their colours flat, under these keys. */
const FLAT_COLORS: Record<string, string> = {
  "color.primary": "primary",
  "color.background": "appBackground",
  "color.card": "cardBackground",
  "color.text": "textPrimary",
  "color.muted": "textMuted",
  "color.border": "border",
}

type Metadata = Record<string, unknown>

function parse(metadata: unknown): Metadata {
  try {
    const value: unknown = typeof metadata === "string" ? JSON.parse(metadata) : metadata
    return value && typeof value === "object" && !Array.isArray(value) ? (value as Metadata) : {}
  } catch {
    return {}
  }
}

/** What an organization changed about the look (UIX-387). The package has everything else. */
export function savedThemeFromMetadata(metadata: unknown): SavedTheme {
  const source = parse(metadata)
  const theme = Object.fromEntries(THEME_KEYS.filter((key) => key in source).map((key) => [key, source[key]])) as SavedTheme
  const flat = Object.entries(FLAT_COLORS).flatMap(([key, name]) => (typeof source[key] === "string" ? [[name, source[key]]] : []))
  return flat.length > 0 ? { ...theme, colors: { ...Object.fromEntries(flat), ...theme.colors } } : theme
}

/** The metadata without its look, to put a new one beside. */
export function withoutTheme(metadata: unknown): Metadata {
  const isTheme = new Set<string>([...THEME_KEYS, ...Object.keys(FLAT_COLORS), "font.family"])
  return Object.fromEntries(Object.entries(parse(metadata)).filter(([key]) => !isTheme.has(key)))
}

export { applyTheme, changedSettings, isThemeColor, mixColors, setThemeMode, setThemeValue, themeDefaults, themeMode, themeValues, themeVariables, toSavedTheme }
export type { SavedTheme, ThemeValues }
