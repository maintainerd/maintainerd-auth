import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { MetadataFieldEditor } from "@/components/inputs"
import { hasApplicationUris, type ClientTypeCapability } from "./clientTypeConfig"
import { UriListField } from "./UriListField"
import type { ClientFormState } from "./useClientFormState"

/** Application URIs, web origins and metadata cards of the client form (UIX-016). */
export function ClientUriSections({
  state,
  capability,
  isLoading,
  isSystemClient,
}: {
  state: ClientFormState
  capability: ClientTypeCapability
  isLoading: boolean
  isSystemClient: boolean
}) {
  const { t } = useTranslation()
  const {
    redirectUris,
    allowedLogoutUrls,
    corsAllowedOrigins,
    markDirty,
    customFields,
    metadataError,
    addCustomField,
    removeCustomField,
    updateCustomField,
    redirectUriHandlers,
    allowedLogoutHandlers,
    corsOriginHandlers,
  } = state
  const showUriCard = hasApplicationUris(capability)

  return (
    <>
      {/* Application URIs — only the lists relevant to this client type */}
      {showUriCard && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("clients.form.uris.title")}</CardTitle>
            <p className="text-sm text-muted-foreground">
              {t("clients.form.uris.description")}
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            {capability.showRedirectUris && (
              <UriListField
                label={t("clients.form.uris.redirect.label")}
                description={t("clients.form.uris.redirect.description")}
                placeholder={t("clients.form.uris.redirect.placeholder")}
                addLabel={t("clients.form.uris.redirect.add")}
                items={redirectUris}
                disabled={isSystemClient || isLoading}
                {...redirectUriHandlers}
              />
            )}

            {capability.showLogoutUrls && (
              <UriListField
                label={t("clients.form.uris.logout.label")}
                description={t("clients.form.uris.logout.description")}
                placeholder={t("clients.form.uris.logout.placeholder")}
                addLabel={t("clients.form.uris.logout.add")}
                items={allowedLogoutUrls}
                disabled={isSystemClient || isLoading}
                {...allowedLogoutHandlers}
              />
            )}
          </CardContent>
        </Card>
      )}

      {/* Extra web origins. Redirect URI origins are allowed by the server
          without being listed here. */}
      {capability.showCors && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("clients.form.origins.title")}</CardTitle>
            <p className="text-sm text-muted-foreground">
              {t("clients.form.origins.description")}
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            <UriListField
              label={t("clients.form.origins.label")}
              description={t("clients.form.origins.fieldDescription")}
              placeholder={t("clients.form.origins.placeholder")}
              addLabel={t("clients.form.origins.add")}
              items={corsAllowedOrigins}
              disabled={isSystemClient || isLoading}
              {...corsOriginHandlers}
            />
          </CardContent>
        </Card>
      )}

      {/* Metadata */}
      <Card>
        <CardHeader>
          <div className="flex items-start justify-between gap-4">
            <div>
              <CardTitle className="text-base">{t("clients.form.metadata.title")}</CardTitle>
              <p className="text-sm text-muted-foreground mt-1.5">
                {t("clients.form.metadata.description")}
              </p>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => { markDirty(); addCustomField() }}
              disabled={isSystemClient || isLoading}
              className="h-9 shrink-0 gap-2"
            >
              <Plus className="size-4" />
              {t("clients.form.metadata.add")}
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <MetadataFieldEditor
            fields={customFields}
            error={metadataError}
            disabled={isSystemClient || isLoading}
            onAdd={() => { markDirty(); addCustomField() }}
            onUpdate={(id, key, value) => { markDirty(); updateCustomField(id, key, value) }}
            onRemove={(id) => { markDirty(); removeCustomField(id) }}
          />
        </CardContent>
      </Card>
    </>
  )
}
