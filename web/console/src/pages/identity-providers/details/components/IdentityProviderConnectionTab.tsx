import { Info, KeyRound } from "lucide-react"
import { InformationCard } from "@/components/card"
import { CopyableCode } from "@/components/inputs"
import { Alert, AlertDescription } from "@maintainerd/maintainerd-ui"
import { getProviderConnectionSchema, PROVIDER_LABELS } from "@/components/provider-config"
import type { IdentityProviderDetail } from "@/services/api/identity-providers/types"
import { SamlServiceProviderCard } from "./SamlServiceProviderCard"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"
import { EMPTY_VALUE } from "@/lib/format"

interface IdentityProviderConnectionTabProps {
  provider: IdentityProviderDetail
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined || value === "") return ""
  if (Array.isArray(value)) return value.join(", ")
  if (Array.isArray(value)) return value.join(", ")
  if (typeof value === "object") return JSON.stringify(value)
  return String(value)
}

function connectionValue(provider: IdentityProviderDetail, key: string): unknown {
  switch (key) {
    case "issuer":
      return provider.issuer
    case "provider_client_id":
      return provider.provider_client_id
    case "allow_jit_provisioning":
      return provider.allow_jit_provisioning
        ? i18n.t("identityProviders.connection.jitEnabled")
        : i18n.t("identityProviders.connection.jitOff")
    case "email_domains":
      return provider.email_domains
    default:
      return ""
  }
}

/** True when this provider federates over SAML 2.0 rather than OIDC/OAuth2. */
function isSamlProvider(provider: IdentityProviderDetail): boolean {
  if (provider.is_system) return false
  return provider.provider === "saml" || provider.provider_type === "saml"
}

/**
 * Read-only mirror of the provider-aware section of the form: it renders the
 * top-level provider connection fields. Client secrets are intentionally absent
 * because the backend stores them write-only.
 *
 * SAML providers have no OIDC broker connection at all, so instead of the
 * issuer/client-id grid they get the service-provider card — the values the
 * upstream IdP needs from Maintainerd to complete the connection.
 */
export function IdentityProviderConnectionTab({ provider }: IdentityProviderConnectionTabProps) {
  const { t } = useTranslation()
  const isSaml = isSamlProvider(provider)
  const connectionSchema = provider.is_system || provider.provider_type === "system"
    ? undefined
    : getProviderConnectionSchema(provider.provider)
  const providerLabel = PROVIDER_LABELS[provider.provider] ?? provider.provider

  return (
    <div className="space-y-6">
      <InformationCard
        title={t("identityProviders.connection.title")}
        description={
          connectionSchema
            ? t("identityProviders.connection.brokerDescription", { provider: providerLabel })
            : isSaml
              ? t("identityProviders.connection.samlDescription", { provider: providerLabel })
              : t("identityProviders.connection.builtInDescription")
        }
        icon={KeyRound}
      >
        <div className="space-y-6">
          {connectionSchema && provider.callback_url && (
            <div className="space-y-2">
              <div className="space-y-0.5">
                <h3 className="text-sm font-semibold">{t("identityProviders.connection.callbackTitle")}</h3>
                <p className="text-sm text-muted-foreground">
                  {t("identityProviders.connection.callbackDescription", { provider: providerLabel })}
                </p>
              </div>
              <CopyableCode value={provider.callback_url} label={t("identityProviders.connection.callbackCopyLabel")} variant="block" />
            </div>
          )}

          {connectionSchema && (
            <div className="space-y-4">
              <div className="space-y-0.5">
                <h3 className="text-sm font-semibold">{t("identityProviders.connection.brokerTitle")}</h3>
                <p className="text-sm text-muted-foreground">{connectionSchema.summary}</p>
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                {connectionSchema.fields
                  .filter((field) => field.key !== "provider_client_secret")
                  .map((field) => {
                    const value = formatValue(connectionValue(provider, field.key))

                    return (
                      <div key={field.key} className="space-y-1">
                        <p className="text-sm font-medium text-muted-foreground">{field.label}</p>
                        {value ? (
                          <p className="break-all rounded bg-muted px-2 py-1.5 font-mono text-sm">
                            {value}
                          </p>
                        ) : (
                          <p className="text-sm text-muted-foreground">{EMPTY_VALUE}</p>
                        )}
                      </div>
                    )
                  })}
              </div>
            </div>
          )}

          {/* A SAML provider also has no connection schema, but calling it a
              system provider managed by Maintainerd was simply false — it is a
              tenant-configured enterprise connection whose inbound half lives
              on the Configuration tab. */}
          {!connectionSchema && isSaml && (
            <Alert>
              <Info className="h-4 w-4" />
              <AlertDescription>
                {t("identityProviders.connection.samlNote")}
              </AlertDescription>
            </Alert>
          )}

          {!connectionSchema && !isSaml && (
            <Alert>
              <Info className="h-4 w-4" />
              <AlertDescription>
                {t("identityProviders.connection.systemNote")}
              </AlertDescription>
            </Alert>
          )}
        </div>
      </InformationCard>

      {isSaml && <SamlServiceProviderCard identifier={provider.identifier} />}
    </div>
  )
}
