/**
 * Branding theme tokens - a fixed, system-defined set of theme variables.
 * Keys are not user-editable; only their values are. The shape mirrors backend
 * branding metadata and stays additive so older themes fall back to defaults.
 */
import type { ParseKeys } from "i18next"
import i18n from "@/i18n"
import type brandingCatalog from "@/i18n/locales/en/branding.json"
import systemThemeDefaults from "./systemThemeDefaults.json"

export type ThemeTokenKind = "color" | "text" | "select" | "heading"

export type ThemeToken = {
  section: string
  path: string[]
  /** The label, or with `componentKey` a field label such as "{component} background". */
  labelKey: ParseKeys
  componentKey?: ParseKeys
  kind: ThemeTokenKind
  options?: string[]
  group?: string
}

export type ThemeSection = {
  id: string
  titleKey: ParseKeys
  descriptionKey: ParseKeys
  tokens: ThemeToken[]
}

type TokenComponent = keyof typeof brandingCatalog.themes.tokenComponents

const sizeOptions = ["sm", "md", "lg"]

const componentFields = [
  ["background", "color"],
  ["hoverColor", "color"],
  ["borderColor", "color"],
  ["borderThickness", "text"],
  ["borderRadius", "text"],
  ["textColor", "color"],
  ["size", "select"],
] as const

const statusFields = [
  ["background", "color"],
  ["hoverColor", "color"],
  ["borderColor", "color"],
  ["borderThickness", "text"],
  ["borderRadius", "text"],
  ["textColor", "color"],
  ["dotColor", "color"],
  ["size", "select"],
] as const

const alertFields = [
  ["background", "color"],
  ["borderColor", "color"],
  ["borderThickness", "text"],
  ["borderRadius", "text"],
  ["textColor", "color"],
] as const

const switchFields = [
  ["background", "color"],
  ["hoverColor", "color"],
  ["borderColor", "color"],
  ["borderThickness", "text"],
  ["borderRadius", "text"],
  ["textColor", "color"],
  ["size", "select"],
  ["uncheckedBackground", "color"],
  ["thumbColor", "color"],
] as const

