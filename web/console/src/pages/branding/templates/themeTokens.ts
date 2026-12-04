/**
 * Branding theme tokens - a fixed, system-defined set of theme variables.
 * Keys are not user-editable; only their values are. The shape mirrors backend
 * branding metadata and stays additive so older themes fall back to defaults.
 */
import systemThemeDefaults from "./systemThemeDefaults.json"

export type ThemeTokenKind = "color" | "text" | "select" | "heading"

export type ThemeToken = {
  section: string
  path: string[]
  label: string
  kind: ThemeTokenKind
  options?: string[]
  group?: string
}

export type ThemeSection = {
  id: string
  title: string
  description: string
  tokens: ThemeToken[]
}

const sizeOptions = ["sm", "md", "lg"]

const componentFields = [
  ["background", "Background", "color"],
  ["hoverColor", "Hover color", "color"],
  ["borderColor", "Border color", "color"],
  ["borderThickness", "Border thickness", "text"],
  ["borderRadius", "Border radius", "text"],
  ["textColor", "Text color", "color"],
  ["size", "Size", "select"],
] as const

const statusFields = [
  ["background", "Background", "color"],
  ["hoverColor", "Hover color", "color"],
  ["borderColor", "Border color", "color"],
  ["borderThickness", "Border thickness", "text"],
  ["borderRadius", "Border radius", "text"],
  ["textColor", "Text color", "color"],
  ["dotColor", "Dot color", "color"],
  ["size", "Size", "select"],
] as const

const alertFields = [
  ["background", "Background", "color"],
  ["borderColor", "Border color", "color"],
  ["borderThickness", "Border thickness", "text"],
  ["borderRadius", "Border radius", "text"],
  ["textColor", "Text color", "color"],
] as const

const switchFields = [
  ["background", "Background", "color"],
  ["hoverColor", "Hover color", "color"],
  ["borderColor", "Border color", "color"],
  ["borderThickness", "Border thickness", "text"],
  ["borderRadius", "Border radius", "text"],
  ["textColor", "Text color", "color"],
  ["size", "Size", "select"],
  ["uncheckedBackground", "Unchecked background", "color"],
  ["thumbColor", "Thumb background", "color"],
] as const

const componentTokens = (
  section: string,
  component: string,
  label: string,
): ThemeToken[] =>
  componentFields.map(([key, suffix, kind]) => ({
    section,
    path: ["components", component, key],
    label: `${label} ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
  }))

const badgeTokens = (group: string): ThemeToken[] =>
  statusFields.map(([key, suffix, kind]) => ({
    section: "badges",
    path: ["components", "badges", group, key],
    label: `${humanize(group)} ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group,
  }))

/** Component tokens for one button type, tagged with its sub-group so the
 *  merged Buttons section can render each button's preview and rows together. */
const buttonTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("buttons", component, label).map((t) => ({ ...t, group: component }))

const topPanelComponentTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("top-panel", component, label).map((t) => ({ ...t, group: component }))

const sidePanelComponentTokens = (component: string, label: string, group: string): ThemeToken[] =>
  componentTokens("side-panel", component, label).map((t) => ({ ...t, group }))

/** Square or round icon wells used beside resources in listings, detail
 *  headers, empty states, and setup blocks. */
const iconContainerTokens = (): ThemeToken[] =>
  componentTokens("icon-containers", "iconContainer", "Icon container")

/** Component tokens for the base card, tagged with its sub-group so the merged
 *  Card section can render the card and listing-card previews and rows together. */
const cardTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("card", component, label).map((t) => ({ ...t, group: "card" }))

/** Component tokens for a listing surface, tagged with the listing-card
 *  sub-group inside the merged Card section. */
const listingCardTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("card", component, label).map((t) => ({ ...t, group: "listing-card" }))

/** Component tokens for a sub-container inside a listing card (metadata rows,
 *  nested surfaces, key/value pairs), tagged with the sub-container sub-group.
 *  Every sub-container type shares this one config. */
const subContainerTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("card", component, label).map((t) => ({ ...t, group: "sub-container" }))

/** Component tokens for a clickable option row (quick actions, shortcuts,
 *  navigation rows), tagged with the option-card sub-group. */
const optionCardTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("card", component, label).map((t) => ({ ...t, group: "option-card" }))

/** Alert banner tokens tagged with the alert sub-group inside the merged Card
 *  section. */
