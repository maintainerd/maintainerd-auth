import { Controller, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FoldedFormSections, FormSection, FormSelectField, WizardSummary } from "@/components/form"
import { useBrandings } from "@/hooks/useBranding"
import type { ClientFormData } from "@/lib/validations"
import type { ClientType } from "@/services/api/clients/types"
import { ClientOAuthSections } from "../form/ClientOAuthSections"
import { ClientMetadataSection } from "../form/ClientUriSections"
import type { ClientTypeCapability } from "../form/clientTypeConfig"
import type { ClientMetadataEditor } from "../form/useClientForm"

/** What was filled in, and every other setting under it with its recommended value. */
export function NewClientCheck({ typeName, capability, metadata, opensAdvanced, disabled, onChange }: {
  typeName: string
  capability: ClientTypeCapability
  metadata: ClientMetadataEditor
  opensAdvanced: boolean
  disabled: boolean
  onChange: (step: number) => void
}) {
  const { t } = useTranslation()
  const { control, watch } = useFormContext<ClientFormData>()
  const values = watch()
  const { data: brandings } = useBrandings()
  const theme = brandings?.find(({ branding_id }) => branding_id === values.brandingId)
  const list = (items: { uri: string }[]) => items.map(({ uri }) => uri.trim()).filter(Boolean)
  const addresses = (items: { uri: string }[]) => list(items).map((uri) => <span key={uri} className="block font-mono text-[13px] font-normal">{uri}</span>)
  const status = values.status === "active" ? t("clients.form.statusActive") : t("clients.form.statusInactive")

  return (
    <>
      <WizardSummary
        onChange={onChange}
        rows={[
          { label: t("clients.wizard.check.type"), value: typeName, step: 0 },
          { label: t("clients.wizard.check.name"), value: <>{values.displayName} <span className="ml-1 font-mono text-[13px] font-normal text-muted-foreground">{values.name}</span></>, step: 1 },
          ...(values.domain ? [{ label: t("clients.header.domain"), value: values.domain, step: 1 }] : []),
          ...(theme ? [{ label: t("clients.wizard.about.look"), value: theme.name, step: 1 }] : []),
          ...(capability.interactive
            ? [
                { label: t("clients.wizard.signIn.redirect"), value: list(values.redirectUris).length > 0 ? addresses(values.redirectUris) : <span className="font-normal text-destructive">{t("clients.wizard.check.noRedirect")}</span>, step: 2 },
                ...(list(values.allowedLogoutUrls).length > 0 ? [{ label: t("clients.wizard.signIn.logout"), value: addresses(values.allowedLogoutUrls), step: 2 }] : []),
                ...(capability.showCors && list(values.corsAllowedOrigins).length > 0 ? [{ label: t("clients.wizard.signIn.origin"), value: addresses(values.corsAllowedOrigins), step: 2 }] : []),
                { label: t("clients.wizard.check.registration"), value: values.allowRegistration ? t("clients.wizard.check.registrationOn") : t("clients.wizard.check.registrationOff"), step: 2 },
                ...(values.allowMagicLink ? [{ label: t("clients.wizard.check.magicLink"), value: t("clients.wizard.summary.on"), step: 2 }] : []),
              ]
            : [{ label: t("clients.form.oauth.scopes"), value: values.allowedScopes, step: 2 }]),
        ]}
      />

      <section aria-labelledby="client-advanced">
        <div className="mb-2.5 flex flex-wrap items-baseline justify-between gap-x-4">
          <h3 id="client-advanced" className="text-sm font-semibold">{t("clients.wizard.check.advanced")}</h3>
          <p className="text-[13px] text-muted-foreground">{t("clients.wizard.check.advancedDescription")}</p>
        </div>
        <FoldedFormSections opensAll={opensAdvanced}>
          <ClientOAuthSections capability={capability} clientType={values.clientType as ClientType} isLoading={disabled} isSystemClient={false} isShort />
          <FormSection title={t("clients.form.statusLabel")} summary={status}>
            <Controller
              name="status"
              control={control}
              render={({ field }) => (
                <FormSelectField
                  label={t("clients.form.statusLabel")}
                  options={[{ value: "active", label: t("clients.form.statusActive") }, { value: "inactive", label: t("clients.form.statusInactive") }]}
                  value={field.value}
                  onValueChange={field.onChange}
                  disabled={disabled}
                />
              )}
            />
          </FormSection>
          <ClientMetadataSection metadata={metadata} disabled={disabled} />
        </FoldedFormSections>
      </section>
    </>
  )
}
