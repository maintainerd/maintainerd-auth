import { useState } from "react"
import { CalendarClock } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { ConfirmationDialog } from "@/components/dialog"
import { useCancelUserDeletion } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { User } from "@/services/api/users/types"

// A self-service deletion is pending (D1): the account is disabled and erased
// at deletion_scheduled_for unless someone cancels it first.
export function UserDeletionNotice({ user, userId }: { user: User; userId: string }) {
  const { t } = useTranslation()
  const canCancel = useCan("user:update")
  const cancelMutation = useCancelUserDeletion()
  const { showSuccess, showError } = useToast()
  const [confirming, setConfirming] = useState(false)

  if (!user.deletion_scheduled_for) return null
  const when = formatDateTime(user.deletion_scheduled_for, "dateTime")

  const handleCancel = async () => {
    try {
      await cancelMutation.mutateAsync(userId)
      showSuccess(t("users.deletionNotice.cancelled"))
      setConfirming(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <Alert variant="warning">
        <CalendarClock />
        <AlertTitle>{t("users.deletionNotice.title", { when })}</AlertTitle>
        <AlertDescription className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <span>{t("users.deletionNotice.body")}</span>
          {canCancel && (
            <Button variant="outline" size="sm" className="shrink-0" onClick={() => setConfirming(true)}>
              {t("users.deletionNotice.cancel")}
            </Button>
          )}
        </AlertDescription>
      </Alert>

      <ConfirmationDialog
        open={confirming}
        onOpenChange={setConfirming}
        onConfirm={handleCancel}
        title={t("users.deletionNotice.dialogTitle")}
        description={t("users.deletionNotice.dialogDescription")}
        confirmText={t("users.deletionNotice.cancel")}
        isLoading={cancelMutation.isPending}
      />
    </>
  )
}
