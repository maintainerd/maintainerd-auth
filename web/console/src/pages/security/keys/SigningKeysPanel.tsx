import { useState } from "react"
import { KeyRound, RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { InformationCard } from "@/components/card"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { EmptyState, ListSkeleton, ListingItemCard, ListingItemMeta } from "@/components/details"
import { useToast } from "@/hooks/useToast"
import { useMarkSigningKeyCompromised, useRetireSigningKey, useRotateSigningKey, useSigningKeys } from "@/hooks/useSigningKeys"
import { safeFormat } from "@/lib/formatDate"
import type { SigningKey } from "@/services/api/signing-keys"

// Other replicas pick up a key-set change on their next sync.
const SYNC_NOTE = "Other servers apply the change within about a minute."

/**
 * The token signing key set (UIX-006): rotate, retire and mark compromised.
 * Root tenant only, `security:rotate-keys`; every write goes through step-up.
 * The backend decides; this page explains each effect before it happens.
 */
export function SigningKeysPanel() {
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
      showSuccess(`${done} ${SYNC_NOTE}`)
      close()
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title="Signing Keys"
        description="The keys every relying party trusts for this deployment's tokens."
        icon={KeyRound}
      >
        <div className="space-y-4">
          <div className="flex justify-end">
            <Button size="sm" className="gap-2" onClick={() => setConfirmRotate(true)}>
              <RefreshCw className="size-4" />
              Rotate key
            </Button>
          </div>
          {isLoading && <ListSkeleton />}
          {isError && <EmptyState icon={KeyRound} title="Couldn't load the signing keys" description="Try again in a moment." />}
          {keys?.length === 0 && <EmptyState icon={KeyRound} title="No active keys" description="Rotate to mint a signing key." />}
          <div className="space-y-2">
            {keys?.map((key) => (
              <ListingItemCard
                key={key.kid}
                icon={KeyRound}
                action={
                  <div className="flex gap-2">
                    {/* The backend refuses to retire the signer: rotate first. */}
                    {!key.signing && (
                      <Button variant="outline" size="sm" onClick={() => setRetiring(key)}>
                        Retire
                      </Button>
                    )}
                    <Button variant="destructive" size="sm" onClick={() => setCompromising(key)}>
                      Mark compromised
                    </Button>
                  </div>
                }
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="font-mono text-sm font-medium">{key.kid}</p>
                    <Badge variant={key.signing ? "default" : "secondary"} className="text-xs">
                      {key.signing ? "Signing" : "Verifying"}
                    </Badge>
                  </div>
                  <ListingItemMeta>
                    <span>{key.algorithm}</span>
                    <span>Created {safeFormat(key.created_at, "PP p")}</span>
                    {key.expires_at && <span>Expires {safeFormat(key.expires_at, "PP")}</span>}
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
        title="Rotate the signing key"
        description="A new key signs tokens from now on. The current key keeps verifying the tokens it already signed."
        confirmText="Rotate key"
        isLoading={rotate.isPending}
        onConfirm={() => run(() => rotate.mutateAsync(), "Signing key rotated.", () => setConfirmRotate(false))}
      />

      <ConfirmationDialog
        open={!!retiring}
        onOpenChange={(open) => { if (!open) setRetiring(null) }}
        title="Retire this key"
        description={`Tokens signed by ${retiring?.kid ?? "this key"} stop verifying, and it is no longer published.`}
        confirmText="Retire key"
        variant="destructive"
        isLoading={retire.isPending}
        onConfirm={async () => { if (retiring) await run(() => retire.mutateAsync(retiring.kid), "Key retired.", () => setRetiring(null)) }}
      />

      <DeleteConfirmationDialog
        open={!!compromising}
        onOpenChange={(open) => { if (!open) setCompromising(null) }}
        title="Mark key compromised"
        description="This key stops signing and verifying everywhere, and every token it signed becomes invalid."
        confirmationText={
          compromising?.signing
            ? "It is the signing key, so a new key is rotated in at once."
            : "Use this only for a key that may have leaked."
        }
        itemName={compromising?.kid ?? ""}
        confirmLabel="Mark compromised"
        isDeleting={compromise.isPending}
        onConfirm={async () => { if (compromising) await run(() => compromise.mutateAsync(compromising.kid), "Key disowned.", () => setCompromising(null)) }}
      />
    </>
  )
}
