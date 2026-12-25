import { forwardRef, useCallback } from "react"
import { FormInputField, type FormInputFieldProps } from "@/components/form"

export type FormSlugFieldProps = Omit<FormInputFieldProps, 'type'> & {
  /** Rewrites the value as it is typed. The default lower-cases it. */
  normalize?: (raw: string) => string
}

const lowerCase = (raw: string) => raw.toLowerCase()

/**
 * A lowercase name. It never removes a character: one the name cannot hold stays
 * in the field, and the schema's pattern message says so (UIX-223).
 */
export const FormSlugField = forwardRef<HTMLInputElement, FormSlugFieldProps>(
  ({ onChange, normalize = lowerCase, ...props }, ref) => {
    const handleChange = useCallback(
      (e: React.ChangeEvent<HTMLInputElement>) => {
        const normalized = normalize(e.target.value)
        if (normalized !== e.target.value) {
          e.target.value = normalized
        }
        onChange?.(e)
      },
      [onChange, normalize]
    )

    return (
      <FormInputField
        ref={ref}
        type="text"
        autoComplete="off"
        onChange={handleChange}
        {...props}
      />
    )
  }
)

FormSlugField.displayName = "FormSlugField"
