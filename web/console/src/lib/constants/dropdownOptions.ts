/**
 * Static dropdown options for form components
 * Centralized location for reusable select options
 */

import type { SelectOption } from "@/components/form"

// Gender options for profile forms
export const genderOptions: SelectOption[] = [
  { value: "male", label: "Male" },
  { value: "female", label: "Female" },
  { value: "other", label: "Other" },
  { value: "prefer_not_to_say", label: "Prefer not to say" }
]
