import { useState } from "react"
import { Trans, useTranslation } from "react-i18next"
import { Copy, KeyRound, RotateCcw, ShieldAlert } from "lucide-react"
import { Button, Alert, AlertDescription, cn } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { formatDateTime } from "@/lib/format"
import { ConfirmationDialog } from "@/components/dialog"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { CopyableCode } from "@/components/inputs"
import { authMethodRequiresSecret } from "@/lib/validations"
import { useRotateClientSecret } from "@/hooks/useClients"
import type { ClientResponse } from "@/services/api/clients/types"
import { PasteIntoApp } from "./PasteIntoApp"
import { useTenant } from "@/hooks/useTenant"
import { API_CONFIG } from "@/services/api/config"

interface ClientCredentialsProps {
  client: ClientResponse
}

export function ClientCredentials({ client }: ClientCredentialsProps) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const rotateSecretMutation = useRotateClientSecret()
  const [showRotateDialog, setShowRotateDialog] = useState(false)
  const [rotatedSecret, setRotatedSecret] = useState<string | null>(null)
  const [previousSecretExpiresAt, setPreviousSecretExpiresAt] = useState<string | null>(null)

  // Keyed off the auth method rather than the client type: a traditional client
  // using private_key_jwt has no shared secret, so a "Rotate Secret" button there
  // would mint a credential nothing authenticates with. Falls back to client type
  // when the method is absent from the response.
  const authMethod = client.token_endpoint_auth_method
  const shouldUseSecret = authMethod
    ? authMethodRequiresSecret(authMethod)
    : client.client_type === "traditional" || client.client_type === "m2m"
  // Rotating a system client's secret breaks the console or hosted login UI, which
  // are configured with the seeded value — the backend refuses it outright.
  const canRotate = useCan("client:secret:rotate") && shouldUseSecret && !client.is_system
  const credentialModel = shouldUseSecret ? t("clients.credentials.confidential") : t("clients.credentials.public")

  // ECO-002: one issuer serves every tenant, but each tenant logs in on its own
  // host. The tenant bootstrap knows that host; the env origin is the fallback.
  const { identityUrl: tenantIdentityUrl, issuer } = useTenant()
  const identityUrl = (tenantIdentityUrl || API_CONFIG.IDENTITY_BASE_URL || "").replace(/\/$/, "")
  const loginUrl =
    identityUrl && client.identifier
      ? `${identityUrl}/oauth/authorize?client_id=${encodeURIComponent(client.identifier)}`
      : null

  const showPaste = Boolean(issuer && client.identifier)

  const copy = async (value: string, successMessage: string) => {
    await navigator.clipboard.writeText(value)
    showSuccess(successMessage)
  }

  const rotateSecret = async () => {
    try {
      const result = await rotateSecretMutation.mutateAsync({
        clientId: client.client_id,
        data: { grace_period_hours: 24 },
      })
      setRotatedSecret(result.client_secret)
      setPreviousSecretExpiresAt(result.previous_secret_expires_at ?? null)
      showSuccess(t("clients.credentials.rotated"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <div className={cn("grid items-start gap-6", showPaste && "xl:grid-cols-[minmax(0,1fr)_23.25rem]")}>
        <InformationCard
          title={t("clients.credentials.title")}
          description={t("clients.credentials.description")}
          icon={KeyRound}
          action={
            canRotate ? (
              <Button size="sm" variant="outline" className="h-9 gap-2" onClick={() => setShowRotateDialog(true)}>
                <RotateCcw className="size-4" />
                {t("clients.credentials.rotate")}
              </Button>
            ) : undefined
          }
        >
          <div className="space-y-5">
            {loginUrl && (
              <div className="space-y-1">
                <p className="text-sm font-medium text-muted-foreground">
                  <Trans i18nKey="clients.credentials.loginUrlHeading" components={{ hint: <span className="font-normal" /> }} />
                </p>
                <CopyableCode value={loginUrl} label={t("clients.credentials.loginUrl")} variant="block" />
              </div>
            )}
            <div className={cn("grid gap-4", !showPaste && "md:grid-cols-2")}>
              {client.identifier && (
                <div className="space-y-1">
                  <p className="text-sm font-medium text-muted-foreground">
                    <Trans i18nKey="clients.credentials.clientIdHeading" components={{ hint: <span className="font-normal" /> }} />
                  </p>
                  <CopyableCode value={client.identifier} label={t("clients.credentials.clientId")} variant="block" />
                </div>
              )}
              <div className="space-y-1">
                <p className="text-sm font-medium text-muted-foreground">{t("clients.header.clientUuid")}</p>
                <div className="flex min-w-0 items-center gap-2">
                  <code className="min-w-0 flex-1 break-all rounded bg-muted px-2 py-1.5 font-mono text-sm">
                    {client.client_id}
                  </code>
                  <Button
                    variant="outline"
                    size="sm"
                    className="h-8 w-8 shrink-0 p-0"
                    onClick={() => copy(client.client_id, t("clients.credentials.clientUuidCopied"))}
                  >
                    <span className="sr-only">{t("clients.credentials.copyClientUuid")}</span>
                    <Copy className="size-4" />
                  </Button>
                </div>
              </div>
              <div className="space-y-1">
                <p className="text-sm font-medium text-muted-foreground">{t("clients.credentials.credentialModel")}</p>
                <p className="rounded bg-muted px-2 py-1.5 text-sm">{credentialModel}</p>
              </div>
            </div>

            {shouldUseSecret ? (
              <Alert>
                <ShieldAlert className="size-4" />
                <AlertDescription>
                  {t("clients.credentials.secretHashed")}
                </AlertDescription>
              </Alert>
            ) : (
              <Alert>
                <ShieldAlert className="size-4" />
                <AlertDescription>
                  {t("clients.credentials.publicNoSecret")}
                </AlertDescription>
              </Alert>
            )}

            {rotatedSecret && (
              <div className="space-y-2 rounded-md border border-warning/30 bg-warning-subtle p-4 text-warning-text">
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <div>
                    <p className="text-sm font-semibold">{t("clients.credentials.newSecret")}</p>
                    {previousSecretExpiresAt && (
                      <p className="text-xs">{t("clients.credentials.previousExpires", { date: formatDateTime(previousSecretExpiresAt, "dateTimeSeconds") })}</p>
                    )}
                  </div>
                  <Button variant="outline" size="sm" className="h-8 gap-2 bg-background" onClick={() => copy(rotatedSecret, t("clients.credentials.clientSecretCopied"))}>
                    <Copy className="size-4" />
                    {t("clients.credentials.copy")}
                  </Button>
                </div>
                <code className="block rounded-md bg-background px-3 py-2 font-mono text-sm break-all">
                  {rotatedSecret}
                </code>
              </div>
            )}
          </div>
        </InformationCard>
        {issuer && client.identifier && <PasteIntoApp issuer={issuer} clientId={client.identifier} hasSecret={shouldUseSecret} />}
      </div>

      <ConfirmationDialog
        open={showRotateDialog}
        onOpenChange={setShowRotateDialog}
        onConfirm={rotateSecret}
        icon={RotateCcw}
        title={t("clients.credentials.rotateDialog.title")}
        description={t("clients.credentials.rotateDialog.description")}
        confirmText={t("clients.credentials.rotate")}
        isLoading={rotateSecretMutation.isPending}
        showWarning
        warningMessage={t("clients.credentials.rotateDialog.warning")}
      />
    </>
  )
}
