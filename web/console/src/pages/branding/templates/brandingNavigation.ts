import i18n from "@/i18n"

export const BRANDING_THEMES_LIST_URL = "/branding?tab=themes"

/** Navigation state that leads back to the themes list; built per call so the label follows the language. */
export function brandingThemesBackState() {
  return {
    from: BRANDING_THEMES_LIST_URL,
    backLabel: i18n.t("branding.themes.backToList"),
  }
}
