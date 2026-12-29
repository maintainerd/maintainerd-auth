/**
 * Every part of the look that an organization can change, with its default. The
 * look itself is in maintainerd-ui; choosing another one is a feature of this
 * service (UIX-387). theme.test.ts compares these defaults with the package's
 * stylesheet. Ids are the paths a saved theme uses, so they never change:
 * "colors.primary", "components.primaryButton.background".
 */

type ThemeMode = "light" | "dark"
type ThemeSettingKind = "color" | "size" | "text"

type ThemeSetting = { id: string; kind: ThemeSettingKind }
type ThemeSettingGroup = { id: string; settings: readonly ThemeSetting[] }
type ThemeSettingSection = { id: string; groups: readonly ThemeSettingGroup[] }

/** Colours with a value of their own: [light, dark]. */
const COLOR_DEFAULTS: Record<string, readonly [string, string]> = {
  "colors.primary": ["#1e4bc8", "#77a4f6"],
  "colors.secondary": ["#f0f2f5", "#22272e"],
  "colors.accent": ["#e9edf3", "#262c34"],
  "colors.appBackground": ["#f6f7f9", "#0d1117"],
  "colors.cardBackground": ["#ffffff", "#151a21"],
  "colors.textPrimary": ["#1f252e", "#edf0f4"],
  "colors.textMuted": ["#5a6576", "#9ca5b3"],
  "colors.border": ["#dce1e8", "#2e333b"],
  "colors.topPanelBackground": ["#0f172a", "#111827"],
  "colors.topPanelBorder": ["#1e293b", "#1f2937"],
  "colors.topPanelText": ["#ffffff", "#ffffff"],
}

/**
 * What a value follows while nobody changed it: the id of a colour above, or a
 * colour made from the primary. Anything else is the value itself, or one value
 * for light and one for dark.
 */
type Default = string | readonly [string, string]

const CARD = "colors.cardBackground"
const APP = "colors.appBackground"
const TEXT = "colors.textPrimary"
const MUTED = "colors.textMuted"
const LINE = "colors.border"
const ACCENT = "colors.accent"
const PRIMARY = "colors.primary"
const TOP_CONTROL = ["rgb(255 255 255 / 0.05)", "rgb(255 255 255 / 0.05)"] as const
const TOP_HOVER = ["rgb(255 255 255 / 0.1)", "rgb(255 255 255 / 0.1)"] as const
const TOP_TEXT = ["#cbd5e1", "#cbd5e1"] as const
const TOP_LINE = ["#334155", "#374151"] as const
const INPUT_LINE = ["#d1d8e2", "#3b4048"] as const

const FOLLOWING: Record<string, Default> = {
  "colors.sidePanelBackground": APP,
  "colors.sidePanelBorder": ["#cfd6e0", "#3b4048"],
  "colors.sidePanelSectionText": MUTED,
  "colors.sidePanelItemIcon": MUTED,
  "colors.sidePanelItemIconHover": TEXT,
  "colors.sidePanelItemActiveIcon": "tintText",
  "colors.sidePanelItemHoverText": TEXT,
  "colors.sidePanelChevron": ["#7b8797", "#8b939f"],
  "colors.authPageBackground": APP,
  "colors.authFormPanelBackground": CARD,
  "colors.authFormPanelBorder": LINE,
  "colors.authFormPanelText": TEXT,
  "colors.authVisualPanelBackground": PRIMARY,
  "colors.authVisualPanelText": "onPrimary",
  "colors.authVisualPanelOverlay": "#0f172a",
  "colors.authDecorativeLight": "#ffffff",
  "colors.authDecorativeDark": "#000000",
  "colors.authProgressPanelBackground": CARD,
  "colors.authSecurityPanelBackground": CARD,
  "font.family": "Inter, ui-sans-serif, system-ui, sans-serif",
  "effects.authFormPanelShadow": [
    "0 1px 2px rgb(15 23 42 / 0.04), 0 16px 40px -20px rgb(15 23 42 / 0.25)",
    "0 0 0 1px var(--border), 0 1px 2px rgb(0 0 0 / 0.08), 0 16px 40px -20px rgb(0 0 0 / 0.5)",
  ],
}

const COMPONENT_FIELDS = ["background", "hoverColor", "borderColor", "borderThickness", "borderRadius", "textColor", "size"] as const

