import { useState } from "react"
import { Key, Plus, Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@maintainerd/maintainerd-ui"
import { LoadFailed } from "@/components/LoadFailed"
import { FormInputField } from "@/components/form"
import { ListingItemCard, ListingItemIcon } from "@/components/details/ListingItemCard"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useMfaStatus, useRegisterPasskey, useDeletePasskey } from "@/hooks/useMfa"
import type { MFAWebAuthnKey } from "@/services/api/mfa"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton } from "./MfaShell"

export default function PasskeySetupPage() {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()

  const { data, isLoading, isError, refetch } = useMfaStatus({ retry: false })
  const keys = data?.webauthn_keys ?? []

  const [name, setName] = useState("")
  const [pendingDelete, setPendingDelete] = useState<MFAWebAuthnKey | null>(null)

  const registerMutation = useRegisterPasskey({
    onSuccess: (res) => {
      showSuccess(t("mfa.passkey.registered", { name: res.name }))
      setName("")
    },
    onError: (e) => showError(e),
  })

  const deleteMutation = useDeletePasskey({
    onSuccess: () => {
      showSuccess(t("mfa.passkey.removed"))
      setPendingDelete(null)
    },
    onError: (e) => { showError(e); setPendingDelete(null) },
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const register = useMutateOnce(registerMutation.mutateAsync)
  const remove = useMutateOnce(deleteMutation.mutateAsync)

  if (isLoading) {
    return <MFASetupShell><MfaSetupSkeleton /></MFASetupShell>
  }
  // Unread, every factor would look switched off.
  if (isError) {
    return <MFASetupShell><LoadFailed onRetry={() => void refetch()} /></MFASetupShell>
  }

  return (
    <MFASetupShell>
      <div className="space-y-6">
        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <ListingItemIcon className="size-10">
                <Key className="size-5 text-muted-foreground" />
              </ListingItemIcon>
              <div>
                <CardTitle className="text-base">{t("mfa.passkey.registerTitle")}</CardTitle>
                <CardDescription>{t("mfa.passkey.registerDescription")}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); void register(name.trim() || t("mfa.passkey.defaultName")) }}
            >
            <FormInputField
              id="key-name"
              label={t("mfa.passkey.nameLabel")}
              placeholder={t("mfa.passkey.namePlaceholder")}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <div className="flex justify-end">
              <Button type="submit" disabled={registerMutation.isPending}>
                <Plus className="mr-2 size-4" />
                {registerMutation.isPending ? t("mfa.passkey.waiting") : t("mfa.passkey.register")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("mfa.passkey.listTitle")}</CardTitle>
            <CardDescription>
              {keys.length > 0 ? t("mfa.passkey.listCount", { count: keys.length }) : t("mfa.passkey.listEmpty")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            {keys.length === 0 ? (
              <div className="flex flex-col items-center gap-2 py-8 text-center text-sm text-muted-foreground">
                <Key className="size-8 text-muted-foreground/40" />
                <p>{t("mfa.passkey.emptyHint")}</p>
              </div>
            ) : (
              <div className="space-y-2">
                {keys.map((key) => (
                  <ListingItemCard
                    key={key.credential_id}
                    icon={Key}
                    className="items-center p-3"
                    contentClassName="items-center"
                    action={(
                      <Button
                        variant="ghost"
                        size="icon"
                        className="size-10 text-destructive hover:text-destructive sm:size-8"
                        onClick={() => setPendingDelete(key)}
                        title={t("mfa.passkey.removeTitle")}
                        aria-label={t("mfa.passkey.removeLabel", { name: key.name || key.credential_id })}
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    )}
                  >
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">{key.name || t("mfa.passkey.unnamed")}</p>
                      {key.transport && <p className="text-xs capitalize text-muted-foreground">{key.transport}</p>}
                    </div>
                  </ListingItemCard>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      <ConfirmRemoveDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => { if (!open) setPendingDelete(null) }}
        onConfirm={() => { if (pendingDelete) void remove(pendingDelete.credential_id) }}
        title={t("mfa.passkey.removeTitle")}
        description={pendingDelete ? (pendingDelete.name ? t("mfa.passkey.removeDescription", { name: pendingDelete.name }) : t("mfa.passkey.removeDescriptionUnnamed")) : ""}
        isLoading={deleteMutation.isPending}
      />
    </MFASetupShell>
  )
}
