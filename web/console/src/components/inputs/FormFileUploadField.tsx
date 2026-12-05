import { Upload } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Field, FieldLabel, FieldDescription, FieldError } from "@/components/ui/field"
import { cn } from "@/lib/utils"

export interface FormFileUploadFieldProps {
  label: string
  description?: string
  accept?: string
  disabled?: boolean
  error?: string
  onChange: (file: File | null) => void
  containerClassName?: string
}

export function FormFileUploadField({
  label,
  description,
  accept,
  disabled = false,
  error,
  onChange,
  containerClassName,
}: FormFileUploadFieldProps) {
  const { t } = useTranslation()
  const fieldId = label.toLowerCase().replace(/\s+/g, "-")

  return (
    <Field className={cn(containerClassName)}>
      <FieldLabel htmlFor={fieldId}>{label}</FieldLabel>
      {description && <FieldDescription id={`${fieldId}-description`}>{description}</FieldDescription>}
      <input
        id={fieldId}
        type="file"
        accept={accept}
        disabled={disabled}
        aria-invalid={error ? true : undefined}
        aria-describedby={[description && `${fieldId}-description`, error && `${fieldId}-error`].filter(Boolean).join(" ") || undefined}
        onChange={(e) => onChange(e.target.files?.[0] ?? null)}
        className="peer sr-only"
      />
      {/* A second label for the hidden input: a click opens the picker natively
          and the input's keyboard focus shows here (UIX-017). */}
      <label
        htmlFor={fieldId}
        className={cn(
          "flex items-center gap-2 rounded-md border px-3 py-2 text-sm cursor-pointer",
          "peer-focus-visible:ring-2 peer-focus-visible:ring-ring peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-background",
          error ? "border-destructive" : "border-input",
          disabled && "cursor-not-allowed opacity-50",
        )}
      >
        <Upload className="size-4 text-muted-foreground shrink-0" aria-hidden="true" />
        <span className="truncate text-muted-foreground">
          {t("components.form.chooseFile")}
        </span>
      </label>
      {error && <FieldError id={`${fieldId}-error`}>{error}</FieldError>}
    </Field>
  )
}
