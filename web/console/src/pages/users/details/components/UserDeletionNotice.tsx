import { useState } from "react"
import { CalendarClock } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Alert, AlertDescription, AlertTitle, Button } from "@maintainerd/maintainerd-ui"
import { ConfirmationDialog } from "@/components/dialog"
import { useCancelUserDeletion, useCancelUserErasure, useUserErasure } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { User } from "@/services/api/users/types"

// The data of this user will be erased at a known time: the user asked for it
// (D1: the account is disabled until then), or an administrator did (the account
// still works). Both can be taken back until it starts.
export function UserDeletionNotice({ user, userId }: { user: User; userId: string }) {
  const { t } = useTranslation()
  const canCancel = useCan("user:update")
  const { data: erasure } = useUserErasure(userId)
  const cancelDeletion = useCancelUserDeletion()
  const cancelErasure = useCancelUserErasure()
  const { showSuccess, showError } = useToast()
  const [confirming, setConfirming] = useState(false)

  const byUser = Boolean(user.deletion_scheduled_for)
  const scheduledFor = user.deletion_scheduled_for ?? erasure?.scheduled_at
  if (!scheduledFor) return null
  const when = formatDateTime(scheduledFor, "dateTime")
  const cancelMutation = byUser ? cancelDeletion : cancelErasure
  const started = !byUser && erasure?.status !== "pending"

  const handleCancel = async () => {
    try {
      await cancelMutation.mutateAsync(userId)
      showSuccess(t(byUser ? "users.deletionNotice.cancelled" : "users.erasureNotice.cancelled"))
      setConfirming(false)
    } catch (error) {
      showError(error)
    }
  }

  const cancelLabel = t(byUser ? "users.deletionNotice.cancel" : "users.erasureNotice.cancel")
  return (
    <>
      <Alert variant="warning">
        <CalendarClock />
        <AlertTitle>{t(byUser ? "users.deletionNotice.title" : "users.erasureNotice.title", { when })}</AlertTitle>
        <AlertDescription className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <span>{t(byUser ? "users.deletionNotice.body" : "users.erasureNotice.body")}</span>
          {canCancel && !started && (
            <Button variant="outline" size="sm" className="shrink-0" onClick={() => setConfirming(true)}>
              {cancelLabel}
            </Button>
          )}
        </AlertDescription>
      </Alert>

      <ConfirmationDialog
        open={confirming}
        onOpenChange={setConfirming}
        onConfirm={handleCancel}
        title={t(byUser ? "users.deletionNotice.dialogTitle" : "users.erasureNotice.dialogTitle")}
        description={t(byUser ? "users.deletionNotice.dialogDescription" : "users.erasureNotice.dialogDescription")}
        confirmText={cancelLabel}
        isLoading={cancelMutation.isPending}
      />
    </>
  )
}
