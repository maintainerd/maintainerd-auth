import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Plus } from "lucide-react"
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
            <CardTitle className="text-base">Application URIs</CardTitle>
            <p className="text-sm text-muted-foreground">
              Configure application URLs and endpoints.
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            {capability.showRedirectUris && (
              <UriListField
                label="Redirect URIs"
                description="URLs where users will be redirected after authentication. Their origins are allowed for cross-origin calls automatically."
                placeholder="https://your-app.com/callback"
                addLabel="Add Redirect URI"
                items={redirectUris}
                disabled={isSystemClient || isLoading}
                {...redirectUriHandlers}
              />
            )}

            {capability.showLogoutUrls && (
              <UriListField
                label="Allowed Logout URLs"
                description="URLs where users can be redirected after logout"
                placeholder="https://your-app.com/logout"
                addLabel="Add Logout URL"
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
            <CardTitle className="text-base">Allowed Web Origins</CardTitle>
            <p className="text-sm text-muted-foreground">
              The origins of your redirect URIs are allowed automatically. Add other origins only if the app calls the API from them.
            </p>
          </CardHeader>
          <CardContent className="space-y-6">
            <UriListField
              label="Additional Web Origins"
              description="Origins only, such as https://your-app.com (no path)"
              placeholder="https://your-app.com"
              addLabel="Add Origin"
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
              <CardTitle className="text-base">Metadata</CardTitle>
              <p className="text-sm text-muted-foreground mt-1.5">
                Add non-common provider or application fields that should be available to integrations.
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
              Add Field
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
