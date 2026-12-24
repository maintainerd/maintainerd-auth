/**
 * Reusable Form Select Field Component
 * A flexible select field with label, validation, and error handling.
 *
 * Layout, error rendering and aria wiring all come from FieldShell — this
 * component only supplies the control.
 */

import { useState } from "react"
import { useTranslation } from "react-i18next"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  cn,
  FieldShell,
  fieldControlProps,
  resolveFieldId,
  FIELD_INVALID_CONTROL_CLASS,
  type FieldShellOwnProps,
} from "@maintainerd/maintainerd-ui"

export interface SelectOption {
  value: string
  label: string
  disabled?: boolean
}

export interface FormSelectFieldProps extends FieldShellOwnProps {
  placeholder?: string
  options: SelectOption[]
  value?: string
  onValueChange?: (value: string) => void
  disabled?: boolean
  className?: string
  id?: string
}

/**
 * An open list that scrolls (the Event type list has 45 options) has a viewport
 * a keyboard cannot reach, which axe reports as `scrollable-region-focusable`.
 * The viewport belongs to the shared Select content, so it is made a focus stop
 * and a named group here, the one place every FormSelectField list is built
 * (UIX-273). The options stay the way through the list: a Tab key is still
 * handled by Radix Select, which keeps focus inside the open list.
 */
function exposeViewport(name: string) {
  return (content: HTMLElement | null) => {
    const viewport = content?.querySelector<HTMLElement>("[data-radix-select-viewport]")
    if (!viewport) return
    viewport.tabIndex = 0
    viewport.setAttribute("role", "group")
    viewport.setAttribute("aria-label", name)
  }
}

export function FormSelectField({
  label,
  placeholder,
  options,
  value,
  onValueChange,
  error,
  description,
  required = false,
  disabled = false,
  containerClassName,
  labelClassName,
  errorClassName,
  descriptionClassName,
  labelAction,
  footer,
  className,
  id,
}: FormSelectFieldProps) {
  const { t } = useTranslation()
  const fieldId = resolveFieldId(id, label)

  // Radix Select's hidden native <select> reports "" when `value` jumps to an option
  // it has not registered yet (a form reset, hydrated data), which would clear the
  // field. A fresh mount avoids that, but only for changes made from outside: a pick
  // made here must keep the same trigger mounted or focus falls to <body> (UIX-221).
  const [synced, setSynced] = useState(value)
  const [epoch, setEpoch] = useState(0)
  if (value !== synced) {
    setSynced(value)
    setEpoch((n) => n + 1)
  }
  const handleValueChange = (next: string) => {
    setSynced(next)
    onValueChange?.(next)
  }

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
      <Select
        key={epoch}
        value={value ?? ""}
        onValueChange={handleValueChange}
        disabled={disabled}
      >
        <SelectTrigger
          className={cn("w-full", error && FIELD_INVALID_CONTROL_CLASS, className)}
          {...fieldControlProps(fieldId, error, description)}
        >
          <SelectValue placeholder={placeholder ?? t("components.form.selectOption")} />
        </SelectTrigger>
        <SelectContent ref={exposeViewport(label)}>
          {options.map((option) => (
            <SelectItem
              key={option.value}
              value={option.value}
              disabled={option.disabled}
            >
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </FieldShell>
  )
}

FormSelectField.displayName = "FormSelectField"
