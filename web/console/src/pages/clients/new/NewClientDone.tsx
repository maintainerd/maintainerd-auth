import { ExternalLink, TriangleAlert } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Alert, AlertDescription, Button } from "@maintainerd/maintainerd-ui"
import { useTenant } from "@/hooks/useTenant"
import { API_CONFIG } from "@/services/api/config"
import type { ClientCreateResponse } from "@/services/api/clients/types"
import { PasteIntoApp } from "../details/components/PasteIntoApp"

/** The values to put into the application, with the secret this one time. */
export function NewClientDone({ created: { client, credentials }, notSaved, redirectUri }: {
  created: ClientCreateResponse
  notSaved: string[]
  redirectUri?: string
}) {
  const { t } = useTranslation()
  const { identityUrl, issuer } = useTenant()
  const clientId = credentials?.oauth_client_id || client.identifier
  const secret = credentials?.client_secret || undefined
  const signInUrl = `${(identityUrl || API_CONFIG.IDENTITY_BASE_URL).replace(/\/$/, "")}/login?client_id=${encodeURIComponent(clientId ?? "")}`

  return (
    <>
      {secret && (
        <Alert variant="destructive">
          <TriangleAlert className="size-4" />
          <AlertDescription>{t("clients.credentialsPanel.onlyOnce")}</AlertDescription>
        </Alert>
      )}
      {notSaved.map((problem) => (
        <Alert key={problem} variant="destructive" role="alert">
          <TriangleAlert className="size-4" />
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
      ))}
      {clientId && <PasteIntoApp issuer={issuer || API_CONFIG.PUBLIC_BASE_URL} clientId={clientId} secret={secret} redirectUri={notSaved.length === 0 ? redirectUri : undefined} />}
      {clientId && client.client_type !== "m2m" && (
        <Button asChild variant="outline" className="w-fit gap-2">
          <a href={signInUrl} target="_blank" rel="noreferrer">
            <ExternalLink className="size-4" />
            {t("clients.wizard.done.seeSignIn")}
          </a>
        </Button>
      )}
    </>
  )
}

export function NewClientDoneFooter({ name, onAgain, onOpen }: { name: string; onAgain: () => void; onOpen: () => void }) {
  const { t } = useTranslation()
  return (
    <>
      <Button type="button" variant="link" className="px-0" onClick={onAgain}>{t("clients.wizard.done.again")}</Button>
      <Button type="button" onClick={onOpen}>{t("clients.wizard.done.open", { name })}</Button>
    </>
  )
}
