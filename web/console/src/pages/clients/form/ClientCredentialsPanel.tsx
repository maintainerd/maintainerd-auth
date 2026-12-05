import { AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { CopyableCode } from "@/components/inputs"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import type { ClientCredentialsResponse } from "@/services/api/clients/types"

/**
 * The one-time credentials shown after creating a confidential client
 * (UIX-003). The secret is unrecoverable, so the panel stays until the
 * operator confirms they stored it.
 */
export function ClientCredentialsPanel({
  credentials,
  uriSaveError,
  backTo,
  backLabel,
  onBack,
  onDone,
}: {
  credentials: ClientCredentialsResponse
  uriSaveError: string | null
  backTo: string
  backLabel: string
  onBack: () => void
  onDone: () => void
}) {
  const { t } = useTranslation()
  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={onBack}
          title={t("clients.credentialsPanel.title")}
          description={t("clients.credentialsPanel.description")}
        />

        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("clients.credentialsPanel.cardTitle")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-5">
            <Alert variant="destructive">
              <AlertCircle className="size-4" />
              <AlertDescription>
                {t("clients.credentialsPanel.onlyOnce")}
              </AlertDescription>
            </Alert>

            <div className="space-y-1">
              <Label>{t("clients.credentials.clientId")}</Label>
              <CopyableCode value={credentials.oauth_client_id} label={t("clients.credentials.clientId")} variant="block" />
            </div>
            <div className="space-y-1">
              <Label>{t("clients.credentialsPanel.clientSecret")}</Label>
              <CopyableCode
                value={credentials.client_secret}
                label={t("clients.credentialsPanel.clientSecret")}
                variant="block"
              />
            </div>

            {uriSaveError && (
              <Alert variant="destructive" role="alert">
                <AlertCircle className="size-4" />
                <AlertDescription>
                  {t("clients.credentialsPanel.uriSaveError", { error: uriSaveError })}
                </AlertDescription>
              </Alert>
            )}

            <div className="flex justify-end">
              <Button
                type="button"
                onClick={onDone}
              >
                {t("clients.credentialsPanel.done")}
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>
    </DetailsContainer>
  )
}
