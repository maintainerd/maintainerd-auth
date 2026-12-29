import { KeyRound } from "lucide-react"
import { useController, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { ChoiceCards } from "@maintainerd/maintainerd-ui"
import { PROVIDER_LABELS, getProviderBrand } from "@/components/provider-config"
import type { IdentityProviderFormData } from "@/lib/validations"
import type { ProviderOption } from "@/services/api/identity-providers/types"
import { PROVIDER_CHOICES } from "./providerSites"

/** The services that can check who someone is, with their own marks. */
export function NewProviderChoice({ disabled }: { disabled: boolean }) {
  const { t } = useTranslation()
  const { control } = useFormContext<IdentityProviderFormData>()
  const { field } = useController({ name: "provider", control })
  return (
    <ChoiceCards
      name="provider"
      layout="tile"
      label={t("identityProviders.wizard.provider.title")}
      value={field.value as ProviderOption}
      onChange={field.onChange}
      inputRef={field.ref}
      disabled={disabled}
      required
      choices={PROVIDER_CHOICES.map((value) => {
        const { Icon, color } = getProviderBrand(value)
        return {
          value,
          label: value === "maintainerd" ? t("identityProviders.wizard.provider.maintainerd") : PROVIDER_LABELS[value],
          description: value === "saml" ? t("identityProviders.wizard.provider.samlHint") : undefined,
          leading: value === "maintainerd" ? <img src="/logo.png" alt="" className="size-7 object-contain" /> : value === "saml" ? <KeyRound className="size-7" /> : <Icon className={`size-7 ${color}`} />,
        }
      })}
    />
  )
}
