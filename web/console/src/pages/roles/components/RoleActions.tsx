import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useDeleteRole, useUpdateRoleStatus } from "@/hooks/useRoles"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Role, RoleStatus } from "@/services/api/roles/types"
import { useStatusLabel } from "@/components/badges"

interface RoleActionsProps {
  role: Role
}

export function RoleActions({ role }: RoleActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const updateStatusMutation = useUpdateRoleStatus()
  const deleteRoleMutation = useDeleteRole()
  // The menu offers only what the caller's role can do; the server refuses the rest (UIX-233).
  const mayUpdate = useCan("role:update")
  const mayDelete = useCan("role:delete")

  const changeStatus = async (status: RoleStatus) => {
    try {
      await updateStatusMutation.mutateAsync({ roleId: role.role_id, data: { status } })
      showSuccess(t("roles.toasts.statusUpdated", { status: statusLabel(status) }))
    } catch (error) {
      showError(error)
    }
  }

  // Availability mirrors the backend rules: system roles can't change status or
  // be deleted; the default (registration) role can't be deactivated or deleted.
  const isActive = role.status === "active"
  const canActivate = mayUpdate && !role.is_system && !isActive
  const canDeactivate = mayUpdate && !role.is_system && isActive && !role.is_default
  const canDelete = mayDelete && !role.is_system && !role.is_default

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("roles.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/roles/${role.role_id}`),
    },
    ...(mayUpdate
      ? [
          {
            key: "edit",
            label: t("roles.actions.edit"),
            icon: Edit,
            onSelect: () => navigate(`/roles/${role.role_id}/edit`),
          } satisfies RowActionItem,
        ]
      : []),
    ...(canActivate
      ? [
          {
            key: "activate",
            label: t("roles.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("roles.activateDialog.title"),
              description: t("roles.activateDialog.description"),
              confirmText: t("roles.activateDialog.confirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDeactivate
      ? [
          {
            key: "deactivate",
            label: t("roles.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("roles.deactivateDialog.title"),
              description: t("roles.deactivateDialog.description"),
              confirmText: t("roles.deactivateDialog.confirm"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canDelete
      ? [
          {
            key: "delete",
            label: t("roles.actions.delete"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: async () => {
              try {
                await deleteRoleMutation.mutateAsync(role.role_id)
                showSuccess(t("roles.toasts.deleted"))
              } catch (error) {
                showError(error)
              }
            },
            confirm: {
              title: t("roles.deleteDialog.title"),
              description: t("roles.deleteDialog.description"),
              destructive: true,
              itemName: role.name,
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
