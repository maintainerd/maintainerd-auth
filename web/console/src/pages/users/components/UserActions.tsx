import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, Eraser } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateUserStatus, useDeleteUser, useCreateErasureRequest } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useAuth } from "@/hooks/useAuth"
import { useUserAccess } from "@/hooks/useAccess"
import { useStatusLabel } from "@/components/badges"
import { STATUS_ACTIONS } from "./userStatusActions"
import type { User, UserStatus } from "@/services/api/users/types"

interface UserActionsProps {
  user: User
}

export function UserActions({ user }: UserActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const updateStatusMutation = useUpdateUserStatus()
  const deleteUserMutation = useDeleteUser()
  const erasureRequestMutation = useCreateErasureRequest()
  const { canUpdate, canDelete } = useUserAccess(user.user_id)
  const statusLabel = useStatusLabel()
  // The server refuses self-deletion (IDP-037); say so instead of offering it.
  const isSelf = useAuth().account?.user_id === user.user_id

  const changeStatus = async (status: UserStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ userId: user.user_id, data: { status } })
      showSuccess(t("users.toasts.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // A soft-deleted account can only be erased (GDPR Art. 17, UIX-021); the
  // server asks for step-up through the shared interceptor.
  if (user.deleted_at) {
    // Without user:delete a deleted row has no action left; the menu goes too.
    if (!canDelete) return null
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
    ...(canUpdate
      ? [
          {
            key: "edit",
            label: t("users.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/users/${user.user_id}/edit`),
          },
        ]
      : []),
    // Indexed directly, an unrecognised status (backend ships a new one before
        // the frontend union is updated) yields undefined and .map throws — taking
        // down the entire Users table, not just this row. Siblings like
        // ServiceActions already use the tolerant form.
        ...(canUpdate ? (STATUS_ACTIONS[user.status] ?? []) : []).map(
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
    ...(canDelete ? [{
      key: "delete",
      label: t("users.actions.delete"),
      icon: Trash2,
      destructive: true,
      separatorBefore: true,
      disabledHint: isSelf ? t("users.actions.deleteSelfHint") : undefined,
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
    } satisfies RowActionItem] : []),
  ]

  return <RowActions items={items} />
}
