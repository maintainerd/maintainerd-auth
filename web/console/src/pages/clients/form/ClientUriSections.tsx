import { Button, Card, CardContent, CardHeader } from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useFormContext } from "react-hook-form"
import { MetadataFieldEditor } from "@/components/inputs"
import { hasApplicationUris, type ClientTypeCapability } from "./clientTypeConfig"
import { UriListField, type UriEntry } from "./UriListField"
import type { ClientFormData } from "@/lib/validations"
import { useSetClientField, type ClientMetadataEditor } from "./useClientForm"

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
  const { watch } = useFormContext<ClientFormData>()
  const set = useSetClientField()
  // Add, remove and edit handlers for one repeatable URI list.
  const uriList = (name: "redirectUris" | "allowedLogoutUrls" | "corsAllowedOrigins") => {
    const items: UriEntry[] = watch(name)
    return {
      items,
      onAdd: () => set(name, [...items, { uri: "" }]),
      onRemove: (index: number) => set(name, items.filter((_, i) => i !== index)),
      onChange: (index: number, value: string) =>
        set(name, items.map((item, i) => (i === index ? { ...item, uri: value } : item))),
    }
  }
  const redirectUris = uriList("redirectUris")
  const allowedLogoutUrls = uriList("allowedLogoutUrls")
  const corsAllowedOrigins = uriList("corsAllowedOrigins")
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
              disabled={isSystemClient || isLoading}
              {...corsAllowedOrigins}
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
              onClick={metadata.add}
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
            fields={metadata.fields}
            error={metadata.error}
            disabled={isSystemClient || isLoading}
            onAdd={metadata.add}
            onUpdate={metadata.update}
            onRemove={metadata.remove}
          />
        </CardContent>
      </Card>
    </>
  )
}
