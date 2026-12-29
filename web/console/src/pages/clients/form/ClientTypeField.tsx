import { forwardRef } from "react"
import { useTranslation } from "react-i18next"
import { AppWindow, Globe, Server, Smartphone, type LucideIcon } from "lucide-react"
import { FieldShell, fieldControlProps } from "@maintainerd/maintainerd-ui"
import type { ClientType } from "@/services/api/clients/types"
import { CLIENT_TYPE_OPTIONS } from "./clientTypeConfig"

const ICONS: Record<ClientType, LucideIcon> = {
  spa: AppWindow,
  traditional: Globe,
  mobile: Smartphone,
  m2m: Server,
}

/**
 * The kinds of application as cards, each with what it is for (UIX-377). They
 * are radio buttons, so arrow keys move the choice and focus stays on it.
 */
export const ClientTypeField = forwardRef<HTMLInputElement, {
  value: ClientType
  onChange: (value: ClientType) => void
  disabled?: boolean
  error?: string
}>(({ value, onChange, disabled, error }, ref) => {
  const { t } = useTranslation()
  const description = t("clients.form.clientTypeDescription")
  const { "aria-describedby": describedBy } = fieldControlProps("client-type", error, description)
  return (
    <FieldShell fieldId="client-type" label={t("clients.header.clientType")} error={error} description={description} required>
      <div
        role="radiogroup"
        aria-label={t("clients.header.clientType")}
        aria-required
        aria-invalid={Boolean(error)}
        aria-describedby={describedBy}
        className="grid grid-cols-2 gap-2.5 xl:grid-cols-4"
      >
        {CLIENT_TYPE_OPTIONS.map((option) => {
          const type = option.value as ClientType
          const Icon = ICONS[type]
          const checked = type === value
          return (
            <label
              key={type}
              className="group flex cursor-pointer flex-col gap-1 rounded-lg border border-input p-3.5 text-[13px] leading-snug text-muted-foreground transition-colors hover:border-primary has-checked:border-primary has-checked:bg-primary/5 has-checked:ring-1 has-checked:ring-primary has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ring has-disabled:cursor-not-allowed has-disabled:opacity-60"
            >
              <input
                ref={checked ? ref : undefined}
                id={checked ? "client-type" : undefined}
                type="radio"
                name="client-type"
                value={type}
                checked={checked}
                onChange={() => onChange(type)}
                disabled={disabled}
                aria-label={t(option.labelKey)}
                aria-describedby={`client-type-${type}`}
                className="sr-only"
              />
              <Icon className="size-5 group-has-checked:text-primary" aria-hidden />
              <span className="mt-1.5 text-sm font-semibold text-foreground">{t(option.labelKey)}</span>
              <span id={`client-type-${type}`}>{t(`clients.clientTypes.hints.${type}`)}</span>
            </label>
          )
        })}
      </div>
    </FieldShell>
  )
})

ClientTypeField.displayName = "ClientTypeField"
