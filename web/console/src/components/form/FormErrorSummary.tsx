import { CircleAlert } from "lucide-react"
import { useTranslation } from "react-i18next"
import type { FieldErrors, FieldValues } from "react-hook-form"
import { Alert, AlertDescription, AlertTitle } from "@maintainerd/maintainerd-ui"

/** How many fields carry an error in a react-hook-form error tree (nested and array fields too). */
function countFieldErrors(errors: object): number {
  let count = 0
  for (const [key, node] of Object.entries(errors)) {
    if (key === "ref" || !node || typeof node !== "object") continue
    if (typeof (node as { message?: unknown }).message === "string") count += 1
    else count += countFieldErrors(node)
  }
  return count
}

/**
 * The form-level error summary (UIX-017): after a rejected submit it says, next
 * to the actions, that and how many fields need attention, so a save that
 * failed is never silent for someone who is not looking at the field. Each
 * message itself is on its field (and announced there).
 */
export function FormErrorSummary<T extends FieldValues>({ errors }: { errors: FieldErrors<T> }) {
  const { t } = useTranslation()
  const count = countFieldErrors(errors)
  if (count === 0) return null
  return (
    <Alert variant="destructive">
      <CircleAlert aria-hidden="true" />
      <AlertTitle>{t("components.form.errorSummary.title", { count })}</AlertTitle>
      <AlertDescription>{t("components.form.errorSummary.description", { count })}</AlertDescription>
    </Alert>
  )
}
