import { forwardRef } from "react"
import { useTranslation } from "react-i18next"
import { FormInputField, type FormInputFieldProps } from "@/components/form"

export type FormEmailFieldProps = Omit<FormInputFieldProps, 'type'>

export const FormEmailField = forwardRef<HTMLInputElement, FormEmailFieldProps>(
  (props, ref) => {
    const { t } = useTranslation()
    return (
      <FormInputField
        ref={ref}
        type="email"
        autoComplete="email"
        inputMode="email"
        placeholder={t("components.form.emailPlaceholder")}
        {...props}
      />
    )
  }
)

FormEmailField.displayName = "FormEmailField"
