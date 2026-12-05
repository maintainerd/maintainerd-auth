import type { ParseKeys } from "i18next"
import type { LucideIcon } from "lucide-react"

// The token groups each theme section's editor shows (split out of BrandingForm, UIX-016).
type ThemeSectionGroup = {
  component: string
  labelKey: ParseKeys
  titleKey: ParseKeys
  descriptionKey: ParseKeys
  icon?: LucideIcon
  square?: boolean
}

// The button types grouped inside the merged Buttons theme section. Each group
// renders its own preview and token rows.
const BUTTON_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "primaryButton",
    labelKey: "branding.themes.groups.buttons.primaryButton.label",
    titleKey: "branding.themes.groups.buttons.primaryButton.title",
    descriptionKey: "branding.themes.groups.buttons.primaryButton.description",
  },
  {
    component: "secondaryButton",
    labelKey: "branding.themes.groups.buttons.secondaryButton.label",
    titleKey: "branding.themes.groups.buttons.secondaryButton.title",
    descriptionKey: "branding.themes.groups.buttons.secondaryButton.description",
  },
  {
    component: "outlineButton",
    labelKey: "branding.themes.groups.buttons.outlineButton.label",
    titleKey: "branding.themes.groups.buttons.outlineButton.title",
    descriptionKey: "branding.themes.groups.buttons.outlineButton.description",
  },
  {
    component: "destructiveButton",
    labelKey: "branding.themes.groups.buttons.destructiveButton.label",
    titleKey: "branding.themes.groups.buttons.destructiveButton.title",
    descriptionKey: "branding.themes.groups.buttons.destructiveButton.description",
  },
  {
    component: "ghostButton",
    labelKey: "branding.themes.groups.buttons.ghostButton.label",
    titleKey: "branding.themes.groups.buttons.ghostButton.title",
    descriptionKey: "branding.themes.groups.buttons.ghostButton.description",
  },
] as const

// The badges grouped inside the Badges section, matching the semantic tone
// grouping in themeTokens (BADGE_GROUP_MEMBERS).
const BADGE_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "positive",
    labelKey: "branding.themes.groups.badges.positive.label",
    titleKey: "branding.themes.groups.badges.positive.title",
    descriptionKey: "branding.themes.groups.badges.positive.description",
  },
  {
    component: "in-progress",
    labelKey: "branding.themes.groups.badges.inProgress.label",
    titleKey: "branding.themes.groups.badges.inProgress.title",
    descriptionKey: "branding.themes.groups.badges.inProgress.description",
  },
  {
    component: "neutral",
    labelKey: "branding.themes.groups.badges.neutral.label",
    titleKey: "branding.themes.groups.badges.neutral.title",
    descriptionKey: "branding.themes.groups.badges.neutral.description",
  },
  {
    component: "negative",
    labelKey: "branding.themes.groups.badges.negative.label",
    titleKey: "branding.themes.groups.badges.negative.title",
    descriptionKey: "branding.themes.groups.badges.negative.description",
  },
] as const

// The card surfaces grouped inside the Card section — the base card, the
// listing cards, and the sub-containers (metadata rows) inside them.
const CARD_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "card",
    labelKey: "branding.themes.groups.card.card.label",
    titleKey: "branding.themes.groups.card.card.title",
    descriptionKey: "branding.themes.groups.card.card.description",
  },
  {
    component: "listing-card",
    labelKey: "branding.themes.groups.card.listingCard.label",
    titleKey: "branding.themes.groups.card.listingCard.title",
    descriptionKey: "branding.themes.groups.card.listingCard.description",
  },
  {
    component: "sub-container",
    labelKey: "branding.themes.groups.card.subContainer.label",
    titleKey: "branding.themes.groups.card.subContainer.title",
    descriptionKey: "branding.themes.groups.card.subContainer.description",
  },
  {
    component: "option-card",
    labelKey: "branding.themes.groups.card.optionCard.label",
    titleKey: "branding.themes.groups.card.optionCard.title",
    descriptionKey: "branding.themes.groups.card.optionCard.description",
  },
  {
    component: "alert",
    labelKey: "branding.themes.groups.card.alert.label",
    titleKey: "branding.themes.groups.card.alert.title",
    descriptionKey: "branding.themes.groups.card.alert.description",
  },
] as const

