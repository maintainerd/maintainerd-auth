import { useState } from "react"
import { useTranslation } from "react-i18next"
import { Key, List, Plus, Table2, Trash2 } from "lucide-react"
import { Button, ListSkeleton, SegmentedControl } from "@maintainerd/maintainerd-ui"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { SystemBadge } from "@/components/badges"
import { EmptyState } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { RolePermissionTable } from "./RolePermissionTable"
import { AddRolePermissionsDialog } from "./AddRolePermissionsDialog"
import { useAllRolePermissions, useRemoveRolePermission } from "@/hooks/useRoles"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { type PaginationState } from "@tanstack/react-table"

interface RolePermissionsTabProps {
  roleId: string
}

export function RolePermissionsTab({ roleId }: RolePermissionsTabProps) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({ pageIndex: 0, pageSize: 10 })
  const [isAddOpen, setIsAddOpen] = useState(false)

  const [view, setView] = useState<"table" | "list">("table")
  const { data: permissions, isLoading, isError } = useAllRolePermissions(roleId)
  const pageRows = permissions?.slice(pagination.pageIndex * pagination.pageSize, (pagination.pageIndex + 1) * pagination.pageSize) ?? []
  const apiCount = new Set(permissions?.map((permission) => permission.api?.api_id)).size
  const removePermissionMutation = useRemoveRolePermission()
  const { showSuccess, showError } = useToast()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const canAdd = useCan("role:permission:create")
  const canRemove = useCan("role:permission:delete")

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: Math.ceil((permissions?.length ?? 0) / pagination.pageSize),
  })

  const existingPermissionIds = permissions?.map((p) => p.permission_id) ?? []

  const removePermission = async (permissionId: string) => {
    try {
      await removePermissionMutation.mutateAsync({ roleId, permissionId })
      showSuccess(t("roles.permissionsTab.removed"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("roles.permissionsTab.title")}
        description={permissions?.length
          ? t("roles.permissionsTab.summary", { count: permissions.length, apis: apiCount })
          : t("roles.permissionsTab.description")}
        action={
          <div className="flex flex-wrap items-center gap-2.5">
            {Boolean(permissions?.length) && (
              <SegmentedControl
                label={t("roles.permissionsTab.view")}
                value={view}
                onChange={setView}
                options={[
                  { value: "table", label: t("roles.permissionsTab.table"), icon: Table2 },
                  { value: "list", label: t("roles.permissionsTab.list"), icon: List },
                ]}
              />
            )}
            {canAdd && (
              <Button onClick={() => setIsAddOpen(true)} size="sm" className="h-9">
                <Plus className="h-4 w-4 mr-2" />
                {t("roles.permissionsTab.add")}
              </Button>
            )}
          </div>
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("roles.permissionsTab.loadFailed")}</p>
          )}

          {permissions?.length === 0 && (
            <EmptyState
              icon={Key}
              title={t("roles.permissionsTab.emptyTitle")}
              description={t("roles.permissionsTab.emptyDescription")}
            />
          )}

          {view === "table" && permissions && permissions.length > 0 && <RolePermissionTable permissions={permissions} />}

          {view === "list" && pageRows.length > 0 && (
            <div className="space-y-3">
              {pageRows.map((permission) => {
                const actions: RowActionItem[] = !canRemove ? [] : [
                  {
                    key: "remove",
                    label: t("roles.permissionsTab.remove"),
                    icon: Trash2,
                    destructive: true,
                    onSelect: () => removePermission(permission.permission_id),
                    confirm: {
                      title: t("roles.permissionsTab.remove"),
                      description: t("roles.permissionsTab.removeDescription", { name: permission.name }),
                      confirmText: t("common.actions.remove"),
                    },
                  },
                ]

                return (
                  <div
                    key={permission.permission_id}
                    data-md-listing-item
                    className="flex items-start justify-between gap-3 rounded-lg border p-4"
                  >
                    <div className="flex min-w-0 items-start gap-3">
                      <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                        <Key className="size-4" />
                      </div>
                      <div className="min-w-0 space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-mono text-sm font-medium">{permission.name}</span>
                          <SystemBadge isSystem={permission.is_system} />
                        </div>
                        <p className="text-sm text-muted-foreground">{permission.description}</p>
                        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                          {permission.api && (
                            <span>{t("roles.permissionsTab.api", { name: permission.api.display_name })}</span>
                          )}
                          <span>{t("roles.permissionsTab.created", { date: formatDateTime(permission.created_at, "date") })}</span>
                        </div>
                      </div>
                    </div>
                    <RowActions items={actions} />
                  </div>
                )
              })}
            </div>
          )}

          {view === "list" && permissions && permissions.length > 0 && (
            <div className="border-t pt-4">
              <DataTablePagination table={table} rowCount={permissions.length} />
            </div>
          )}
        </div>
      </InformationCard>

      <AddRolePermissionsDialog
        open={isAddOpen}
        onOpenChange={setIsAddOpen}
        roleId={roleId}
        existingPermissionIds={existingPermissionIds}
      />
    </>
  )
}