const componentTokens = (
  section: string,
  component: TokenComponent,
): ThemeToken[] =>
  componentFields.map(([key, kind]) => ({
    section,
    path: ["components", component, key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: `branding.themes.tokenComponents.${component}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
  }))

const badgeTokens = (group: string): ThemeToken[] =>
  statusFields.map(([key, kind]) => ({
    section: "badges",
    path: ["components", "badges", group, key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: `branding.themes.tokenComponents.${BADGE_COMPONENTS[group]}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group,
  }))

/** Component tokens for one button type, tagged with its sub-group so the
 *  merged Buttons section can render each button's preview and rows together. */
const buttonTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("buttons", component).map((t) => ({ ...t, group: component }))

const topPanelComponentTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("top-panel", component).map((t) => ({ ...t, group: component }))

const sidePanelComponentTokens = (component: TokenComponent, group: string): ThemeToken[] =>
  componentTokens("side-panel", component).map((t) => ({ ...t, group }))

/** Square or round icon wells used beside resources in listings, detail
 *  headers, empty states, and setup blocks. */
const iconContainerTokens = (): ThemeToken[] =>
  componentTokens("icon-containers", "iconContainer")

/** Component tokens for the base card, tagged with its sub-group so the merged
 *  Card section can render the card and listing-card previews and rows together. */
const cardTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("card", component).map((t) => ({ ...t, group: "card" }))

/** Component tokens for a listing surface, tagged with the listing-card
 *  sub-group inside the merged Card section. */
const listingCardTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("card", component).map((t) => ({ ...t, group: "listing-card" }))

/** Component tokens for a sub-container inside a listing card (metadata rows,
 *  nested surfaces, key/value pairs), tagged with the sub-container sub-group.
 *  Every sub-container type shares this one config. */
const subContainerTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("card", component).map((t) => ({ ...t, group: "sub-container" }))

/** Component tokens for a clickable option row (quick actions, shortcuts,
 *  navigation rows), tagged with the option-card sub-group. */
const optionCardTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("card", component).map((t) => ({ ...t, group: "option-card" }))

/** Alert banner tokens tagged with the alert sub-group inside the merged Card
 *  section. */
const alertTokens = (): ThemeToken[] =>
  alertFields.map(([key, kind]) => ({
    section: "card",
    path: ["components", "alert", key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: "branding.themes.tokenComponents.alert",
    kind,
    group: "alert",
  }))

/** Input/select component tokens tagged with the inputs sub-group inside the
 *  merged Inputs and selects section. */
const inputTokens = (component: TokenComponent): ThemeToken[] =>
  componentTokens("inputs", component).map((t) => ({ ...t, group: "inputs" }))

/** Textarea tokens tagged with the textarea sub-group inside the merged Inputs
 *  and selects section, so textareas keep their own radius instead of sharing
 *  the single-line input radius. */
const textareaTokens = (): ThemeToken[] =>
  componentFields.map(([key, kind]) => ({
    section: "inputs",
    path: ["components", "textarea", key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: "branding.themes.tokenComponents.textarea",
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "textarea",
  }))

/** Switch tokens tagged with the switch sub-group inside the merged Inputs and
 *  selects section. */
const switchTokens = (): ThemeToken[] =>
  switchFields.map(([key, kind]) => ({
    section: "inputs",
    path: ["components", "switch", key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: "branding.themes.tokenComponents.switch",
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "switch",
  }))

/** Tokens for the bordered box that wraps a switch field (allow registration,
 *  token federation, JIT provisioning), tagged with the switch-sub-container
 *  sub-group inside the merged Inputs and selects section. */
const switchSubContainerTokens = (): ThemeToken[] =>
  componentFields.map(([key, kind]) => ({
    section: "inputs",
    path: ["components", "switchSubContainer", key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: "branding.themes.tokenComponents.switchSubContainer",
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "switch-sub-container",
  }))

/** Tokens for the bordered box that wraps a checkbox option list (roles,
 *  permissions pickers), tagged with the checkbox-sub-container sub-group
 *  inside the merged Inputs and selects section. */
const checkboxSubContainerTokens = (): ThemeToken[] =>
  componentFields.map(([key, kind]) => ({
    section: "inputs",
    path: ["components", "checkboxSubContainer", key],
    labelKey: `branding.themes.tokenFields.${key}`,
    componentKey: "branding.themes.tokenComponents.checkboxSubContainer",
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "checkbox-sub-container",
  }))

/** The component whose name labels each badge tone group's tokens. */
const BADGE_COMPONENTS: Record<string, TokenComponent> = {
  positive: "positiveBadges",
  "in-progress": "inProgressBadges",
  neutral: "neutralBadges",
  negative: "negativeBadges",
}

export const STATUS_BADGE_TYPES = [
  "active",
  "enabled",
  "verified",
  "accepted",
  "allow",
  "pending",
  "draft",
  "configuring",
  "maintenance",
  "inactive",
  "disabled",
  "archived",
  "expired",
  "deny",
  "suspended",
  "blocked",
  "revoked",
  "quarantined",
  "deprecated",
] as const

/** Semantic sub-groups for the Badges section, mirroring how buttons are
 *  grouped. Each group renders its own preview and token rows. */
export const BADGE_GROUP_MEMBERS: Record<string, readonly (typeof STATUS_BADGE_TYPES)[number][]> = {
  positive: ["active", "enabled", "verified", "accepted", "allow"],
  "in-progress": ["pending", "draft", "configuring", "maintenance"],
  neutral: ["inactive", "disabled", "archived", "expired"],
  negative: ["deny", "suspended", "blocked", "revoked", "quarantined", "deprecated"],
}

export const THEME_SECTIONS: ThemeSection[] = [
  {
    id: "app-foundation",
    titleKey: "branding.themes.sections.appFoundation.title",
    descriptionKey: "branding.themes.sections.appFoundation.description",
    tokens: [
      { section: "app-foundation", path: ["colors", "primary"], labelKey: "branding.themes.tokenLabels.colors.primary", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "secondary"], labelKey: "branding.themes.tokenLabels.colors.secondary", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "accent"], labelKey: "branding.themes.tokenLabels.colors.accent", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "appBackground"], labelKey: "branding.themes.tokenLabels.colors.appBackground", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "textPrimary"], labelKey: "branding.themes.tokenLabels.colors.textPrimary", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "textMuted"], labelKey: "branding.themes.tokenLabels.colors.textMuted", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "border"], labelKey: "branding.themes.tokenLabels.colors.border", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["font", "family"], labelKey: "branding.themes.tokenLabels.font.family", kind: "text" },
    ],
  },
  {
    id: "login-template",
    titleKey: "branding.themes.sections.loginTemplate.title",
    descriptionKey: "branding.themes.sections.loginTemplate.description",
    tokens: [
      { section: "login-template", path: ["colors", "authPageBackground"], labelKey: "branding.themes.tokenLabels.colors.authPageBackground", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelBackground"], labelKey: "branding.themes.tokenLabels.colors.authFormPanelBackground", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelBorder"], labelKey: "branding.themes.tokenLabels.colors.authFormPanelBorder", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelText"], labelKey: "branding.themes.tokenLabels.colors.authFormPanelText", kind:  "color", group: "colors" },
      { section: "login-template", path: ["effects", "authFormPanelShadow"], labelKey: "branding.themes.tokenLabels.effects.authFormPanelShadow", kind: "text" },
      { section: "login-template", path: ["colors", "authVisualPanelBackground"], labelKey: "branding.themes.tokenLabels.colors.authVisualPanelBackground", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authVisualPanelText"], labelKey: "branding.themes.tokenLabels.colors.authVisualPanelText", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authVisualPanelOverlay"], labelKey: "branding.themes.tokenLabels.colors.authVisualPanelOverlay", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authDecorativeLight"], labelKey: "branding.themes.tokenLabels.colors.authDecorativeLight", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authDecorativeDark"], labelKey: "branding.themes.tokenLabels.colors.authDecorativeDark", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authProgressPanelBackground"], labelKey: "branding.themes.tokenLabels.colors.authProgressPanelBackground", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authSecurityPanelBackground"], labelKey: "branding.themes.tokenLabels.colors.authSecurityPanelBackground", kind:  "color", group: "colors" },
    ],
  },
  {
    id: "top-panel",
    titleKey: "branding.themes.sections.topPanel.title",
    descriptionKey: "branding.themes.sections.topPanel.description",
    tokens: [
      { section: "top-panel", path: ["colors", "topPanelBackground"], labelKey: "branding.themes.tokenLabels.colors.topPanelBackground", kind: "color", group: "colors" },
      { section: "top-panel", path: ["colors", "topPanelBorder"], labelKey: "branding.themes.tokenLabels.colors.topPanelBorder", kind: "color", group: "colors" },
      { section: "top-panel", path: ["colors", "topPanelText"], labelKey: "branding.themes.tokenLabels.colors.topPanelText", kind: "color", group: "colors" },
      ...topPanelComponentTokens("topPanelControl"),
      ...topPanelComponentTokens("topPanelDropdownTrigger"),
      ...topPanelComponentTokens("topPanelSearchTrigger"),
      ...topPanelComponentTokens("topPanelProfileTrigger"),
      ...topPanelComponentTokens("topPanelCreateButton"),
    ],
  },
  {
    id: "side-panel",
    titleKey: "branding.themes.sections.sidePanel.title",
    descriptionKey: "branding.themes.sections.sidePanel.description",
    tokens: [
      { section: "side-panel", path: ["colors", "sidePanelBackground"], labelKey: "branding.themes.tokenLabels.colors.sidePanelBackground", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelBorder"], labelKey: "branding.themes.tokenLabels.colors.sidePanelBorder", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelSectionText"], labelKey: "branding.themes.tokenLabels.colors.sidePanelSectionText", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemIcon"], labelKey: "branding.themes.tokenLabels.colors.sidePanelItemIcon", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemIconHover"], labelKey: "branding.themes.tokenLabels.colors.sidePanelItemIconHover", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemActiveIcon"], labelKey: "branding.themes.tokenLabels.colors.sidePanelItemActiveIcon", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemHoverText"], labelKey: "branding.themes.tokenLabels.colors.sidePanelItemHoverText", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelChevron"], labelKey: "branding.themes.tokenLabels.colors.sidePanelChevron", kind:  "color", group: "colors" },
      ...sidePanelComponentTokens("sidePanelSectionLabel", "sidePanelSectionLabel"),
      ...sidePanelComponentTokens("sidePanelItem", "parent-item"),
      ...sidePanelComponentTokens("sidePanelItemActive", "parent-item"),
      ...sidePanelComponentTokens("sidePanelSubItem", "sub-item"),
      ...sidePanelComponentTokens("sidePanelSubItemActive", "sub-item"),
    ],
  },
  {
    id: "buttons",
    titleKey: "branding.themes.sections.buttons.title",
    descriptionKey: "branding.themes.sections.buttons.description",
    tokens: [
      ...buttonTokens("primaryButton"),
      ...buttonTokens("secondaryButton"),
      ...buttonTokens("outlineButton"),
      ...buttonTokens("destructiveButton"),
      ...buttonTokens("ghostButton"),
    ],
  },
  {
    id: "card",
    titleKey: "branding.themes.sections.card.title",
    descriptionKey: "branding.themes.sections.card.description",
    tokens: [
      { section: "card", path: ["colors", "cardBackground"], labelKey: "branding.themes.tokenLabels.colors.cardBackground", kind: "color", group: "card" },
      ...cardTokens("card"),
      ...listingCardTokens("listingItem"),
      ...subContainerTokens("listingSubContainer"),
      ...optionCardTokens("optionCard"),
      ...alertTokens(),
    ],
  },
  {
    id: "icon-containers",
    titleKey: "branding.themes.sections.iconContainers.title",
    descriptionKey: "branding.themes.sections.iconContainers.description",
    tokens: iconContainerTokens(),
  },
  {
    id: "table",
    titleKey: "branding.themes.sections.table.title",
    descriptionKey: "branding.themes.sections.table.description",
    tokens: [
      ...componentTokens("table", "tableContainer"),
      ...componentTokens("table", "tableHeader"),
      ...componentTokens("table", "tableRow"),
      ...componentTokens("table", "tableCell"),
    ],
  },
  {
    id: "inputs",
    titleKey: "branding.themes.sections.inputs.title",
    descriptionKey: "branding.themes.sections.inputs.description",
    tokens: [
      ...inputTokens("input"),
      ...textareaTokens(),
      ...inputTokens("datePicker"),
      ...switchTokens(),
      ...switchSubContainerTokens(),
      ...checkboxSubContainerTokens(),
    ],
  },
  {
    id: "badges",
    titleKey: "branding.themes.sections.badges.title",
    descriptionKey: "branding.themes.sections.badges.description",
    tokens: Object.keys(BADGE_GROUP_MEMBERS).flatMap((group) => badgeTokens(group)),
  },
]

