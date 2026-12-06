import { useState } from "react"
import { useTranslation } from "react-i18next"
import { useNavigate } from "react-router-dom"
import { Badge, Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { Shield, Calendar, Plus, Trash2, Eye } from "lucide-react"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { DataTablePagination, RowActions, usePaginationTable, type RowActionItem } from "@/components/data-table"
import { useUserRoles, useRemoveUserRole } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import type { UserRole } from "@/services/api/users/types"
import { type PaginationState } from "@tanstack/react-table"
import { AssignUserRolesDialog } from "./AssignUserRolesDialog"

interface UserRolesProps {
  userId: string
}

const formatAdded = (value: string) => formatDateTime(value, "dateLong")

export function UserRoles({ userId }: UserRolesProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })
  const [assignDialogOpen, setAssignDialogOpen] = useState(false)

  const { showSuccess, showError } = useToast()
  const removeRoleMutation = useRemoveUserRole()

  const { data, isLoading, isError } = useUserRoles(userId, {
    page: pagination.pageIndex + 1,
    limit: pagination.pageSize,
    sort_by: 'created_at',
    sort_order: 'desc',
  })

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: data?.total_pages ?? 0,
  })

  const removeRole = async (role: UserRole) => {
    try {
      await removeRoleMutation.mutateAsync({ userId, roleId: role.role_id })
      showSuccess(t("users.roles.removed", { name: role.name }))
    } catch (error) {
      showError(error)
    }
  }

  const roleActions = (role: UserRole): RowActionItem[] => [
    {
      key: "view",
      label: t("users.roles.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/roles/${role.role_id}`),
    },
    {
      key: "remove",
      label: t("users.roles.remove"),
      icon: Trash2,
      destructive: true,
      separatorBefore: true,
      onSelect: () => removeRole(role),
      confirm: {
        title: t("users.roles.removeTitle"),
        description: t("users.roles.removeDescription"),
        confirmText: t("common.actions.remove"),
      },
    },
  ]

  // Get existing role IDs for the assign dialog
  const existingRoleIds = data?.rows.map(role => role.role_id) || []

  return (
    <>
      <InformationCard
        title={t("users.roles.title")}
        description={t("users.roles.description")}
        icon={Shield}
        action={
          <Button size="sm" className="gap-2" onClick={() => setAssignDialogOpen(true)}>
            <Plus className="h-4 w-4" />
            {t("users.roles.assign")}
          </Button>
        }
      >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && (
          <p className="py-8 text-center text-sm text-destructive">{t("users.roles.loadFailed")}</p>
        )}

        {data && data.rows.length === 0 && (
          <EmptyState
            icon={Shield}
            title={t("users.roles.emptyTitle")}
            description={t("users.roles.emptyDescription")}
          />
        )}

        {data && data.rows.length > 0 && (
          <div className="space-y-3">
            {data.rows.map((role: UserRole) => (
              <div
                data-md-listing-item
                key={role.role_id}
                role="button"
                tabIndex={0}
                onClick={(e) => {
                  // Ignore clicks coming from the actions menu (its button and
                  // portaled items), so only the row body navigates.
                  const target = e.target as HTMLElement
                  if (!e.currentTarget.contains(target) || target.closest("button, a")) return
                  navigate(`/roles/${role.role_id}`)
                }}
                onKeyDown={(e) => {
                  if (e.target !== e.currentTarget) return
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault()
                    navigate(`/roles/${role.role_id}`)
                  }
                }}
                className="flex cursor-pointer items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
              >
                <div className="flex items-start gap-3">
                  <div data-md-listing-icon className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <Shield className="size-4" />
                  </div>
                  <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-sm font-medium">{role.name}</p>
                      {role.status && <StatusBadge status={role.status} />}
                      {role.is_system && (
                        <Badge variant="secondary" className="text-xs">
                          {t("common.labels.system")}
                        </Badge>
                      )}
                      {role.is_default && (
                        <Badge variant="outline" className="text-xs">
                          {t("common.labels.default")}
                        </Badge>
                      )}
                    </div>
                    <p className="text-sm text-muted-foreground">{role.description}</p>
                    <div data-md-listing-meta className="flex items-center gap-1 text-xs text-muted-foreground">
                      <Calendar className="h-3 w-3" />
                      {t("users.roles.added", { date: formatAdded(role.created_at) })}
                    </div>
                  </div>
                </div>
                <RowActions items={roleActions(role)} />
              </div>
            ))}
          </div>
        )}

        {/* Pagination controls */}
        {data && data.total > 0 && (
          <div className="pt-4 border-t">
            <DataTablePagination table={table} rowCount={data.total} />
          </div>
        )}
      </div>
    </InformationCard>

      {/* Assign Roles Dialog */}
      <AssignUserRolesDialog
        open={assignDialogOpen}
        onOpenChange={setAssignDialogOpen}
        userId={userId}
        existingRoleIds={existingRoleIds}
      />
    </>
  )
}