const alertTokens = (): ThemeToken[] =>
  alertFields.map(([key, suffix, kind]) => ({
    section: "card",
    path: ["components", "alert", key],
    label: `Alert ${suffix.toLowerCase()}`,
    kind,
    group: "alert",
  }))

/** Input/select component tokens tagged with the inputs sub-group inside the
 *  merged Inputs and selects section. */
const inputTokens = (component: string, label: string): ThemeToken[] =>
  componentTokens("inputs", component, label).map((t) => ({ ...t, group: "inputs" }))

/** Textarea tokens tagged with the textarea sub-group inside the merged Inputs
 *  and selects section, so textareas keep their own radius instead of sharing
 *  the single-line input radius. */
const textareaTokens = (): ThemeToken[] =>
  componentFields.map(([key, suffix, kind]) => ({
    section: "inputs",
    path: ["components", "textarea", key],
    label: `Textarea ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "textarea",
  }))

/** Switch tokens tagged with the switch sub-group inside the merged Inputs and
 *  selects section. */
const switchTokens = (): ThemeToken[] =>
  switchFields.map(([key, suffix, kind]) => ({
    section: "inputs",
    path: ["components", "switch", key],
    label: `Switch ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "switch",
  }))

/** Tokens for the bordered box that wraps a switch field (allow registration,
 *  token federation, JIT provisioning), tagged with the switch-sub-container
 *  sub-group inside the merged Inputs and selects section. */
