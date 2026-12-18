import { forwardRef, useState, useCallback, useEffect, useRef, useMemo } from "react"
import { Check, ChevronsUpDown } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  Input,
  Button,
  Popover,
  PopoverContent,
  PopoverTrigger,
  Command,
  CommandInput,
  CommandList,
  CommandEmpty,
  CommandGroup,
  CommandItem,
  cn,
} from "@maintainerd/maintainerd-ui"
import { formatPhone } from "@/lib/validations/regex"
import { COUNTRY_CODES, type CountryCode } from "./countryCodes"

export interface FormPhoneFieldWithCountryProps {
  label: string
  error?: string
  description?: string
  required?: boolean
  disabled?: boolean
  containerClassName?: string
  labelClassName?: string
  errorClassName?: string
  descriptionClassName?: string
  value?: string
  onChange?: (value: string) => void
  onBlur?: () => void
}

const SORTED_COUNTRIES = [...COUNTRY_CODES].sort((a, b) => b.dial.length - a.dial.length)

function parseCountryCode(digits: string): { country: CountryCode; localDigits: string } {
  const match = SORTED_COUNTRIES.find((c) => {
    const dialDigits = c.dial.replace(/\D/g, '')
    return digits.startsWith(dialDigits) && dialDigits.length > 0
  })

  if (match) {
    const dialDigits = match.dial.replace(/\D/g, '')
    let country = match
    if (dialDigits === '1' && country.code !== 'US') {
      country = COUNTRY_CODES.find((c) => c.code === 'US') ?? match
    }
    return { country, localDigits: digits.slice(dialDigits.length) }
  }

  return {
    country: COUNTRY_CODES.find((c) => c.code === 'US') ?? COUNTRY_CODES[0],
    localDigits: digits,
  }
}

const MAX_LOCAL_DIGITS_BY_COUNTRY: Record<string, number> = {
  US: 10,
  CA: 10,
}

function getMaxLocalDigits(country: CountryCode): number {
  return MAX_LOCAL_DIGITS_BY_COUNTRY[country.code] ?? 10
}

export const FormPhoneFieldWithCountry = forwardRef<HTMLDivElement, FormPhoneFieldWithCountryProps>(
  (
    {
      label,
      error,
      description,
      required = false,
      disabled = false,
      containerClassName,
      labelClassName,
      errorClassName,
      descriptionClassName,
      value: externalValue,
      onChange,
      onBlur,
    },
    ref
  ) => {
    const { t } = useTranslation()
    const [countryCode, setCountryCode] = useState('US')
    const [localDigits, setLocalDigits] = useState('')
    const [open, setOpen] = useState(false)
    const inputRef = useRef<HTMLInputElement>(null)
    const lastValueRef = useRef<string | undefined>(undefined)

    const selectedCountry = useMemo(
      () => COUNTRY_CODES.find((c) => c.code === countryCode) ?? COUNTRY_CODES[0],
      [countryCode]
    )

    useEffect(() => {
      if (externalValue === lastValueRef.current) return
      lastValueRef.current = externalValue

      if (externalValue) {
        const digits = externalValue.replace(/\D/g, '')
        const { country, localDigits: parsedLocal } = parseCountryCode(digits)
        setCountryCode(country.code)
        setLocalDigits(parsedLocal)
      } else {
        setCountryCode('US')
        setLocalDigits('')
      }
    }, [externalValue])

    const emitChange = useCallback(
      (code: string, digits: string) => {
        const country = COUNTRY_CODES.find((c) => c.code === code) ?? COUNTRY_CODES[0]
        // E.164 for the form value; the pretty format is display-only. No digits
        // means no phone, so an optional phone can be cleared.
        onChange?.(digits ? `${country.dial}${digits}` : '')
      },
      [onChange]
    )

    const handleCountryChange = useCallback(
      (code: string) => {
        setCountryCode(code)
        setOpen(false)
        const newDigits = ''
        setLocalDigits(newDigits)
        emitChange(code, newDigits)
        inputRef.current?.focus()
      },
      [emitChange]
    )

    const handlePhoneChange = useCallback(
      (e: React.ChangeEvent<HTMLInputElement>) => {
        const digits = e.target.value.replace(/\D/g, '').slice(0, getMaxLocalDigits(selectedCountry))
        setLocalDigits(digits)
        emitChange(countryCode, digits)
      },
      [countryCode, selectedCountry, emitChange]
    )

    const localFormatted = useMemo(() => {
      if (!localDigits) return ''
      return formatPhone(localDigits)
    }, [localDigits])

    const fieldId = label.toLowerCase().replace(/\s+/g, '-')

    return (
      <Field ref={ref} className={cn(containerClassName)}>
        <FieldLabel htmlFor={fieldId} className={cn(labelClassName)}>
          {label}
          {required && <span className="text-destructive-text ml-1">*</span>}
        </FieldLabel>

        <div className="flex">
          <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
              <Button
                data-md-phone-country-trigger
                variant="outline"
                role="combobox"
                aria-expanded={open}
                aria-label={t("components.phoneField.countryCode", { country: selectedCountry.name, dial: selectedCountry.dial })}
                disabled={disabled}
                className="rounded-r-none border-r-0 w-[100px] shrink-0 justify-between gap-1.5 focus:z-10"
                aria-invalid={error ? "true" : undefined}
              >
                <span aria-hidden="true" className="text-base leading-none">{selectedCountry.flag}</span>
                <span className="text-sm">{selectedCountry.dial}</span>
                <ChevronsUpDown className="size-3 opacity-50 shrink-0" />
              </Button>
            </PopoverTrigger>
            <PopoverContent className="p-0 w-[200px]" align="start">
              <Command>
                <CommandInput placeholder={t("components.phoneField.searchCountries")} />
                <CommandList>
                  <CommandEmpty>{t("components.phoneField.noCountry")}</CommandEmpty>
                  <CommandGroup>
                    {COUNTRY_CODES.map((c) => (
                      <CommandItem
                        key={c.code}
                        value={`${c.code3} ${c.name} ${c.dial}`}
                        onSelect={() => handleCountryChange(c.code)}
                      >
                        <span className="text-base leading-none mr-1">{c.flag}</span>
                        <span className="font-medium text-xs tracking-wider w-8">{c.code3}</span>
                        <span className="text-muted-foreground text-xs">{c.dial}</span>
                        {c.code === countryCode && (
                          <Check className="ml-auto size-3.5" />
                        )}
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>

          <Input
            data-md-phone-local-input
            ref={inputRef}
            id={fieldId}
            className="rounded-l-none flex-1"
            value={localFormatted}
            onChange={handlePhoneChange}
            onBlur={onBlur}
            placeholder={t("components.phoneField.placeholder")}
            autoComplete="tel-national"
            inputMode="numeric"
            disabled={disabled}
            aria-invalid={error ? "true" : "false"}
            aria-describedby={
              error ? `${fieldId}-error` :
              description ? `${fieldId}-description` :
              undefined
            }
          />
        </div>

        {description && !error && (
          <FieldDescription
            id={`${fieldId}-description`}
            className={cn("text-muted-foreground", descriptionClassName)}
          >
            {description}
          </FieldDescription>
        )}

        {error && (
          <FieldError id={`${fieldId}-error`} className={cn(errorClassName)}>
            {error}
          </FieldError>
        )}
      </Field>
    )
  }
)

FormPhoneFieldWithCountry.displayName = "FormPhoneFieldWithCountry"
