import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, Play, Pause, Ban, Eraser, type LucideIcon } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateUserStatus, useDeleteUser, useCreateErasureRequest } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import type { User, UserStatus } from "@/services/api/users/types"

interface UserActionsProps {
  user: User
}

type StatusActionLabelKey = "users.actions.activate" | "users.actions.deactivate" | "users.actions.suspend"

interface StatusAction {
  status: UserStatus
  labelKey: StatusActionLabelKey
  descriptionKey:
    | "users.statusDialogs.activateInactive"
    | "users.statusDialogs.deactivate"
    | "users.statusDialogs.suspend"
    | "users.statusDialogs.activateSuspended"
    | "users.statusDialogs.activatePending"
  icon: LucideIcon
}

// Available status transitions per current status (exhaustive over UserStatus).
// The confirm dialog's title and button repeat the action's label.
const STATUS_ACTIONS: Record<UserStatus, StatusAction[]> = {
  inactive: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activateInactive", icon: Play },
  ],
  active: [
    { status: "inactive", labelKey: "users.actions.deactivate", descriptionKey: "users.statusDialogs.deactivate", icon: Pause },
    { status: "suspended", labelKey: "users.actions.suspend", descriptionKey: "users.statusDialogs.suspend", icon: Ban },
  ],
  suspended: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activateSuspended", icon: Play },
  ],
  pending: [
    { status: "active", labelKey: "users.actions.activate", descriptionKey: "users.statusDialogs.activatePending", icon: Play },
  ],
}

export function UserActions({ user }: UserActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const updateStatusMutation = useUpdateUserStatus()
  const deleteUserMutation = useDeleteUser()
  const erasureRequestMutation = useCreateErasureRequest()

  const changeStatus = async (status: UserStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ userId: user.user_id, data: { status } })
      showSuccess(t("users.toasts.statusUpdated", { status }))
    } catch (error) {
      showError(error)
    }
  }

  // A soft-deleted account can only be erased (GDPR Art. 17, UIX-021); the
  // server asks for step-up through the shared interceptor.
  if (user.deleted_at) {
    return (
      <RowActions
        items={[
          {
            key: "erasure",
            label: t("users.actions.requestErasure"),
            icon: Eraser,
            destructive: true,
            onSelect: async () => {
              try {
                await erasureRequestMutation.mutateAsync(user.user_id)
                showSuccess(t("users.toasts.erasureRequested"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("users.erasureDialog.title"),
              description: t("users.erasureDialog.description"),
              confirmText: t("users.erasureDialog.confirm"),
              destructive: true,
              itemName: user.fullname || user.username,
            },
          },
        ]}
      />
    )
  }

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("users.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/users/${user.user_id}`),
    },
    {
      key: "edit",
      label: t("users.actions.edit"),
      icon: Edit,
      onSelect: () => navigate(`/users/${user.user_id}/edit`),
    },
    // Indexed directly, an unrecognised status (backend ships a new one before
        // the frontend union is updated) yields undefined and .map throws — taking
        // down the entire Users table, not just this row. Siblings like
        // ServiceActions already use the tolerant form.
        ...(STATUS_ACTIONS[user.status] ?? []).map(
      (action): RowActionItem => ({
        key: `status-${action.status}`,
        label: t(action.labelKey),
        icon: action.icon,
        // Suspend/Deactivate lock the user out → destructive (red). Activate is
        // restorative → default.
        destructive: action.status !== "active",
        onSelect: () => changeStatus(action.status),
        confirm: {
          title: t(action.labelKey),
          description: t(action.descriptionKey),
          confirmText: t(action.labelKey),
        },
      }),
    ),
    {
      key: "delete",
      label: t("users.actions.delete"),
      icon: Trash2,
      destructive: true,
      separatorBefore: true,
      onSelect: async () => {
        try {
          await deleteUserMutation.mutateAsync(user.user_id)
          showSuccess(t("users.toasts.deleted"))
        } catch (error) {
          showError(error)
        }
      },
      confirm: {
        title: t("users.deleteDialog.title"),
        description: t("users.deleteDialog.description"),
        destructive: true,
        itemName: user.fullname || user.username,
      },
    },
  ]

  return <RowActions items={items} />
}
