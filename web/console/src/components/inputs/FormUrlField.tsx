import { forwardRef } from "react"
import { FormInputField, type FormInputFieldProps } from "@/components/form"

export type FormUrlFieldProps = Omit<FormInputFieldProps, 'type'>

export const FormUrlField = forwardRef<HTMLInputElement, FormUrlFieldProps>(
  (props, ref) => {
    return (
      <FormInputField
        ref={ref}
        // Not type="url": the browser would block the submit with its own tooltip and the
        // schema's message and aria-invalid would never show (UIX-280).
        type="text"
        inputMode="url"
        autoComplete="url"
        placeholder="https://example.com"
        {...props}
      />
    )
  }
)

FormUrlField.displayName = "FormUrlField"
