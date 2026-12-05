/**
 * Static dropdown options for form components
 * Centralized location for reusable select options
 */

import type { SelectOption } from "@/components/form"
import i18n from "@/i18n"

// Gender options for profile forms; labels are read in the current language (UIX-018).
export const genderOptions: SelectOption[] = [
  { value: "male", get label() { return i18n.t("components.gender.male") } },
  { value: "female", get label() { return i18n.t("components.gender.female") } },
  { value: "other", get label() { return i18n.t("components.gender.other") } },
  { value: "prefer_not_to_say", get label() { return i18n.t("components.gender.preferNotToSay") } },
]