/** One line per part: background, hover, border, border width, corners, text, size. */
const COMPONENTS: Record<string, { variable: string; defaults: readonly Default[] }> = {
  topPanelControl: { variable: "--md-top-control", defaults: [TOP_CONTROL, TOP_HOVER, "transparent", "0px", "6px", TOP_TEXT, "md"] },
  topPanelDropdownTrigger: { variable: "--md-top-dropdown", defaults: [TOP_CONTROL, TOP_HOVER, TOP_LINE, "1px", "6px", TOP_TEXT, "md"] },
  topPanelSearchTrigger: { variable: "--md-top-search", defaults: [TOP_CONTROL, TOP_HOVER, TOP_LINE, "1px", "6px", TOP_TEXT, "md"] },
  topPanelProfileTrigger: { variable: "--md-top-profile", defaults: [TOP_CONTROL, TOP_HOVER, "transparent", "0px", "6px", "colors.topPanelText", "md"] },
  topPanelCreateButton: { variable: "--md-top-create", defaults: [PRIMARY, "primaryHover", "transparent", "0px", "6px", "onPrimary", "md"] },
  sidePanelSectionLabel: { variable: "--md-sidebar-section", defaults: ["transparent", "transparent", "transparent", "0px", "6px", "colors.sidePanelSectionText", "sm"] },
  sidePanelItem: { variable: "--md-sidebar-item", defaults: ["transparent", ACCENT, "transparent", "0px", "6px", ["#475569", "#cbd5e1"], "md"] },
  sidePanelItemActive: { variable: "--md-sidebar-item-active", defaults: ["tint", "tint", "transparent", "0px", "6px", "tintText", "md"] },
  sidePanelSubItem: { variable: "--md-sidebar-sub-item", defaults: ["transparent", ACCENT, "transparent", "0px", "6px", MUTED, "md"] },
  sidePanelSubItemActive: { variable: "--md-sidebar-sub-item-active", defaults: ["tint", "tint", "transparent", "0px", "6px", "tintText", "md"] },
  primaryButton: { variable: "--md-button-primary", defaults: [PRIMARY, "primaryHover", "transparent", "0px", "6px", "onPrimary", "md"] },
  secondaryButton: { variable: "--md-button-secondary", defaults: ["colors.secondary", ACCENT, "transparent", "0px", "6px", TEXT, "md"] },
  outlineButton: { variable: "--md-outline-button", defaults: [CARD, ACCENT, INPUT_LINE, "1px", "6px", TEXT, "md"] },
  destructiveButton: { variable: "--md-button-destructive", defaults: [["#c72e2b", "#ed756e"], ["#a92321", "#f58b84"], "transparent", "0px", "6px", ["#ffffff", "#1d0c0b"], "md"] },
  ghostButton: { variable: "--md-ghost-button", defaults: ["transparent", ACCENT, "transparent", "0px", "6px", TEXT, "md"] },
  card: { variable: "--md-card", defaults: [CARD, APP, LINE, "1px", "8px", TEXT, "md"] },
  listingItem: { variable: "--md-listing-item", defaults: [CARD, APP, LINE, "1px", "8px", TEXT, "md"] },
  listingSubContainer: { variable: "--md-listing-sub", defaults: [APP, APP, LINE, "1px", "8px", TEXT, "md"] },
  optionCard: { variable: "--md-option-card", defaults: [CARD, ACCENT, LINE, "1px", "8px", TEXT, "md"] },
  alert: { variable: "--md-alert", defaults: [CARD, CARD, LINE, "1px", "8px", TEXT, "md"] },
  iconContainer: { variable: "--md-icon-container", defaults: ["tint", "tint", "transparent", "0px", "8px", "tintText", "md"] },
  tableContainer: { variable: "--md-table-container", defaults: [CARD, CARD, LINE, "1px", "8px", TEXT, "md"] },
  tableHeader: { variable: "--md-table-header", defaults: [APP, APP, LINE, "1px", "0px", MUTED, "md"] },
  tableRow: { variable: "--md-table-row", defaults: [CARD, APP, LINE, "1px", "0px", TEXT, "md"] },
  tableCell: { variable: "--md-table-cell", defaults: ["transparent", "transparent", "transparent", "0px", "0px", TEXT, "md"] },
  input: { variable: "--md-input", defaults: [CARD, CARD, INPUT_LINE, "1px", "6px", TEXT, "md"] },
  textarea: { variable: "--md-textarea", defaults: [CARD, APP, INPUT_LINE, "1px", "6px", TEXT, "md"] },
  datePicker: { variable: "--md-date-picker", defaults: [CARD, APP, INPUT_LINE, "1px", "6px", TEXT, "md"] },
  switch: { variable: "--md-switch", defaults: [PRIMARY, "primaryHover", "transparent", "0px", "999px", "#ffffff", "md"] },
  switchSubContainer: { variable: "--md-switch-sub", defaults: [CARD, CARD, LINE, "1px", "8px", TEXT, "md"] },
  checkboxSubContainer: { variable: "--md-checkbox-sub", defaults: [CARD, CARD, LINE, "1px", "8px", TEXT, "md"] },
}

FOLLOWING["components.switch.uncheckedBackground"] = ["#838b98", "#656c78"]
FOLLOWING["components.switch.thumbColor"] = "#ffffff"

/** Badges share one look per tone. The statuses say which badge has which tone. */
const BADGE_TONES: Record<string, { dot: Default; statuses: readonly string[] }> = {
  positive: { dot: ["#2b9667", "#50b584"], statuses: ["active", "enabled", "verified", "accepted", "allow"] },
  "in-progress": { dot: ["#c97a26", "#e9b452"], statuses: ["pending", "draft", "configuring", "maintenance"] },
  neutral: { dot: ["#7b8797", "#8b939f"], statuses: ["inactive", "disabled", "archived", "expired"] },
  negative: { dot: ["#c72e2b", "#ed756e"], statuses: ["deny", "suspended", "blocked", "revoked", "quarantined", "deprecated"] },
}
const BADGE_DEFAULTS: readonly Default[] = [APP, APP, LINE, "1px", "999px", TEXT, "sm"]

