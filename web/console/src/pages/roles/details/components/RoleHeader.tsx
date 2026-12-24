import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, Trash2, MoreVertical, Shield, CalendarDays, Play, Pause } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { useDeleteRole, useUpdateRoleStatus } from "@/hooks/useRoles"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { Role, RoleStatus } from "@/services/api/roles/types"
import { useStatusLabel } from "@/components/badges"

interface RoleHeaderProps {
  role: Role
  roleId: string
}

export function RoleHeader({ role, roleId }: RoleHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteRoleMutation = useDeleteRole()
  const updateStatusMutation = useUpdateRoleStatus()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<{ status: RoleStatus; title: string; description: string } | null>(null)

  const handleDelete = async () => {
    try {
      await deleteRoleMutation.mutateAsync(roleId)
      showSuccess(t("roles.toasts.deleted"))
      navigate(`/roles`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ roleId, data: { status: statusAction.status } })
      showSuccess(t("roles.toasts.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system roles can't be edited, change
  // status, or be deleted; the default (registration) role can't be deactivated
  // or deleted. System roles hide the whole actions block — matching ApiHeader,
  // PolicyHeader, and ServiceHeader — rather than offering an Edit button that
  // only ever opens a permanently disabled form.
  const isActive = role.status === "active"
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const mayUpdate = useCan("role:update")
  const mayDelete = useCan("role:delete")
  const canActivate = mayUpdate && !isActive
  const canDeactivate = mayUpdate && isActive && !role.is_default
  const canDelete = mayDelete && !role.is_default
  const hasMenu = canActivate || canDeactivate || canDelete

  const attributes: DetailAttribute[] = [
    {
      icon: Shield,
      label: t("roles.header.type"),
      value: role.is_system ? t("roles.header.systemRole") : t("roles.header.customRole"),
    },
    ...(role.is_default
      ? [{ icon: Shield, label: t("roles.header.default"), value: t("roles.header.defaultValue") } satisfies DetailAttribute]
      : []),
    {
      icon: CalendarDays,
      label: t("roles.header.created"),
      value: formatDateTime(role.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("roles.header.lastUpdated"),
      value: formatDateTime(role.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Shield className="size-6" />
          </div>
        }
        title={role.name}
        badge={<StatusBadge status={role.status} />}
        subtitle={role.description}
        attributes={attributes}
        actions={
          !role.is_system && (
            <>
              {mayUpdate && (
                <Button
                  variant="outline"
                  size="sm"
                  className="h-9 gap-2"
                  onClick={() =>
                    navigate(`/roles/${roleId}/edit`, {
                      state: { from: `/roles/${roleId}`, backLabel: t("roles.details.backToRoleDetails") },
                    })
                  }
                >
                  <Edit className="size-4" />
                  {t("roles.header.edit")}
                </Button>
              )}
              {hasMenu && (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                      <span className="sr-only">{t("common.actions.openActions")}</span>
                      <MoreVertical className="size-4" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    {canActivate && (
                      <DropdownMenuItem
                        onClick={() =>
                          setStatusAction({
                            status: "active",
                            title: t("roles.activateDialog.title"),
                            description: t("roles.activateDialog.descriptionAgain"),
                          })
                        }
                      >
                        <Play className="mr-2 size-4" />
                        {t("roles.actions.activate")}
                      </DropdownMenuItem>
                    )}
                    {canDeactivate && (
                      <DropdownMenuItem
                        onClick={() =>
                          setStatusAction({
                            status: "inactive",
                            title: t("roles.deactivateDialog.title"),
                            description: t("roles.deactivateDialog.description"),
                          })
                        }
                        className="text-destructive focus:text-destructive"
                      >
                        <Pause className="mr-2 size-4" />
                        {t("roles.actions.deactivate")}
                      </DropdownMenuItem>
                    )}
                    {canDelete && (
                      <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          onClick={() => setShowDeleteDialog(true)}
                          className="text-destructive focus:text-destructive"
                        >
                          <Trash2 className="mr-2 size-4" />
                          {t("roles.actions.delete")}
                        </DropdownMenuItem>
                      </>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </>
          )
        }
      />

      <ConfirmationDialog
        open={!!statusAction}
        onOpenChange={(open) => { if (!open) setStatusAction(null) }}
        onConfirm={handleStatusChange}
        title={statusAction?.title ?? ""}
        description={statusAction?.description ?? ""}
        variant={statusAction?.status === "inactive" ? "destructive" : "default"}
        confirmText={statusAction?.status === "active" ? t("roles.activateDialog.confirm") : t("roles.deactivateDialog.confirm")}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("roles.deleteDialog.title")}
        description={t("roles.deleteDialog.description")}
        itemName={role.name}
        isDeleting={deleteRoleMutation.isPending}
      />
    </>
  )
}
