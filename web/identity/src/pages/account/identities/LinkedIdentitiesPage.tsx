import { useEffect, useRef, useState } from "react"
import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Link2, Trash2, Plus } from "lucide-react"
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { SettingsCard } from "@/components/card"
import { ListingItemCard } from "@/components/details"
import AccountLayout from "@/components/layout/AccountLayout"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { resolvePublicAuthContext } from "@/utils/clientContext"
import {
  useCompleteIdentityLink,
  useLinkableConnections,
  useLinkedIdentities,
  useStartIdentityLink,
  useUnlinkIdentity,
} from "@/hooks/useLinkedIdentities"
import type { LinkedIdentity } from "@/services/api/account"
import type { OAuthConnection } from "@/services/api/oauth/types"

/**
 * The built-in provider: the user's username/password identity ON this app.
 * It is created at registration, it is what the account logs in with, and the
 * API refuses to unlink it — so the list must not offer to either.
 */
const BUILTIN_PROVIDER = "maintainerd"

function isBuiltinIdentity(identity: LinkedIdentity): boolean {
  return identity.provider === BUILTIN_PROVIDER || identity.is_default === true
}

/** The operator-configured display name, falling back to the provider key. */
function providerName(identity: LinkedIdentity, connections?: OAuthConnection[]): string {
  const configured = connections?.find((c) => c.provider === identity.provider)?.display_name
  if (configured) return configured
  return identity.provider.charAt(0).toUpperCase() + identity.provider.slice(1)
}

export default function LinkedIdentitiesPage() {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()
  const [searchParams, setSearchParams] = useSearchParams()
  const completedRef = useRef(false)
  const [addOpen, setAddOpen] = useState(false)

  // Same resolver the login page uses, so the provider list shown here is the
  // one this surface actually offers.
  const clientId = resolvePublicAuthContext().clientId ?? ""

  const { data: identities = [], isLoading, isError } = useLinkedIdentities()

  // The providers this tenant actually offers (configured in the console).
  // Presenting the real list is the point: a user cannot be expected to know a
  // provider's internal identifier, let alone obtain an id_token for it by hand.
  const { data: connections } = useLinkableConnections(clientId)

  const startMut = useStartIdentityLink({
    // Full navigation, not a router push: we are leaving for the provider.
    onSuccess: (data) => { window.location.assign(data.authorization_url) },
    onError: (err) => showError(err, t("mfa.identities.startFailed")),
  })

  const completeMut = useCompleteIdentityLink({
    onSuccess: () => showSuccess(t("mfa.identities.connected")),
    onError: (err) => showError(err, t("mfa.identities.connectFailed")),
  })

  const unlinkMut = useUnlinkIdentity({
    onSuccess: () => showSuccess(t("mfa.identities.disconnected")),
    onError: (err) => showError(err, t("mfa.identities.disconnectFailed")),
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const unlink = useMutateOnce(unlinkMut.mutateAsync)
  const startLink = useMutateOnce(startMut.mutateAsync)

  // Returning from the provider. Strip code/state from the URL immediately so a
  // reload or a shared link cannot replay them, and guard against React strict
  // mode invoking this twice.
  const code = searchParams.get("code")
  const state = searchParams.get("state")
  const providerError = searchParams.get("error")

  useEffect(() => {
    if (completedRef.current) return
    if (providerError) {
      completedRef.current = true
      showError(new Error(searchParams.get("error_description") || providerError))
      setSearchParams({}, { replace: true })
      return
    }
    if (!code || !state) return
    completedRef.current = true
    setSearchParams({}, { replace: true })
    completeMut.mutate({ state, code })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [code, state, providerError])

  // The API refuses to disconnect the last external account of a user who has
  // no password (it would lock them out), so say so before they try.
  const externalCount = identities.filter((i: LinkedIdentity) => !isBuiltinIdentity(i)).length

  const linkedProviders = new Set(identities.map((i: LinkedIdentity) => i.provider))
  const available = (connections?.connections ?? []).filter(
    (c: OAuthConnection) => !linkedProviders.has(c.provider),
  )

  return (
    <AccountLayout title={t("mfa.identities.title")}>
      <SettingsCard
        title={t("mfa.identities.cardTitle")}
        description={t("mfa.identities.cardDescription")}
        icon={Link2}
        action={
          <Button variant="outline" size="sm" onClick={() => setAddOpen(true)}>
            <Plus className="size-4" />
            {t("mfa.identities.add")}
          </Button>
        }
        contentClassName="space-y-3"
      >
        {isLoading && <ListSkeleton rows={2} label={t("components.listSkeleton.loading")} />}
        {isError && (
          <p className="py-6 text-center text-sm text-destructive">
            {t("mfa.identities.loadError")}
          </p>
        )}
        {!isLoading && !isError && identities.length === 0 && (
          <p className="py-6 text-center text-sm text-muted-foreground">
            {t("mfa.identities.empty")}
          </p>
        )}
        {identities.map((identity: LinkedIdentity) => {
          const builtin = isBuiltinIdentity(identity)
          const name = providerName(identity, connections?.connections)
          const detail = identity.email || identity.name || (builtin ? t("mfa.identities.builtinDetail") : identity.sub)
          return (
            <ListingItemCard
              key={identity.identity_id}
              icon={Link2}
              action={
                builtin ? (
                  <span className="shrink-0 rounded-full border px-2 py-0.5 text-xs text-muted-foreground">
                    {t("mfa.identities.builtin")}
                  </span>
                ) : (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="size-10 text-destructive hover:text-destructive sm:size-8"
                    aria-label={t("mfa.identities.disconnect", { name })}
                    disabled={unlinkMut.isPending}
                    onClick={() => void unlink(identity.identity_id)}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                )
              }
            >
              <p className="text-sm font-medium">{name}</p>
              <p className="break-all text-xs text-muted-foreground">{detail}</p>
              {!builtin && externalCount === 1 && (
                <p className="mt-1 text-xs text-muted-foreground">
                  {t("mfa.identities.onlyAccountWarning")}
                </p>
              )}
            </ListingItemCard>
          )
        })}
      </SettingsCard>

      <Dialog open={addOpen} onOpenChange={setAddOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("mfa.identities.addTitle")}</DialogTitle>
            <DialogDescription>
              {t("mfa.identities.addDescription")}
            </DialogDescription>
          </DialogHeader>
          <div className="grid grid-cols-1 gap-2">
            {available.length === 0 ? (
              <p className="py-6 text-center text-sm text-muted-foreground">
                {connections?.connections?.length
                  ? t("mfa.identities.allConnected")
                  : t("mfa.identities.noneEnabled")}
              </p>
            ) : (
              available.map((connection: OAuthConnection) => (
                <Button
                  key={connection.identifier}
                  variant="outline"
                  className="h-11 w-full justify-start gap-2"
                  disabled={startMut.isPending}
                  onClick={() => {
                    setAddOpen(false)
                    void startLink(connection.identifier)
                  }}
                >
                  <Link2 className="size-4 shrink-0" />
                  <span className="truncate">
                    {startMut.isPending && startMut.variables === connection.identifier
                      ? t("mfa.identities.redirecting")
                      : t("mfa.identities.connect", { name: connection.display_name })}
                  </span>
                </Button>
              ))
            )}
          </div>
        </DialogContent>
      </Dialog>
    </AccountLayout>
  )
}