export const THEME_TOKENS: ThemeToken[] = THEME_SECTIONS.flatMap((section) => section.tokens)

/** Flattens nested metadata into dotted token ids ("components.card.background"). */
function flattenTokens(value: unknown, prefix: string, out: Record<string, string>) {
  if (typeof value === "string") {
    out[prefix] = value
  } else if (value && typeof value === "object" && !Array.isArray(value)) {
    for (const [key, child] of Object.entries(value)) flattenTokens(child, `${prefix}.${key}`, out)
  }
}

// The editor's "reset to default" values ARE the seeded default system theme:
// systemThemeDefaults.json is generated from the Go defaults
// (internal/branding/branding_theme_defaults.go), which are the only palette
// definition (UIX-211). A Go test fails when the JSON falls behind.
export const DEFAULT_TOKENS: Record<string, string> = {}
for (const section of ["colors", "font", "effects", "components"]) {
  flattenTokens((systemThemeDefaults.default as Record<string, unknown>)[section], section, DEFAULT_TOKENS)
}

export const tokenId = (t: ThemeToken) => t.path.join(".")

/** The token's display label in the current language. */
export function tokenLabel(token: ThemeToken): string {
  return token.componentKey
    ? i18n.t(token.labelKey, { component: i18n.t(token.componentKey) })
    : i18n.t(token.labelKey)
}

