import type { ParseKeys } from "i18next"

/** The text that names a theme setting, such as "Corners" for components.card.borderRadius. */
export function settingLabelKey(id: string): ParseKeys {
  if (id === "font.family") return "branding.themes.look.font"
  if (id === "effects.authFormPanelShadow") return "branding.themes.look.shadow"
  const name = id.split(".").at(-1)!
  return (id.startsWith("colors.") ? `branding.themes.look.colors.${name}` : `branding.themes.look.fields.${name}`) as ParseKeys
}
