import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { ListSkeleton, PickList, PickRow } from "@maintainerd/maintainerd-ui"
import { ClientLogo } from "@/components/client/ClientLogo"
import { FormSwitchField } from "@/components/form"
import { useClients } from "@/hooks/useClients"
import type { IdentityProviderFormData } from "@/lib/validations"
import { ProviderConnectionFields } from "../form/ProviderFields"
import type { useProviderForm } from "../form/useProviderForm"

const PAGE_LIMIT = 100

/** The applications that show its button, and how people get an account with it. */
export function NewProviderUse({ label, provider, picked, onPick, disabled }: {
  label: string
  provider: ReturnType<typeof useProviderForm>
  picked: string[]
  onPick: (clientIds: string[]) => void
  disabled: boolean
}) {
  const { t } = useTranslation()
  const { watch, setValue } = useFormContext<IdentityProviderFormData>()
  const { data, isLoading } = useClients({ page: 1, limit: PAGE_LIMIT, sort_by: "display_name", sort_order: "asc" })
  // Nobody signs in to a job or a service.
  const clients = (data?.rows ?? []).filter(({ client_type }) => client_type !== "m2m")
  const domains = provider.connectionSchema?.fields.filter(({ key }) => key === "email_domains") ?? []

  return (
    <>
      {isLoading ? (
        <ListSkeleton />
      ) : clients.length === 0 ? (
        <p className="rounded-lg border px-5 py-4 text-sm text-muted-foreground">{t("identityProviders.wizard.use.noApps")}</p>
      ) : (
        <PickList role="group" aria-label={t("identityProviders.wizard.use.apps")} className="max-h-80">
          {clients.map(({ client_id, display_name, name, logo_uri }) => (
            <PickRow
              key={client_id}
              selected={picked.includes(client_id)}
              onToggle={() => onPick(picked.includes(client_id) ? picked.filter((id) => id !== client_id) : [...picked, client_id])}
              title={display_name || name}
              leading={<ClientLogo logoUri={logo_uri} className="size-8 [&>svg]:size-4" />}
              disabled={disabled}
            />
          ))}
        </PickList>
      )}
      {domains.length > 0 && <ProviderConnectionFields fields={domains} disabled={disabled} />}
      <div className="divide-y rounded-lg border *:px-5 *:py-4">
        {provider.showConnection && (
          <FormSwitchField id="allow-jit-provisioning" label={t("identityProviders.wizard.use.jit")} description={t("identityProviders.wizard.use.jitDescription", { provider: label })} checked={Boolean(watch("allowJITProvisioning"))} onCheckedChange={(checked) => setValue("allowJITProvisioning", checked, { shouldDirty: true })} disabled={disabled} />
        )}
        <FormSwitchField id="allow-registration" label={t("identityProviders.wizard.use.registration", { provider: label })} description={t("identityProviders.wizard.use.registrationDescription")} checked={Boolean(watch("allowRegistration"))} onCheckedChange={(checked) => setValue("allowRegistration", checked, { shouldDirty: true })} disabled={disabled} />
      </div>
    </>
  )
}
