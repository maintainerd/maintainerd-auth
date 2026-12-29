import { useState } from "react"
import { KeyRound, RefreshCw, RotateCcw, CircleOff } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Badge, Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { EmptyState, ListingItemCard, ListingItemMeta } from "@/components/details"
import { useToast } from "@/hooks/useToast"
import { useMarkSigningKeyCompromised, useRetireSigningKey, useRotateSigningKey, useSigningKeys } from "@/hooks/useSigningKeys"
import { formatDateTime } from "@/lib/format"
import type { SigningKey } from "@/services/api/signing-keys"

// Other replicas pick up a key-set change on their next sync, so every success
// message ends by saying so.

const formatCreated = (value: string) => formatDateTime(value, "dateTime")
const formatExpires = (value: string) => formatDateTime(value, "date")

/**
 * The token signing key set (UIX-006): rotate, retire and mark compromised.
 * Root tenant only, `security:rotate-keys`; every write goes through step-up.
 * The backend decides; this page explains each effect before it happens.
 */
export function SigningKeysPanel() {
  const { t } = useTranslation()
  const { data: keys, isLoading, isError } = useSigningKeys()
  const rotate = useRotateSigningKey()
  const retire = useRetireSigningKey()
  const compromise = useMarkSigningKeyCompromised()
  const { showSuccess, showError } = useToast()
  const [confirmRotate, setConfirmRotate] = useState(false)
  const [retiring, setRetiring] = useState<SigningKey | null>(null)
  const [compromising, setCompromising] = useState<SigningKey | null>(null)

  const run = async (action: () => Promise<unknown>, done: string, close: () => void) => {
    try {
      await action()
      showSuccess(done)
      close()
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("security.signingKeys.title")}
        description={t("security.signingKeys.description")}
        icon={KeyRound}
      >
        <div className="space-y-4">
          <div className="flex justify-end">
            <Button size="sm" className="gap-2" onClick={() => setConfirmRotate(true)}>
              <RefreshCw className="size-4" />
              {t("security.signingKeys.rotateKey")}
            </Button>
          </div>
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}
          {isError && <EmptyState icon={KeyRound} title={t("security.signingKeys.loadFailedTitle")} description={t("security.signingKeys.loadFailedDescription")} />}
          {keys?.length === 0 && <EmptyState icon={KeyRound} title={t("security.signingKeys.emptyTitle")} description={t("security.signingKeys.emptyDescription")} />}
          <div className="space-y-2">
            {keys?.map((key) => (
              <ListingItemCard
                key={key.kid}
                icon={KeyRound}
                className="flex-col sm:flex-row"
                action={
                  <div className="flex flex-wrap gap-2">
                    {/* The backend refuses to retire the signer: rotate first. */}
                    {!key.signing && (
                      <Button variant="outline" size="sm" onClick={() => setRetiring(key)}>
                        {t("security.signingKeys.retire")}
                      </Button>
                    )}
                    <Button variant="destructive" size="sm" onClick={() => setCompromising(key)}>
                      {t("security.signingKeys.markCompromised")}
                    </Button>
                  </div>
                }
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="font-mono text-sm font-medium">{key.kid}</p>
                    <Badge variant="secondary" className={key.signing ? "border-transparent bg-[var(--md-icon-container-bg,var(--tint))] text-xs text-[var(--md-icon-container-text,var(--tint-foreground))]" : "text-xs"}>
                      {key.signing ? t("security.signingKeys.signing") : t("security.signingKeys.verifying")}
                    </Badge>
                  </div>
                  <ListingItemMeta>
                    <span>{key.algorithm}</span>
                    <span>{t("security.signingKeys.created", { date: formatCreated(key.created_at) })}</span>
                    {key.expires_at && <span>{t("security.signingKeys.expires", { date: formatExpires(key.expires_at) })}</span>}
                  </ListingItemMeta>
                </div>
              </ListingItemCard>
            ))}
          </div>
        </div>
      </InformationCard>

      <ConfirmationDialog
        open={confirmRotate}
        onOpenChange={setConfirmRotate}
        icon={RotateCcw}
        title={t("security.signingKeys.rotateDialog.title")}
        description={t("security.signingKeys.rotateDialog.description")}
        confirmText={t("security.signingKeys.rotateKey")}
        isLoading={rotate.isPending}
        onConfirm={() => run(() => rotate.mutateAsync(), t("security.signingKeys.toast.rotated"), () => setConfirmRotate(false))}
      />

      <ConfirmationDialog
        open={!!retiring}
        onOpenChange={(open) => { if (!open) setRetiring(null) }}
        icon={CircleOff}
        title={t("security.signingKeys.retireDialog.title")}
        description={t("security.signingKeys.retireDialog.description", { kid: retiring?.kid ?? t("security.signingKeys.retireDialog.thisKey") })}
        confirmText={t("security.signingKeys.retireDialog.confirm")}
        variant="destructive"
        isLoading={retire.isPending}
        onConfirm={async () => { if (retiring) await run(() => retire.mutateAsync(retiring.kid), t("security.signingKeys.toast.retired"), () => setRetiring(null)) }}
      />

      <DeleteConfirmationDialog
        open={!!compromising}
        onOpenChange={(open) => { if (!open) setCompromising(null) }}
        title={t("security.signingKeys.compromiseDialog.title")}
        description={t("security.signingKeys.compromiseDialog.description")}
        confirmationText={
          compromising?.signing
            ? t("security.signingKeys.compromiseDialog.signingNote")
            : t("security.signingKeys.compromiseDialog.otherNote")
        }
        itemName={compromising?.kid ?? ""}
        confirmLabel={t("security.signingKeys.markCompromised")}
        isDeleting={compromise.isPending}
        onConfirm={async () => { if (compromising) await run(() => compromise.mutateAsync(compromising.kid), t("security.signingKeys.toast.disowned"), () => setCompromising(null)) }}
      />
    </>
  )
}