export const isHex = (value: string) => /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(value)

const CSS_COLOR = /^(#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})|(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix)\([^;{}<>()]+\)|[a-z]+)$/i

/** Whether a colour setting can be shown; empty means "use the fallback". A browser drops any other value without a word. */
export const isCssColor = (value: string | undefined) => !value?.trim() || CSS_COLOR.test(value.trim())

/** The colour settings that hold something else. */
export const invalidColorTokens = (tokens: Record<string, string>) =>
  THEME_TOKENS.filter((token) => token.kind === "color" && !isCssColor(tokens[tokenId(token)]))

/** A hex colour, 15 % darker: what a hover state needs next to it. */
function darker(hex: string): string {
  const value = hexToColorInputValue(hex)
  return "#" + [1, 3, 5].map((at) => Math.round(Number.parseInt(value.slice(at, at + 2), 16) * 0.85).toString(16).padStart(2, "0")).join("")
}

const PRIMARY = "colors.primary"

/**
 * Setting the primary colour also sets every setting that repeated it when the
 * form was opened (the primary button, switches, the active menu icon), and
 * their hover colours. Each is stored on its own, so without this a new primary
 * colour left the sign-in button in the old one. So do settings that still hold
 * the default primary. One that was given its own colour stays.
 */
export function withPrimaryColor(
  tokens: Record<string, string>,
  opened: Record<string, string>,
  value: string,
): Record<string, string> {
  const next: Record<string, string> = { ...tokens, [PRIMARY]: value }
  const same = (a?: string, b?: string) => a?.toLowerCase() === b?.toLowerCase()
  for (const token of THEME_TOKENS) {
    const id = tokenId(token)
    if (id === PRIMARY || token.kind !== "color") continue
    const untouched = same(opened[id], DEFAULT_TOKENS[id]) && same(DEFAULT_TOKENS[id], DEFAULT_TOKENS[PRIMARY])
    if (!same(opened[id], opened[PRIMARY]) && !untouched) continue
    if (!same(tokens[id], tokens[PRIMARY]) && !same(tokens[id], opened[id])) continue
    next[id] = value
    const hover = id.replace(/\.background$/, ".hoverColor")
    if (hover !== id && isHex(value) && opened[hover]) next[hover] = darker(value)
  }
  return next
}

export function hexToColorInputValue(value: string | undefined): string {
  if (!value || !isHex(value)) return "#000000"
  const normalized = value.toLowerCase()
  if (normalized.length === 4 || normalized.length === 5) {
    const [r, g, b] = normalized.slice(1)
    return `#${r}${r}${g}${g}${b}${b}`
  }
  return normalized.slice(0, 7)
}

export function hexToRgba(value: string | undefined, alphaMultiplier = 1, fallback = "37,99,235"): string {
  if (!value || !isHex(value)) return `rgba(${fallback},${alphaMultiplier})`
  const normalized = value.toLowerCase()
  const raw = normalized.slice(1)
  const channels = raw.length === 3 || raw.length === 4
    ? raw.split("").map((part) => `${part}${part}`)  // nosemgrep
    : raw.match(/.{2}/g) ?? []
  const [rRaw, gRaw, bRaw, aRaw] = channels
  const r = Number.parseInt(rRaw, 16)
  const g = Number.parseInt(gRaw, 16)
  const b = Number.parseInt(bRaw, 16)
  const baseAlpha = aRaw ? Number.parseInt(aRaw, 16) / 255 : 1
  const alpha = Math.max(0, Math.min(1, baseAlpha * alphaMultiplier))
  return `rgba(${r},${g},${b},${Number(alpha.toFixed(4))})`
}

export function valueAtPath(obj: unknown, path: string[]): unknown {
  let current = obj
  for (const part of path) {
    if (!current || typeof current !== "object") return undefined
    current = (current as Record<string, unknown>)[part]  // nosemgrep
  }
  return current
}

function setValueAtPath(obj: Record<string, unknown>, path: string[], value: string) {
  let current = obj
  path.forEach((part, index) => {
    // Guard against prototype-pollution keys before any assignment.
    if (part === "__proto__" || part === "constructor" || part === "prototype") return
    if (index === path.length - 1) {
      current[part] = value
      return
    }
    if (!current[part] || typeof current[part] !== "object") {
      current[part] = {}
    }
    current = current[part] as Record<string, unknown> // nosemgrep: prototype-pollution-loop -- keys guarded above
  })
}

function hexLuminance(value: string | undefined): number | null {
  if (!value || !isHex(value)) return null
  const normalized = hexToColorInputValue(value)
  const r = Number.parseInt(normalized.slice(1, 3), 16) / 255
  const g = Number.parseInt(normalized.slice(3, 5), 16) / 255
  const b = Number.parseInt(normalized.slice(5, 7), 16) / 255
  const linear = [r, g, b].map((channel) =>
    channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
  )
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2]
}