const switchSubContainerTokens = (): ThemeToken[] =>
  componentFields.map(([key, suffix, kind]) => ({
    section: "inputs",
    path: ["components", "switchSubContainer", key],
    label: `Switch box ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "switch-sub-container",
  }))

/** Tokens for the bordered box that wraps a checkbox option list (roles,
 *  permissions pickers), tagged with the checkbox-sub-container sub-group
 *  inside the merged Inputs and selects section. */
const checkboxSubContainerTokens = (): ThemeToken[] =>
  componentFields.map(([key, suffix, kind]) => ({
    section: "inputs",
    path: ["components", "checkboxSubContainer", key],
    label: `Checkbox list ${suffix.toLowerCase()}`,
    kind,
    options: kind === "select" ? sizeOptions : undefined,
    group: "checkbox-sub-container",
  }))

function humanize(value: string) {
  return value
    .replace(/([a-z])([A-Z])/g, "$1 $2")
    .replace(/[-_]/g, " ")
    .replace(/\b\w/g, (c) => c.toUpperCase())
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
    title: "App foundation",
    description: "Global palette, text, borders, and typography used as the fallback when component tokens are not set.",
    tokens: [
      { section: "app-foundation", path: ["colors", "primary"], label: "Primary", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "secondary"], label: "Secondary", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "accent"], label: "Accent", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "appBackground"], label: "App background", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "textPrimary"], label: "Primary text", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "textMuted"], label: "Muted text", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["colors", "border"], label: "Border", kind:  "color", group: "colors" },
      { section: "app-foundation", path: ["font", "family"], label: "Font family", kind: "text" },
    ],
  },
  {
    id: "login-template",
    title: "Login template",
    description: "Hosted-auth layout surfaces that change between centered, split, full-page, modal, guided, and security templates.",
    tokens: [
      { section: "login-template", path: ["colors", "authPageBackground"], label: "Page background", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelBackground"], label: "Form panel background", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelBorder"], label: "Form panel border", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authFormPanelText"], label: "Form panel text", kind:  "color", group: "colors" },
      { section: "login-template", path: ["effects", "authFormPanelShadow"], label: "Form panel shadow", kind: "text" },
      { section: "login-template", path: ["colors", "authVisualPanelBackground"], label: "Visual panel background", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authVisualPanelText"], label: "Visual panel text", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authVisualPanelOverlay"], label: "Visual panel overlay", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authDecorativeLight"], label: "Decorative light shape", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authDecorativeDark"], label: "Decorative dark shape", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authProgressPanelBackground"], label: "Progress panel background", kind:  "color", group: "colors" },
      { section: "login-template", path: ["colors", "authSecurityPanelBackground"], label: "Security panel background", kind:  "color", group: "colors" },
    ],
  },
  {
    id: "top-panel",
    title: "Top panel",
    description: "Top navigation surface plus hamburger, tenant dropdown, and profile controls.",
    tokens: [
      { section: "top-panel", path: ["colors", "topPanelBackground"], label: "Top panel background", kind: "color", group: "colors" },
      { section: "top-panel", path: ["colors", "topPanelBorder"], label: "Top panel border", kind: "color", group: "colors" },
      { section: "top-panel", path: ["colors", "topPanelText"], label: "Top panel text", kind: "color", group: "colors" },
      ...topPanelComponentTokens("topPanelControl", "Icon control"),
      ...topPanelComponentTokens("topPanelDropdownTrigger", "Tenant dropdown trigger"),
      ...topPanelComponentTokens("topPanelSearchTrigger", "Search trigger"),
      ...topPanelComponentTokens("topPanelProfileTrigger", "Profile trigger"),
      ...topPanelComponentTokens("topPanelCreateButton", "Create button"),
    ],
  },
  {
    id: "side-panel",
    title: "Side panel",
    description: "Side navigation surface, labels, parent rows, active rows, and sub-items.",
    tokens: [
      { section: "side-panel", path: ["colors", "sidePanelBackground"], label: "Side panel background", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelBorder"], label: "Side panel border", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelSectionText"], label: "Section label text", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemIcon"], label: "Item icon", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemIconHover"], label: "Item icon hover", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemActiveIcon"], label: "Active item icon", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelItemHoverText"], label: "Hover item text", kind:  "color", group: "colors" },
      { section: "side-panel", path: ["colors", "sidePanelChevron"], label: "Chevron", kind:  "color", group: "colors" },
      ...sidePanelComponentTokens("sidePanelSectionLabel", "Section label", "sidePanelSectionLabel"),
      ...sidePanelComponentTokens("sidePanelItem", "Parent item", "parent-item"),
      ...sidePanelComponentTokens("sidePanelItemActive", "Active parent item", "parent-item"),
      ...sidePanelComponentTokens("sidePanelSubItem", "Sub-item", "sub-item"),
      ...sidePanelComponentTokens("sidePanelSubItemActive", "Active sub-item", "sub-item"),
    ],
  },
  {
    id: "buttons",
    title: "Buttons",
    description: "Action buttons across the console — primary, secondary, outline, destructive, and ghost.",
    tokens: [
      ...buttonTokens("primaryButton", "Primary button"),
      ...buttonTokens("secondaryButton", "Secondary button"),
      ...buttonTokens("outlineButton", "Outline button"),
      ...buttonTokens("destructiveButton", "Destructive button"),
      ...buttonTokens("ghostButton", "Ghost button"),
    ],
  },
  {
    id: "card",
    title: "Card",
    description: "Card surface defaults used by form panels, details, and repeated content, plus the listing cards, sub-containers (metadata rows), option cards, and alert banners used across the console.",
    tokens: [
      { section: "card", path: ["colors", "cardBackground"], label: "Card background", kind: "color", group: "card" },
      ...cardTokens("card", "Card"),
      ...listingCardTokens("listingItem", "Listing item"),
      ...subContainerTokens("listingSubContainer", "Sub-container"),
      ...optionCardTokens("optionCard", "Option card"),
      ...alertTokens(),
    ],
  },
  {
    id: "icon-containers",
    title: "Icon containers",
    description: "Small icon wells used beside resources in listing rows, role tabs, detail headers, empty states, and setup panels.",
    tokens: iconContainerTokens(),
  },
  {
    id: "table",
    title: "Table",
    description: "Table containers, headers, rows, hover states, and cells.",
    tokens: [
      ...componentTokens("table", "tableContainer", "Table container"),
      ...componentTokens("table", "tableHeader", "Table header"),
      ...componentTokens("table", "tableRow", "Table row"),
      ...componentTokens("table", "tableCell", "Table cell"),
    ],
  },
  {
    id: "inputs",
    title: "Inputs and selects",
    description: "Text inputs, textareas, ordinary dropdown/select triggers, date pickers, toggle switches, and the switch boxes that wrap them outside the top panel.",
    tokens: [
      ...inputTokens("input", "Input and select"),
      ...textareaTokens(),
      ...inputTokens("datePicker", "Date picker"),
      ...switchTokens(),
      ...switchSubContainerTokens(),
      ...checkboxSubContainerTokens(),
    ],
  },
  {
    id: "badges",
    title: "Badges",
    description: "Badge styling shared by every badge in each tone group — positive, in progress, neutral, and negative. Status, system, and default badges all follow these styles.",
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

export const isHex = (value: string) => /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(value)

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
