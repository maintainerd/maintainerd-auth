import { Button } from "@maintainerd/maintainerd-ui"
import { FormSection } from "@/components/form"
import { Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { MetadataFieldEditor } from "@/components/inputs"
import { hasApplicationUris, type ClientTypeCapability } from "./clientTypeConfig"
import { UriListField } from "./UriListField"
import { useClientUriList } from "./useClientUriList"
import type { ClientMetadataEditor } from "./useClientForm"

/** Application URIs, web origins and metadata cards of the client form (UIX-016). */
export function ClientUriSections({
  metadata,
  capability,
  isLoading,
  isSystemClient,
}: {
  metadata: ClientMetadataEditor
  capability: ClientTypeCapability
  isLoading: boolean
  isSystemClient: boolean
}) {
  const { t } = useTranslation()
  const uriList = useClientUriList()
  const redirectUris = uriList("redirectUris")
  const allowedLogoutUrls = uriList("allowedLogoutUrls")
  const corsAllowedOrigins = uriList("corsAllowedOrigins")
  const showUriCard = hasApplicationUris(capability)

  return (
    <>
      {/* Application URIs — only the lists relevant to this client type */}
      {showUriCard && (
        <FormSection title={t("clients.form.uris.title")} description={t("clients.form.uris.description")} contentClassName="space-y-6">
            {capability.showRedirectUris && (
              <UriListField
                label={t("clients.form.uris.redirect.label")}
                description={t("clients.form.uris.redirect.description")}
                placeholder={t("clients.form.uris.redirect.placeholder")}
                addLabel={t("clients.form.uris.redirect.add")}
                disabled={isSystemClient || isLoading}
                {...redirectUris}
              />
            )}

            {capability.showLogoutUrls && (
              <UriListField
                label={t("clients.form.uris.logout.label")}
                description={t("clients.form.uris.logout.description")}
                placeholder={t("clients.form.uris.logout.placeholder")}
                addLabel={t("clients.form.uris.logout.add")}
                disabled={isSystemClient || isLoading}
                {...allowedLogoutUrls}
              />
            )}
        </FormSection>
      )}

      {/* Extra web origins. Redirect URI origins are allowed by the server
          without being listed here. */}
      {capability.showCors && (
        <FormSection title={t("clients.form.origins.title")} description={t("clients.form.origins.description")} contentClassName="space-y-6">
            <UriListField
              label={t("clients.form.origins.label")}
              description={t("clients.form.origins.fieldDescription")}
              placeholder={t("clients.form.origins.placeholder")}
              addLabel={t("clients.form.origins.add")}
              disabled={isSystemClient || isLoading}
              {...corsAllowedOrigins}
            />
        </FormSection>
      )}

      <ClientMetadataSection metadata={metadata} disabled={isSystemClient || isLoading} />
    </>
  )
}

/** Extra keys an integrator keeps with the client. */
export function ClientMetadataSection({ metadata, disabled }: { metadata: ClientMetadataEditor; disabled: boolean }) {
  const { t } = useTranslation()
  return (
    <FormSection
      title={t("clients.form.metadata.title")}
      summary={t("clients.wizard.summary.metadata", { count: metadata.fields.filter((field) => field.key.trim()).length })}
      description={t("clients.form.metadata.description")}
      action={
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={metadata.add}
            disabled={disabled}
            className="h-9 shrink-0 gap-2"
          >
            <Plus className="size-4" />
            {t("clients.form.metadata.add")}
          </Button>
      }
    >
        <MetadataFieldEditor
          fields={metadata.fields}
          error={metadata.error}
          disabled={disabled}
          onAdd={metadata.add}
          onUpdate={metadata.update}
          onRemove={metadata.remove}
        />
    </FormSection>
  )
}
