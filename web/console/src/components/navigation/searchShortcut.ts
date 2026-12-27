/** The i18n key of the search shortcut as this keyboard writes it: ⌘K on Apple devices, Ctrl K elsewhere. */
export const SEARCH_SHORTCUT_KEY = /Mac|iPhone|iPad/.test(navigator.userAgent)
  ? "components.featureSearch.shortcutMac"
  : "components.featureSearch.shortcut"