for (const [name, { defaults }] of Object.entries(COMPONENTS)) {
  COMPONENT_FIELDS.forEach((field, i) => { FOLLOWING[`components.${name}.${field}`] = defaults[i] })
}
for (const [tone, { dot }] of Object.entries(BADGE_TONES)) {
  COMPONENT_FIELDS.forEach((field, i) => { FOLLOWING[`components.badges.${tone}.${field}`] = BADGE_DEFAULTS[i] })
  FOLLOWING[`components.badges.${tone}.dotColor`] = dot
}

const kindOf = (field: string): ThemeSettingKind =>
  field === "size" ? "size" : field === "borderThickness" || field === "borderRadius" ? "text" : "color"

const color = (name: string): ThemeSetting => ({ id: `colors.${name}`, kind: "color" })
const fields = (path: string, names: readonly string[]): ThemeSetting[] =>
  names.map((name) => ({ id: `components.${path}.${name}`, kind: kindOf(name) }))
const part = (name: string, names: readonly string[] = COMPONENT_FIELDS): ThemeSettingGroup => ({
  id: name,
  settings: fields(name, names),
})

const THEME_SECTIONS: readonly ThemeSettingSection[] = [
  {
    id: "colors",
    groups: [
      {
        id: "colors",
        settings: [
          color("primary"),
          color("secondary"),
          color("accent"),
          color("appBackground"),
          color("cardBackground"),
          color("textPrimary"),
          color("textMuted"),
          color("border"),
        ],
      },
      { id: "font", settings: [{ id: "font.family", kind: "text" }] },
    ],
  },
  {
    id: "top-panel",
    groups: [
      { id: "colors", settings: [color("topPanelBackground"), color("topPanelBorder"), color("topPanelText")] },
      ...["topPanelControl", "topPanelDropdownTrigger", "topPanelSearchTrigger", "topPanelProfileTrigger", "topPanelCreateButton"].map((name) => part(name)),
    ],
  },
  {
    id: "side-panel",
    groups: [
      {
        id: "colors",
        settings: [
          color("sidePanelBackground"),
          color("sidePanelBorder"),
          color("sidePanelSectionText"),
          color("sidePanelItemIcon"),
          color("sidePanelItemIconHover"),
          color("sidePanelItemActiveIcon"),
          color("sidePanelItemHoverText"),
          color("sidePanelChevron"),
        ],
      },
      ...["sidePanelSectionLabel", "sidePanelItem", "sidePanelItemActive", "sidePanelSubItem", "sidePanelSubItemActive"].map((name) => part(name)),
    ],
  },
  { id: "buttons", groups: ["primaryButton", "secondaryButton", "outlineButton", "destructiveButton", "ghostButton"].map((name) => part(name)) },
  { id: "card", groups: [...["card", "listingItem", "listingSubContainer", "optionCard"].map((name) => part(name)), part("alert", ["background", "borderColor", "borderThickness", "borderRadius", "textColor"])] },
  { id: "icon-containers", groups: [part("iconContainer")] },
  { id: "table", groups: ["tableContainer", "tableHeader", "tableRow", "tableCell"].map((name) => part(name)) },
  { id: "inputs", groups: [part("input"), part("textarea"), part("datePicker"), part("switch", [...COMPONENT_FIELDS, "uncheckedBackground", "thumbColor"]), part("switchSubContainer"), part("checkboxSubContainer")] },
  {
    id: "badges",
    groups: Object.keys(BADGE_TONES).map((tone) => ({
      id: tone,
      settings: fields(`badges.${tone}`, [...COMPONENT_FIELDS, "dotColor"]),
    })),
  },
  {
    id: "sign-in",
    groups: [
      {
        id: "form",
        settings: [
          color("authPageBackground"),
          color("authFormPanelBackground"),
          color("authFormPanelBorder"),
          color("authFormPanelText"),
          { id: "effects.authFormPanelShadow", kind: "text" },
          color("authProgressPanelBackground"),
          color("authSecurityPanelBackground"),
        ],
      },
      {
        id: "picture",
        settings: [
          color("authVisualPanelBackground"),
          color("authVisualPanelText"),
          color("authVisualPanelOverlay"),
          color("authDecorativeLight"),
          color("authDecorativeDark"),
        ],
      },
    ],
  },
]

const THEME_SETTINGS: readonly ThemeSetting[] = THEME_SECTIONS.flatMap((section) => section.groups.flatMap((group) => group.settings))

export { BADGE_TONES, COLOR_DEFAULTS, COMPONENTS, COMPONENT_FIELDS, FOLLOWING, THEME_SECTIONS, THEME_SETTINGS }
export type { Default, ThemeMode, ThemeSetting, ThemeSettingGroup, ThemeSettingKind, ThemeSettingSection }
