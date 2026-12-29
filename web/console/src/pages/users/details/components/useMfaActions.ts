import { ShieldOff } from "lucide-react"
import { useTranslation } from "react-i18next"
import type { RowActionItem } from "@/components/data-table"
import { useResetUserMfa, useResetUserMfaMethod } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { USER_MFA_RESET } from "@/lib/access"
import { useToast } from "@/hooks/useToast"
import type { UserMfaMethod } from "@/services/api/users"

/** What an administrator can do with a user's second factors: the MFA tab and the Overview offer the same. */
export function useMfaActions(userId: string) {
  const { t } = useTranslation()
  const mayReset = useCan(USER_MFA_RESET)
  const { showSuccess, showError } = useToast()
  const resetMfaMutation = useResetUserMfa()
  const resetMethodMutation = useResetUserMfaMethod()

  const handleReset = async () => {
    try {
      await resetMfaMutation.mutateAsync(userId)
      showSuccess(t("users.mfa.resetAllDone"))
    } catch (error) {
      showError(error)
    }
  }

  const resetAllActions: RowActionItem[] = !mayReset ? [] : [
    {
      key: "reset-mfa",
      label: t("users.mfa.resetAll"),
      icon: ShieldOff,
      destructive: true,
      onSelect: handleReset,
      confirm: {
        title: t("users.mfa.resetAll"),
        description: t("users.mfa.resetAllDescription"),
        confirmText: t("users.mfa.resetAll"),
      },
    },
  ]

  // Per-method reset (e.g. wipe a lost phone's TOTP while leaving a passkey).
  // RowActions handles the confirmation step before this runs.
  const resetMethod = async (method: UserMfaMethod, label: string) => {
    try {
      await resetMethodMutation.mutateAsync({ userId, method })
      showSuccess(t("users.mfa.resetMethodDone", { method: label }))
    } catch (error) {
      showError(error)
    }
  }

  const resetAction = (method: UserMfaMethod, label: string): RowActionItem[] => !mayReset ? [] : [
    {
      key: "reset",
      label: t("users.mfa.resetMethod", { method: label }),
      icon: ShieldOff,
      destructive: true,
      onSelect: () => resetMethod(method, label),
      confirm: {
        title: t("users.mfa.resetMethod", { method: label }),
        description: t("users.mfa.resetMethodDescription", { method: label }),
        confirmText: t("users.mfa.resetMethodConfirm"),
      },
    },
  ]

  return { resetAllActions, resetAction }
}
