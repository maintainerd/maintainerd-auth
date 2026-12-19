import { useState } from "react"
import { Link } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Users, Mail, Plus, Trash2 } from "lucide-react"
import { Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { useUsers, useRemoveUserRole } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { AssignUsersToRoleDialog } from "./AssignUsersToRoleDialog"
import type { User } from "@/services/api/users/types"
import { type PaginationState } from "@tanstack/react-table"

interface RoleUsersProps {
  roleId: string
}

export function RoleUsers({ roleId }: RoleUsersProps) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const removeRoleMutation = useRemoveUserRole()
  // Assigning and removing a role is a user update on the server (UIX-233).
  const canManage = useCan("user:update")

  const [pagination, setPagination] = useState<PaginationState>({ pageIndex: 0, pageSize: 10 })
  const [isAddOpen, setIsAddOpen] = useState(false)

  const { data, isLoading, isError } = useUsers({
    role_id: roleId,
    page: pagination.pageIndex + 1,
    limit: pagination.pageSize,
    sort_by: "created_at",
    sort_order: "desc",
  })

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: data?.total_pages ?? 0,
  })

  const existingUserIds = data?.rows.map((u) => u.user_id) ?? []

  const removeUser = async (user: User) => {
    try {
      await removeRoleMutation.mutateAsync({ userId: user.user_id, roleId })
      showSuccess(t("roles.usersTab.removed", { name: user.fullname || user.username }))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("roles.usersTab.title")}
        description={t("roles.usersTab.description")}
        icon={Users}
        action={
          canManage ? (
            <Button onClick={() => setIsAddOpen(true)} size="sm">
              <Plus className="h-4 w-4 mr-2" />
              {t("roles.usersTab.add")}
            </Button>
          ) : undefined
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("roles.usersTab.loadFailed")}</p>
          )}

          {data && data.rows.length === 0 && (
            <EmptyState
              icon={Users}
              title={t("roles.usersTab.emptyTitle")}
              description={t("roles.usersTab.emptyDescription")}
            />
          )}

          {data && data.rows.length > 0 && data.rows.map((user: User) => {
            const actions: RowActionItem[] = !canManage ? [] : [
              {
                key: "remove",
                label: t("roles.usersTab.remove"),
                icon: Trash2,
                destructive: true,
                onSelect: () => removeUser(user),
                confirm: {
                  title: t("roles.usersTab.remove"),
                  description: t("roles.usersTab.removeDescription", { name: user.fullname || user.username }),
                  confirmText: t("common.actions.remove"),
                },
              },
            ]

            return (
              <div
                key={user.user_id}
                // The name link covers the whole row (stretched link), so the row is
                // one link and the menu is a sibling control, never nested (UIX-234).
                data-md-listing-item
                className="relative flex items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary text-sm font-semibold text-primary-foreground shadow-sm shadow-blue-500/20">
                    {(user.fullname || user.username).slice(0, 2).toUpperCase()}
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to={`/users/${user.user_id}`}
                        className="text-sm font-semibold after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-ring"
                      >
                        {user.fullname || user.username}
                      </Link>
                      <StatusBadge status={user.status} />
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="inline-flex items-center gap-1 font-mono">
                        @{user.username}
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <Mail className="size-3" />
                        {user.email}
                      </span>
                    </div>
                  </div>
                </div>
                <div className="relative z-10">
                  <RowActions items={actions} />
                </div>
              </div>
            )
          })}

          {data && data.total > 0 && (
            <div className="border-t pt-4">
              <DataTablePagination table={table} rowCount={data.total} />
            </div>
          )}
        </div>
      </InformationCard>

      <AssignUsersToRoleDialog
        open={isAddOpen}
        onOpenChange={setIsAddOpen}
        roleId={roleId}
        existingUserIds={existingUserIds}
      />
    </>
  )
}
