/**
 * Reusable Form Password Field Component
 * A password field with label, validation, error handling, and a show/hide toggle.
 *
 * Layout, error rendering and aria wiring all come from FieldShell — this
 * component only supplies the control and its visibility toggle.
 */

import { forwardRef, useState } from "react"
import { useTranslation } from "react-i18next"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { Eye, EyeOff } from "lucide-react"
import { cn } from "@/lib/utils"
import { FieldShell } from "./FieldShell"
import {
  fieldControlProps,
  resolveFieldId,
  FIELD_INVALID_CONTROL_CLASS,
  type FieldShellOwnProps,
} from "./fieldControl"

export interface FormPasswordFieldProps
  extends Omit<React.ComponentProps<typeof Input>, "type">,
    FieldShellOwnProps {
  showToggle?: boolean
}

export const FormPasswordField = forwardRef<HTMLInputElement, FormPasswordFieldProps>(
  (
    {
      label,
      error,
      description,
      required = false,
      containerClassName,
      labelClassName,
      errorClassName,
      descriptionClassName,
      labelAction,
      footer,
      className,
      showToggle = true,
      autoComplete = "new-password",
      id,
      ...props
    },
    ref
  ) => {
    const { t } = useTranslation()
    const [showPassword, setShowPassword] = useState(false)
    const fieldId = resolveFieldId(id, label)

    return (
      <FieldShell
        fieldId={fieldId}
        label={label}
        error={error}
        description={description}
        required={required}
        containerClassName={containerClassName}
        labelClassName={labelClassName}
        errorClassName={errorClassName}
        descriptionClassName={descriptionClassName}
        labelAction={labelAction}
        footer={footer}
      >
        <div className="relative">
          <Input
            ref={ref}
            type={showPassword ? "text" : "password"}
            autoComplete={autoComplete}
            className={cn(
              error && FIELD_INVALID_CONTROL_CLASS,
              showToggle && "pr-10",
              className
            )}
            {...fieldControlProps(fieldId, error, description)}
            {...props}
          />

          {showToggle && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="absolute right-0 top-0 h-full px-3 py-2 hover:bg-transparent"
              onClick={() => setShowPassword(!showPassword)}
              aria-pressed={showPassword}
              aria-controls={fieldId}
            >
              {showPassword ? (
                <EyeOff className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
              ) : (
                <Eye className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
              )}
              {/* One stable name; aria-pressed carries the state (UIX-112). */}
              <span className="sr-only">{t("components.passwordField.showPassword")}</span>
            </Button>
          )}
        </div>
      </FieldShell>
    )
  }
)

FormPasswordField.displayName = "FormPasswordField"