// The input/select/switch surfaces grouped inside the Inputs and selects
// section.
const INPUT_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "inputs",
    labelKey: "branding.themes.groups.inputs.inputs.label",
    titleKey: "branding.themes.groups.inputs.inputs.title",
    descriptionKey: "branding.themes.groups.inputs.inputs.description",
  },
  {
    component: "textarea",
    labelKey: "branding.themes.groups.inputs.textarea.label",
    titleKey: "branding.themes.groups.inputs.textarea.title",
    descriptionKey: "branding.themes.groups.inputs.textarea.description",
  },
  {
    component: "switch",
    labelKey: "branding.themes.groups.inputs.switch.label",
    titleKey: "branding.themes.groups.inputs.switch.title",
    descriptionKey: "branding.themes.groups.inputs.switch.description",
  },
  {
    component: "switch-sub-container",
    labelKey: "branding.themes.groups.inputs.switchSubContainer.label",
    titleKey: "branding.themes.groups.inputs.switchSubContainer.title",
    descriptionKey: "branding.themes.groups.inputs.switchSubContainer.description",
  },
  {
    component: "checkbox-sub-container",
    labelKey: "branding.themes.groups.inputs.checkboxSubContainer.label",
    titleKey: "branding.themes.groups.inputs.checkboxSubContainer.title",
    descriptionKey: "branding.themes.groups.inputs.checkboxSubContainer.description",
  },
] as const

const TOP_PANEL_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "colors",
    labelKey: "branding.themes.groups.topPanel.colors.label",
    titleKey: "branding.themes.groups.topPanel.colors.title",
    descriptionKey: "branding.themes.groups.topPanel.colors.description",
  },
  {
    component: "topPanelControl",
    labelKey: "branding.themes.groups.topPanel.topPanelControl.label",
    titleKey: "branding.themes.groups.topPanel.topPanelControl.title",
    descriptionKey: "branding.themes.groups.topPanel.topPanelControl.description",
  },
  {
    component: "topPanelDropdownTrigger",
    labelKey: "branding.themes.groups.topPanel.topPanelDropdownTrigger.label",
    titleKey: "branding.themes.groups.topPanel.topPanelDropdownTrigger.title",
    descriptionKey: "branding.themes.groups.topPanel.topPanelDropdownTrigger.description",
  },
  {
    component: "topPanelSearchTrigger",
    labelKey: "branding.themes.groups.topPanel.topPanelSearchTrigger.label",
    titleKey: "branding.themes.groups.topPanel.topPanelSearchTrigger.title",
    descriptionKey: "branding.themes.groups.topPanel.topPanelSearchTrigger.description",
  },
  {
    component: "topPanelProfileTrigger",
    labelKey: "branding.themes.groups.topPanel.topPanelProfileTrigger.label",
    titleKey: "branding.themes.groups.topPanel.topPanelProfileTrigger.title",
    descriptionKey: "branding.themes.groups.topPanel.topPanelProfileTrigger.description",
  },
  {
    component: "topPanelCreateButton",
    labelKey: "branding.themes.groups.topPanel.topPanelCreateButton.label",
    titleKey: "branding.themes.groups.topPanel.topPanelCreateButton.title",
    descriptionKey: "branding.themes.groups.topPanel.topPanelCreateButton.description",
  },
] as const

const SIDE_PANEL_GROUPS: readonly ThemeSectionGroup[] = [
  {
    component: "colors",
    labelKey: "branding.themes.groups.sidePanel.colors.label",
    titleKey: "branding.themes.groups.sidePanel.colors.title",
    descriptionKey: "branding.themes.groups.sidePanel.colors.description",
  },
  {
    component: "sidePanelSectionLabel",
    labelKey: "branding.themes.groups.sidePanel.sidePanelSectionLabel.label",
    titleKey: "branding.themes.groups.sidePanel.sidePanelSectionLabel.title",
    descriptionKey: "branding.themes.groups.sidePanel.sidePanelSectionLabel.description",
  },
  {
    component: "parent-item",
    labelKey: "branding.themes.groups.sidePanel.parentItem.label",
    titleKey: "branding.themes.groups.sidePanel.parentItem.title",
    descriptionKey: "branding.themes.groups.sidePanel.parentItem.description",
  },
  {
    component: "sub-item",
    labelKey: "branding.themes.groups.sidePanel.subItem.label",
    titleKey: "branding.themes.groups.sidePanel.subItem.title",
    descriptionKey: "branding.themes.groups.sidePanel.subItem.description",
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
