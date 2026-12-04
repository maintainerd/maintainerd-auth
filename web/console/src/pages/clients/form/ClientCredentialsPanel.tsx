import { AlertCircle } from "lucide-react"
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
  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={onBack}
          title="Client created"
          description="Store these credentials now — the secret cannot be retrieved again."
        />

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Client credentials</CardTitle>
          </CardHeader>
          <CardContent className="space-y-5">
            <Alert variant="destructive">
              <AlertCircle className="size-4" />
              <AlertDescription>
                This is the only time the client secret is shown. If you lose it you must rotate
                the secret, which invalidates the old one.
              </AlertDescription>
            </Alert>

            <div className="space-y-1">
              <Label>Client ID</Label>
              <CopyableCode value={credentials.oauth_client_id} label="Client ID" variant="block" />
            </div>
            <div className="space-y-1">
              <Label>Client secret</Label>
              <CopyableCode
                value={credentials.client_secret}
                label="Client secret"
                variant="block"
              />
            </div>

            {uriSaveError && (
              <Alert variant="destructive" role="alert">
                <AlertCircle className="size-4" />
                <AlertDescription>
                  The client was created, but its URIs were not saved: {uriSaveError}. Edit the
                  client to add them.
                </AlertDescription>
              </Alert>
            )}

            <div className="flex justify-end">
              <Button
                type="button"
                onClick={onDone}
              >
                I have stored these credentials
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>
    </DetailsContainer>
  )
}
