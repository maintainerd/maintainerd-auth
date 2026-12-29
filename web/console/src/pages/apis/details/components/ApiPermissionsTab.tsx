import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { Key, Plus, Edit, LayoutGrid, List, Trash2 } from "lucide-react"
import { Button, Input, ListSkeleton, SegmentedControl } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { SystemBadge, useStatusLabel } from "@/components/badges"
import { EmptyState, StatusBadge } from "@/components/details"
import { DataTablePagination, usePaginationTable, RowActions, type RowActionItem } from "@/components/data-table"
import { PermissionFormDialog } from "./PermissionFormDialog"
import { ApiPermissionGroups } from "./ApiPermissionGroups"
import { FilterPopover } from "@/components/data-table/FilterPopover"
import type { FilterGroup, ListingFilters } from "@/components/data-table/useServerDataTable"
import { useAllApiPermissions, useDeletePermission } from "@/hooks/usePermissions"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { type PaginationState } from "@tanstack/react-table"
import type { PermissionEntity } from "@/services/api/permissions/types"

interface ApiPermissionsTabProps {
  apiId: string
}

export function ApiPermissionsTab({ apiId }: ApiPermissionsTabProps) {
  const { t } = useTranslation()
  const [pagination, setPagination] = useState<PaginationState>({ pageIndex: 0, pageSize: 10 })
  const [isDialogOpen, setIsDialogOpen] = useState(false)
  const [editingPermission, setEditingPermission] = useState<PermissionEntity | null>(null)

  const [view, setView] = useState<"groups" | "list">("groups")
  const [search, setSearch] = useState("")
  const [filters, setFilters] = useState<ListingFilters>({})
  const { data: permissions, isLoading, isError } = useAllApiPermissions(apiId)

  const statusLabel = useStatusLabel()
  const filterGroups = useMemo<readonly FilterGroup[]>(() => [
    { key: "status", label: t("apis.permissionsTab.filterStatus"), options: ["active", "inactive"], optionLabel: statusLabel },
    {
      key: "type",
      label: t("apis.permissionsTab.filterType"),
      options: ["system", "regular"],
      optionLabel: (option) => t(option === "system" ? "apis.permissionsTab.typeSystem" : "apis.permissionsTab.typeRegular"),
    },
  ], [t, statusLabel])

  const matches = useMemo(() => {
    const words = search.trim().toLowerCase()
    return (permissions ?? []).filter((permission) =>
      (!words || `${permission.name} ${permission.description}`.toLowerCase().includes(words))
      && (!filters.status?.length || filters.status.includes(permission.status))
      && (!filters.type?.length || filters.type.includes(permission.is_system ? "system" : "regular")))
  }, [permissions, search, filters])
  const pageRows = matches.slice(pagination.pageIndex * pagination.pageSize, (pagination.pageIndex + 1) * pagination.pageSize)
  const toFirstPage = () => setPagination((current) => ({ ...current, pageIndex: 0 }))

  const deletePermissionMutation = useDeletePermission()
  const { showSuccess, showError } = useToast()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayCreate = useCan("permission:create")
  const mayUpdate = useCan("permission:update")
  const mayDelete = useCan("permission:delete")

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: Math.ceil(matches.length / pagination.pageSize),
  })

  const removePermission = async (permissionId: string) => {
    try {
      await deletePermissionMutation.mutateAsync(permissionId)
      showSuccess(t("apis.permissionsTab.deleted"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("apis.permissionsTab.title")}
        description={permissions?.length
          ? t("apis.permissionsTab.summary", { count: permissions.length })
          : t("apis.permissionsTab.description")}
        action={
          <div className="flex flex-wrap items-center gap-2.5">
            {Boolean(permissions?.length) && (
              <SegmentedControl
                label={t("apis.permissionsTab.view")}
                value={view}
                onChange={setView}
                options={[
                  { value: "groups", label: t("apis.permissionsTab.groups"), icon: LayoutGrid },
                  { value: "list", label: t("apis.permissionsTab.list"), icon: List },
                ]}
              />
            )}
            {mayCreate && (
              <Button size="sm" className="h-9 gap-2" onClick={() => { setEditingPermission(null); setIsDialogOpen(true) }}>
                <Plus className="h-4 w-4" />
                {t("apis.permissionsTab.add")}
              </Button>
            )}
          </div>
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("apis.permissionsTab.loadError")}</p>
          )}

          {Boolean(permissions?.length) && (
            <div className="flex items-center gap-2.5">
              <Input
                type="search"
                value={search}
                onChange={(event) => { setSearch(event.target.value); toFirstPage() }}
                placeholder={t("apis.permissionsTab.searchPlaceholder")}
                aria-label={t("apis.permissionsTab.searchPlaceholder")}
                className="min-w-0 bg-background sm:max-w-80"
              />
              <FilterPopover groups={filterGroups} filters={filters} onFiltersChange={(next) => { setFilters(next); toFirstPage() }} />
            </div>
          )}

          {Boolean(permissions?.length) && matches.length === 0 && (
            <EmptyState icon={Key} title={t("apis.permissionsTab.noMatches")} description={t("apis.permissionsTab.noMatchesHint")} />
          )}

          {view === "groups" && matches.length > 0 && (
            <ApiPermissionGroups
              permissions={matches}
              onEdit={mayUpdate ? (permission) => { setEditingPermission(permission); setIsDialogOpen(true) } : undefined}
            />
          )}

          {permissions?.length === 0 && (
            <EmptyState
              icon={Key}
              title={t("apis.permissionsTab.emptyTitle")}
              description={t("apis.permissionsTab.emptyDescription")}
            />
          )}

          {view === "list" && pageRows.length > 0 && (
            <div className="space-y-3">
              {pageRows.map((permission) => {
                const actions: RowActionItem[] = []

                if (mayUpdate && !permission.is_system) {
                  actions.push({
                    key: "edit",
                    label: t("apis.permissionsTab.edit"),
                    icon: Edit,
                    onSelect: () => {
                      setEditingPermission(permission)
                      setIsDialogOpen(true)
                    },
                  })
                }

                if (mayDelete && !permission.is_system) {
                  actions.push({
                    key: "remove",
                    label: t("apis.permissionsTab.delete"),
                    icon: Trash2,
                    destructive: true,
                    separatorBefore: actions.length > 0,
                    onSelect: () => removePermission(permission.permission_id),
                    // Permanent deletion (not a detach) → type-to-confirm.
                    confirm: {
                      title: t("apis.permissionsTab.delete"),
                      description: t("apis.permissionsTab.deleteDescription", { name: permission.name }),
                      destructive: true,
                      itemName: permission.name,
                    },
                  })
                }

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
                          <StatusBadge status={permission.status} />
                          <SystemBadge isSystem={permission.is_system} />
                        </div>
                        <p className="text-sm text-muted-foreground">{permission.description}</p>
                      </div>
                    </div>
                    {actions.length > 0 && <RowActions items={actions} />}
                  </div>
                )
              })}
            </div>
          )}

          {view === "list" && matches.length > 0 && (
            <div className="border-t pt-4">
              <DataTablePagination table={table} rowCount={matches.length} />
            </div>
          )}
        </div>
      </InformationCard>

      <PermissionFormDialog
        open={isDialogOpen}
        onOpenChange={(open) => {
          setIsDialogOpen(open)
          if (!open) setEditingPermission(null)
        }}
        apiId={apiId}
        permission={editingPermission || undefined}
      />
    </>
  )
}
