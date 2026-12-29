import { Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import type { RowActionItem } from "@/components/data-table"
import { useRevokeAllUserSessions, useRevokeUserSession } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { UserSession } from "@/services/api/users/types"

/** Signing a user out of one device or all of them: the Sessions tab and the Overview offer the same. */
export function useSessionActions(userId: string) {
  const { t } = useTranslation()
  const mayUpdate = useCan("user:update")
  const { showSuccess, showError } = useToast()
  const revokeMutation = useRevokeUserSession()
  const revokeAllMutation = useRevokeAllUserSessions()

  const handleRevokeAll = async () => {
    try {
      await revokeAllMutation.mutateAsync(userId)
      showSuccess(t("users.sessions.allRevoked"))
    } catch (error) {
      showError(error)
    }
  }

  const revokeAllActions: RowActionItem[] = !mayUpdate ? [] : [
    {
      key: "revoke-all",
      label: t("users.sessions.revokeAll"),
      icon: Trash2,
      destructive: true,
      onSelect: handleRevokeAll,
      confirm: {
        title: t("users.sessions.revokeAllTitle"),
        description: t("users.sessions.revokeAllDescription"),
        confirmText: t("users.sessions.revokeAllConfirm"),
      },
    },
  ]

  const revokeSession = async (session: UserSession) => {
    try {
      await revokeMutation.mutateAsync({ userId, sessionId: session.session_id })
      showSuccess(t("users.sessions.revoked"))
    } catch (error) {
      showError(error)
    }
  }

  const sessionActions = (session: UserSession): RowActionItem[] => !mayUpdate ? [] : [
    {
      key: "revoke",
      label: t("users.sessions.revoke"),
      icon: Trash2,
      destructive: true,
      onSelect: () => revokeSession(session),
      confirm: {
        title: t("users.sessions.revoke"),
        description: t("users.sessions.revokeDescription"),
        confirmText: t("users.sessions.revokeConfirm"),
      },
    },
  ]

  return { revokeAllActions, sessionActions }
}
