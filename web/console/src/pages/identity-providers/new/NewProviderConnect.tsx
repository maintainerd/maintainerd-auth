import type { ReactNode } from "react"
import { ExternalLink } from "lucide-react"
import { useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { FoldedFormSections, FormInputField, FormSection } from "@/components/form"
import { CopyableCode, FormSlugField } from "@/components/inputs"
import { ProviderConfigFields, getPrefillIssuer, getProviderConfigSchema } from "@/components/provider-config"
import type { IdentityProviderFormData } from "@/lib/validations"
import type { IdentityProviderResponse, ProviderOption } from "@/services/api/identity-providers/types"
import { SamlServiceProviderCard } from "../details/components/SamlServiceProviderCard"
import { ProviderConnectionFields, ProviderTokenFields } from "../form/ProviderFields"
import type { useProviderForm } from "../form/useProviderForm"
import { PROVIDER_SITES } from "./providerSites"

const KEYS = ["provider_client_id", "provider_client_secret"]

/** Our address for the provider, and the provider's keys for us. */
export function NewProviderConnect({ draft, label, provider, disabled, opensMore }: {
  draft: IdentityProviderResponse
  label: string
  provider: ReturnType<typeof useProviderForm>
  disabled: boolean
  /** Something in the folded settings needs attention. */
  opensMore: boolean
}) {
  const { t } = useTranslation()
  const { register, watch, formState: { errors } } = useFormContext<IdentityProviderFormData>()
  const { selectedProvider, connectionSchema, providerConfig, supportsTokenFederation } = provider
  const isSaml = selectedProvider === "saml"
  const site = PROVIDER_SITES[selectedProvider as ProviderOption]
  const docsUrl = getProviderConfigSchema(selectedProvider)?.docsUrl
  // An issuer that is the same for everyone is filled in and only shown under "More settings".
  const isIssuerKnown = Boolean(getPrefillIssuer(selectedProvider))
  const fields = (connectionSchema?.fields ?? []).map((field) =>
    field.key === "provider_client_secret" ? { ...field, description: t("identityProviders.wizard.connect.secretDescription") } : field)
  const issuer = fields.filter(({ key }) => key === "issuer")

  return (
    <>
      <Todo number={1} title={isSaml ? t("identityProviders.wizard.connect.samlOurs") : t("identityProviders.wizard.connect.address", { provider: label })}>
        {isSaml ? (
          <SamlServiceProviderCard identifier={draft.identifier} />
        ) : (
          <>
            {draft.callback_url && <CopyableCode value={draft.callback_url} label={t("identityProviders.wizard.connect.addressLabel")} variant="block" />}
            <div className="flex flex-wrap gap-2.5">
              {site && <SiteLink href={site}>{t("identityProviders.wizard.connect.open", { provider: label })}</SiteLink>}
              {docsUrl && <SiteLink href={docsUrl}>{t("identityProviders.wizard.connect.docs")}</SiteLink>}
            </div>
          </>
        )}
      </Todo>

      <Todo number={2} title={isSaml ? t("identityProviders.wizard.connect.samlTheirs") : t("identityProviders.wizard.connect.keys", { provider: label })}>
        {isSaml ? (
          <ProviderConfigFields controller={providerConfig} disabled={disabled} />
        ) : (
          <ProviderConnectionFields fields={[...(isIssuerKnown ? [] : issuer), ...fields.filter(({ key }) => KEYS.includes(key))]} isRequired disabled={disabled} />
        )}
      </Todo>

      <section aria-labelledby="provider-more">
        <h3 id="provider-more" className="mb-2.5 text-sm font-semibold">{t("identityProviders.wizard.connect.more")}</h3>
        <FoldedFormSections opensAll={opensMore}>
          <FormSection title={t("identityProviders.wizard.connect.names")} summary={watch("displayName")} contentClassName="grid items-start gap-4 md:grid-cols-2">
            <FormInputField label={t("identityProviders.form.fields.displayName")} description={t("identityProviders.form.fields.displayNameHint")} error={errors.displayName?.message} disabled={disabled} required {...register("displayName")} />
            <FormSlugField label={t("identityProviders.form.fields.name")} description={t("identityProviders.form.fields.nameHint")} error={errors.name?.message} disabled={disabled} required {...register("name")} />
          </FormSection>
          {isIssuerKnown && issuer.length > 0 && (
            <FormSection title={t("identityProviders.wizard.connect.issuer")} summary={watch("issuer") ?? undefined}>
              <ProviderConnectionFields fields={issuer} isRequired disabled={disabled} />
            </FormSection>
          )}
          {!isSaml && (
            <FormSection title={t("components.providerConfig.title", { provider: label })}>
              <ProviderConfigFields controller={providerConfig} disabled={disabled} />
            </FormSection>
          )}
          {supportsTokenFederation && (
            <FormSection
              title={t("identityProviders.wizard.connect.tokens")}
              summary={watch("allowTokenFederation") || watch("allowTokenExchange") ? t("identityProviders.wizard.connect.tokensOn") : t("identityProviders.wizard.connect.tokensOff")}
            >
              <ProviderTokenFields disabled={disabled} />
            </FormSection>
          )}
        </FoldedFormSections>
      </section>

      <p className="text-[13px] text-muted-foreground">{t("identityProviders.wizard.connect.switchedOff", { provider: label })}</p>
    </>
  )
}

/** One of the two things to do, with its number. */
function Todo({ number, title, children }: { number: number; title: string; children: ReactNode }) {
  return (
    <section className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3.5">
      <span aria-hidden className="flex size-7 items-center justify-center rounded-full bg-tint text-[13px] font-semibold text-tint-foreground">{number}</span>
      <div className="space-y-3">
        <h3 className="pt-0.5 text-[15px] font-semibold">{title}</h3>
        {children}
      </div>
    </section>
  )
}

function SiteLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Button asChild variant="outline" size="sm" className="h-9 w-fit gap-2">
      <a href={href} target="_blank" rel="noreferrer noopener">
        <ExternalLink className="size-4" />
        {children}
      </a>
    </Button>
  )
}