function isDarkHex(value: string | undefined): boolean {
  const luminance = hexLuminance(value)
  return luminance !== null && luminance < 0.18
}

/** Flatten a branding's metadata into the fixed token map, with defaults filled in. */
export function tokensFromMetadata(
  metadata: Record<string, unknown> | null | undefined,
): Record<string, string> {
  const out: Record<string, string> = { ...DEFAULT_TOKENS }
  if (!metadata) return out

  for (const t of THEME_TOKENS) {
    const value = valueAtPath(metadata, t.path)
    if (typeof value === "string" && value) out[tokenId(t)] = value
  }

  const legacyColorMap: Record<string, string> = {
    "color.primary": "colors.primary",
    "color.background": "colors.appBackground",
    "color.card": "colors.cardBackground",
    "color.text": "colors.textPrimary",
    "color.muted": "colors.textMuted",
    "color.border": "colors.border",
  }
  for (const [legacyKey, modernKey] of Object.entries(legacyColorMap)) {
    if (out[modernKey] === DEFAULT_TOKENS[modernKey] && typeof metadata[legacyKey] === "string") {
      out[modernKey] = metadata[legacyKey] as string
    }
  }
  if (out["font.family"] === DEFAULT_TOKENS["font.family"] && typeof metadata["font.family"] === "string") {
    out["font.family"] = metadata["font.family"] as string
  }

  const iconContainerKeys = [
    "background",
    "hoverColor",
    "borderColor",
    "borderThickness",
    "borderRadius",
    "textColor",
    "size",
  ]
  const hasExplicitIconContainer = iconContainerKeys.some((key) =>
    typeof valueAtPath(metadata, ["components", "iconContainer", key]) === "string",
  )
  const hasLegacyListingIcon = iconContainerKeys.some((key) =>
    typeof valueAtPath(metadata, ["components", "listingItemIcon", key]) === "string",
  )

  for (const key of iconContainerKeys) {
    const modernKey = `components.iconContainer.${key}`
    const legacyValue = valueAtPath(metadata, ["components", "listingItemIcon", key])
    if (out[modernKey] === DEFAULT_TOKENS[modernKey] && typeof legacyValue === "string" && legacyValue) {
      out[modernKey] = legacyValue
    }
  }

  if (!hasExplicitIconContainer && !hasLegacyListingIcon && isDarkHex(out["colors.appBackground"])) {
    const iconBg = isDarkHex(out["colors.secondary"])
      ? out["colors.secondary"]
      : out["colors.cardBackground"]
    out["components.iconContainer.background"] = iconBg
    out["components.iconContainer.hoverColor"] = isDarkHex(out["colors.accent"])
      ? out["colors.accent"]
      : iconBg
    out["components.iconContainer.borderColor"] = out["colors.border"]
    out["components.iconContainer.textColor"] = out["colors.textMuted"]
  }

  return out
}

/** Build the metadata object the API expects from the fixed token map. */
export function metadataFromTokens(tokens: Record<string, string>): Record<string, unknown> {
  const metadata: Record<string, unknown> = {}
  for (const t of THEME_TOKENS) {
    setValueAtPath(metadata, t.path, (tokens[tokenId(t)] ?? "").trim())
  }
  return metadata
}
