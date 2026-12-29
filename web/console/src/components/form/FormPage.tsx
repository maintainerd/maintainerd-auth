import type { ComponentProps } from "react"
import { useTranslation } from "react-i18next"
import { FormPage as UiFormPage } from "@maintainerd/maintainerd-ui"

/** The form of a create, edit or settings page (UIX-376); the package draws it. */
export function FormPage(props: ComponentProps<"form">) {
  const { t } = useTranslation()
  return <UiFormPage sectionsLabel={t("components.formPage.sections")} {...props} />
}
