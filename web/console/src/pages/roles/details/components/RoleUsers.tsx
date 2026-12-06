import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Users, Mail, Plus, Trash2 } from "lucide-react"
import { Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { useUsers, useRemoveUserRole } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { AssignUsersToRoleDialog } from "./AssignUsersToRoleDialog"
import type { User } from "@/services/api/users/types"
import { type PaginationState } from "@tanstack/react-table"

interface RoleUsersProps {
  roleId: string
}

export function RoleUsers({ roleId }: RoleUsersProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const removeRoleMutation = useRemoveUserRole()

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
          <Button onClick={() => setIsAddOpen(true)} size="sm">
            <Plus className="h-4 w-4 mr-2" />
            {t("roles.usersTab.add")}
          </Button>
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
            const actions: RowActionItem[] = [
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
                role="button"
                tabIndex={0}
                onClick={(e) => {
                  // Ignore clicks coming from the actions menu (its button and
                  // portaled items), so only the row body navigates.
                  const target = e.target as HTMLElement
                  if (!e.currentTarget.contains(target) || target.closest("button, a")) return
                  navigate(`/users/${user.user_id}`)
                }}
                onKeyDown={(e) => {
                  if (e.target !== e.currentTarget) return
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault()
                    navigate(`/users/${user.user_id}`)
                  }
                }}
                data-md-listing-item
                className="flex cursor-pointer items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary text-sm font-semibold text-primary-foreground shadow-sm shadow-blue-500/20">
                    {(user.fullname || user.username).slice(0, 2).toUpperCase()}
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-sm font-semibold">
                        {user.fullname || user.username}
                      </span>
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
                <RowActions items={actions} />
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
