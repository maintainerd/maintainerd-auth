import { forwardRef, useCallback } from "react"
import { useTranslation } from "react-i18next"
import { FormInputField, type FormInputFieldProps } from "@/components/form"
import { formatPhone } from "@/lib/validations/regex"

export type FormPhoneFieldProps = Omit<FormInputFieldProps, 'type'>

export const FormPhoneField = forwardRef<HTMLInputElement, FormPhoneFieldProps>(
  ({ onChange, ...props }, ref) => {
    const { t } = useTranslation()
    const handleChange = useCallback(
      (e: React.ChangeEvent<HTMLInputElement>) => {
        const formatted = formatPhone(e.target.value)
        if (formatted !== e.target.value) {
          e.target.value = formatted
        }
        onChange?.(e)
      },
      [onChange]
    )

    return (
      <FormInputField
        ref={ref}
        type="tel"
        autoComplete="tel"
        inputMode="numeric"
        placeholder={t("components.form.phonePlaceholder")}
        onChange={handleChange}
        {...props}
      />
    )
  }
)

FormPhoneField.displayName = "FormPhoneField"
