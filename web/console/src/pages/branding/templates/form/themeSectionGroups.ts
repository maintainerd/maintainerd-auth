import type { LucideIcon } from "lucide-react"

// The token groups each theme section's editor shows (split out of BrandingForm, UIX-016).
type ThemeSectionGroup = {
  component: string
  label: string
  title: string
  description: string
  icon?: LucideIcon
  square?: boolean
}

// The button types grouped inside the merged Buttons theme section. Each group
// renders its own preview and token rows.
const BUTTON_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "primaryButton",
    label: "Primary",
    title: "Primary button",
    description: "Primary actions, including the Create button in the top nav.",
  },
  {
    component: "secondaryButton",
    label: "Secondary",
    title: "Secondary button",
    description: "Secondary action buttons.",
  },
  {
    component: "outlineButton",
    label: "Outline",
    title: "Outline button",
    description: "Bordered surface buttons used for secondary commands — Edit, Cancel, listing actions, filters, and detail-page header buttons.",
  },
  {
    component: "destructiveButton",
    label: "Destructive",
    title: "Destructive button",
    description: "Danger and destructive action buttons.",
  },
  {
    component: "ghostButton",
    label: "Ghost",
    title: "Ghost button",
    description: "No background by default with a subtle hover tint — back links, icon row actions, and quiet text buttons.",
  },
] as const

// The badges grouped inside the Badges section, matching the semantic tone
// grouping in themeTokens (BADGE_GROUP_MEMBERS).
const BADGE_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "positive",
    label: "Positive",
    title: "Positive badges",
    description: "Active, enabled, verified, and accepted states.",
  },
  {
    component: "in-progress",
    label: "In progress",
    title: "In-progress badges",
    description: "Pending, draft, configuring, and maintenance states.",
  },
  {
    component: "neutral",
    label: "Neutral",
    title: "Neutral badges",
    description: "Inactive, disabled, archived, and expired states.",
  },
  {
    component: "negative",
    label: "Negative",
    title: "Negative badges",
    description: "Suspended, blocked, revoked, quarantined, and deprecated states.",
  },
] as const

// The card surfaces grouped inside the Card section — the base card, the
// listing cards, and the sub-containers (metadata rows) inside them.
const CARD_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "card",
    label: "Card",
    title: "Card",
    description: "Card surface defaults used by form panels, details, and repeated content.",
  },
  {
    component: "listing-card",
    label: "Listing card",
    title: "Listing card",
    description: "Card-like list items used inside detail tabs such as roles, identities, MFA, sessions, activity, and trusted devices.",
  },
  {
    component: "sub-container",
    label: "Sub-container",
    title: "Sub-container",
    description: "Boxed content inside a listing card — metadata rows, key/value pairs, and nested surfaces. Every sub-container shares this one config.",
  },
  {
    component: "option-card",
    label: "Option card",
    title: "Option card",
    description: "Clickable option rows used for shortcuts and navigation — quick actions, security links, and integration options.",
  },
  {
    component: "alert",
    label: "Alert",
    title: "Alert",
    description: "Inline notice banners on forms and pages — system warnings, status notices, and rotation messages.",
  },
] as const

// The input/select/switch surfaces grouped inside the Inputs and selects
// section.
const INPUT_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "inputs",
    label: "Inputs & selects",
    title: "Inputs and selects",
    description: "Text inputs, ordinary dropdown/select triggers, and date pickers outside the top panel.",
  },
  {
    component: "textarea",
    label: "Textarea",
    title: "Textarea",
    description: "Multi-line text inputs with their own radius and surface.",
  },
  {
    component: "switch",
    label: "Switch",
    title: "Switch",
    description: "Toggle control styling.",
  },
  {
    component: "switch-sub-container",
    label: "Switch box",
    title: "Switch box",
    description: "The bordered box that wraps a switch field — allow registration, token federation, and JIT provisioning.",
  },
  {
    component: "checkbox-sub-container",
    label: "Checkbox list",
    title: "Checkbox list",
    description: "The bordered box that wraps a checkbox option list — roles and permissions pickers.",
  },
] as const

const TOP_PANEL_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "colors",
    label: "Colors",
    title: "Colors",
    description: "Top panel surface, border and text.",
  },
  {
    component: "topPanelControl",
    label: "Icon control",
    title: "Icon control",
    description: "Sidebar toggle, help, and other icon-only buttons.",
  },
  {
    component: "topPanelDropdownTrigger",
    label: "Tenant dropdown",
    title: "Tenant dropdown",
    description: "The tenant switcher trigger.",
  },
  {
    component: "topPanelSearchTrigger",
    label: "Search",
    title: "Search",
    description: "Feature search trigger beside the tenant dropdown.",
  },
  {
    component: "topPanelProfileTrigger",
    label: "Profile",
    title: "Profile trigger",
    description: "User avatar and name dropdown trigger.",
  },
  {
    component: "topPanelCreateButton",
    label: "Create",
    title: "Create button",
    description: "The primary create/resource button.",
  },
] as const

const SIDE_PANEL_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "colors",
    label: "Colors",
    title: "Colors",
    description: "Side panel surface, border, and decorative tokens.",
  },
  {
    component: "sidePanelSectionLabel",
    label: "Section label",
    title: "Section label",
    description: "Category headings in the side navigation.",
  },
  {
    component: "parent-item",
    label: "Parent items",
    title: "Parent items",
    description: "Top-level navigation rows and their active state.",
  },
  {
    component: "sub-item",
    label: "Sub-items",
    title: "Sub-items",
    description: "Nested rows under a parent item and their active state.",
  },
] as const

export const SECTION_GROUPS: Record<string, readonly ThemeSectionGroup[]> = {
  "top-panel": TOP_PANEL_GROUPS,
  "side-panel": SIDE_PANEL_GROUPS,
  buttons: BUTTON_GROUPS,
  badges: BADGE_GROUPS,
  card: CARD_GROUPS,
  inputs: INPUT_GROUPS,
}
