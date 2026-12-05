import { useState } from "react"
import { format } from "date-fns"
import { CalendarClock } from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { ConfirmationDialog } from "@/components/dialog"
import { useCancelUserDeletion } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { User } from "@/services/api/users/types"

// A self-service deletion is pending (D1): the account is disabled and erased
// at deletion_scheduled_for unless someone cancels it first.
export function UserDeletionNotice({ user, userId }: { user: User; userId: string }) {
  const canCancel = useCan("user:update")
  const cancelMutation = useCancelUserDeletion()
  const { showSuccess, showError } = useToast()
  const [confirming, setConfirming] = useState(false)

  if (!user.deletion_scheduled_for) return null
  const when = format(new Date(user.deletion_scheduled_for), "PPp")

  const handleCancel = async () => {
    try {
      await cancelMutation.mutateAsync(userId)
      showSuccess("Account deletion cancelled")
      setConfirming(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <Alert variant="warning">
        <CalendarClock />
        <AlertTitle>Deletion scheduled for {when}</AlertTitle>
        <AlertDescription className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <span>
            The user asked to delete this account. It is disabled and will be erased then unless the deletion is
            cancelled.
          </span>
          {canCancel && (
            <Button variant="outline" size="sm" className="shrink-0" onClick={() => setConfirming(true)}>
              Cancel deletion
            </Button>
          )}
        </AlertDescription>
      </Alert>

      <ConfirmationDialog
        open={confirming}
        onOpenChange={setConfirming}
        onConfirm={handleCancel}
        title="Cancel Account Deletion"
        description="This cancels the pending deletion and re-enables the account. The user can sign in again."
        confirmText="Cancel deletion"
        isLoading={cancelMutation.isPending}
      />
    </>
  )
}
