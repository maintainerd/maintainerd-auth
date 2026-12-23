/**
 * FormSearchableSelectField
 *
 * A reusable combobox: a trigger styled like a select/input (follows the
 * inputs theme config) that opens a searchable command list. Supports both
 * client-side filtering over a static option list and server-side search via
 * controlled `searchValue`/`onSearchChange` (e.g. a clients picker that
 * re-queries as the user types).
 *
 * Controlled: pass `value` + `onValueChange`; `onSelect` fires with the chosen
 * option's value (or the option object when `onSelectOption` is provided).
 */

import { useState } from "react"
import { ChevronsUpDown } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  Button,
  Popover,
  PopoverContent,
  PopoverTrigger,
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  ListSkeleton,
  cn,
} from "@maintainerd/maintainerd-ui"

export interface SearchableSelectOption {
  value: string
  label: string
  description?: string
  /** Optional secondary key (e.g. the slug) matched by client-side search. */
  keywords?: string
  disabled?: boolean
}

export interface FormSearchableSelectFieldProps {
  label: string
  value?: string
  onValueChange?: (value: string) => void
  options?: SearchableSelectOption[]
  placeholder?: string
  emptyText?: string
  loading?: boolean
  /** What is loading, announced while `loading` and the list is empty. */
  loadingText?: string
  error?: string
  description?: string
  required?: boolean
  disabled?: boolean
  id?: string
  containerClassName?: string
  /** Controlled search term (server-side search). When omitted, filtering is
   *  client-side over `options`. */
  searchValue?: string
  onSearchChange?: (value: string) => void
  /** Trigger search on open with the current term (server-side sources). */
  onOpenChange?: (open: boolean) => void
  /** Renders the selected value inside the trigger. */
  renderValue?: (option: SearchableSelectOption | undefined) => React.ReactNode
}

export function FormSearchableSelectField({
  label,
  value,
  onValueChange,
  options = [],
  placeholder,
  emptyText,
  loading = false,
  loadingText,
  error,
  description,
  required = false,
  disabled = false,
  id,
  containerClassName,
  searchValue,
  onSearchChange,
  onOpenChange,
  renderValue,
}: FormSearchableSelectFieldProps) {
  const { t } = useTranslation()
  const fieldId = id || label.toLowerCase().replace(/\s+/g, "-")
  const [open, setOpen] = useState(false)
  const [internalSearch, setInternalSearch] = useState("")
  const [internalValue, setInternalValue] = useState<string | undefined>(undefined)
  // The option the user last picked. With a server-searched source `options` holds
  // only the current page of results, so once the search is cleared (commit does
  // that) a pick from outside the first page is no longer in it: looking the
  // value up in `options` alone put the placeholder back although the value was
  // set (UIX-243). Remembering the picked option keeps its label on screen.
  const [pickedOption, setPickedOption] = useState<SearchableSelectOption | undefined>(undefined)

  const effectiveValue = value ?? internalValue
  const isControlledSearch = onSearchChange !== undefined
  const searchTerm = isControlledSearch ? (searchValue ?? "") : internalSearch

  const selected =
    options.find((option) => option.value === effectiveValue) ??
    (pickedOption && pickedOption.value === effectiveValue ? pickedOption : undefined)

  const filteredOptions = isControlledSearch
    ? options
    : options.filter(
        (option) =>
          option.label.toLowerCase().includes(searchTerm.toLowerCase()) ||
          (option.keywords ?? "").toLowerCase().includes(searchTerm.toLowerCase()) ||
          (option.description ?? "").toLowerCase().includes(searchTerm.toLowerCase()),
      )

  const handleOpenChange = (next: boolean) => {
    setOpen(next)
    onOpenChange?.(next)
  }

  const commit = (option: SearchableSelectOption) => {
    if (!option.disabled) {
      setInternalValue(option.value)
      setPickedOption(option)
      onValueChange?.(option.value)
      setOpen(false)
      if (isControlledSearch) {
        onSearchChange?.("")
      } else {
        setInternalSearch("")
      }
    }
  }

  return (
    <Field className={cn(containerClassName)}>
      <FieldLabel htmlFor={fieldId}>
        {label}
        {required && <span className="text-destructive-text ml-1">*</span>}
      </FieldLabel>

      <Popover open={open} onOpenChange={handleOpenChange}>
        <PopoverTrigger asChild>
          <Button
            type="button"
            id={fieldId}
            variant="outline"
            role="combobox"
            data-md-input-button
            aria-expanded={open}
            aria-invalid={error ? "true" : "false"}
            aria-describedby={
              error ? `${fieldId}-error` : description ? `${fieldId}-description` : undefined
            }
            disabled={disabled}
            className="w-full justify-between"
          >
            <span className={cn("truncate", !selected && "text-muted-foreground")}>
              {renderValue
                ? renderValue(selected)
                : selected
                  ? selected.label
                  : (placeholder ?? t("components.form.selectOption"))}
            </span>
            <ChevronsUpDown className="size-4 shrink-0 opacity-60" />
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-full min-w-[var(--radix-popover-trigger-width)] p-0" align="start">
          <Command shouldFilter={false}>
            <CommandInput
              placeholder={t("components.searchableSelect.search")}
              value={searchTerm}
              onValueChange={(next) => {
                if (isControlledSearch) onSearchChange?.(next)
                else setInternalSearch(next)
              }}
            />
            <CommandList>
              {filteredOptions.length === 0 && !loading && (
                <CommandEmpty>{emptyText ?? t("components.searchableSelect.empty")}</CommandEmpty>
              )}
              <CommandGroup>
                {filteredOptions.map((option) => (
                  <CommandItem
                    key={option.value}
                    value={option.label}
                    disabled={option.disabled}
                    onSelect={() => commit(option)}
                    className="gap-2"
                  >
                    <div className="min-w-0">
                      <span className="block truncate font-medium">{option.label}</span>
                      {option.description && (
                        <span
                          aria-hidden
                          className="block truncate text-xs text-muted-foreground"
                        >
                          {option.description}
                        </span>
                      )}
                    </div>
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
            {/* Outside the listbox, which may only hold options (UIX-111). */}
            {loading && filteredOptions.length === 0 && (
              <ListSkeleton rows={3} label={loadingText ?? t("components.searchableSelect.loading")} className="p-2" />
            )}
          </Command>
        </PopoverContent>
      </Popover>

      {description && !error && (
        <FieldDescription id={`${fieldId}-description`} className="text-muted-foreground">
          {description}
        </FieldDescription>
      )}
      {error && <FieldError id={`${fieldId}-error`}>{error}</FieldError>}
    </Field>
  )
}

FormSearchableSelectField.displayName = "FormSearchableSelectField"
