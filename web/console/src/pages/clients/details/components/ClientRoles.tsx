import { useState } from "react"
import { Link, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Badge, Button, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { Shield, Calendar, Plus, Trash2, Eye } from "lucide-react"
import { formatDateTime } from "@/lib/format"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { DataTablePagination, RowActions, usePaginationTable, type RowActionItem } from "@/components/data-table"
import { useClientRoles, useRemoveClientRole } from "@/hooks/useClients"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Role } from "@/services/api/roles/types"
import { type PaginationState } from "@tanstack/react-table"
import { AssignClientRolesDialog } from "./AssignClientRolesDialog"

interface ClientRolesProps {
  clientId: string
}

export function ClientRoles({ clientId }: ClientRolesProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [pagination, setPagination] = useState<PaginationState>({
    pageIndex: 0,
    pageSize: 10,
  })
  const [assignDialogOpen, setAssignDialogOpen] = useState(false)

  const { showSuccess, showError } = useToast()
  const removeRoleMutation = useRemoveClientRole(clientId)
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const canAssign = useCan("client:role:create")
  const canRemove = useCan("client:role:delete")

  const { data, isLoading, isError } = useClientRoles(clientId)

  const clientRoles = data ?? []

  const paginatedRoles = clientRoles.slice(
    pagination.pageIndex * pagination.pageSize,
    (pagination.pageIndex + 1) * pagination.pageSize
  )

  const table = usePaginationTable({
    pagination,
    onPaginationChange: setPagination,
    pageCount: Math.ceil(clientRoles.length / pagination.pageSize) || 1,
  })

  const removeRole = async (role: Role) => {
    try {
      await removeRoleMutation.mutateAsync(role.role_id)
      showSuccess(t("clients.roles.removed", { name: role.name }))
    } catch (error) {
      showError(error)
    }
  }

  const roleActions = (role: Role): RowActionItem[] => [
    {
      key: "view",
      label: t("clients.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/roles/${role.role_id}`),
    },
    ...(canRemove
      ? [
          {
            key: "remove",
            label: t("clients.roles.removeLabel"),
            icon: Trash2,
            destructive: true,
            separatorBefore: true,
            onSelect: () => removeRole(role),
            confirm: {
              title: t("clients.roles.removeTitle"),
              description: t("clients.roles.removeDescription"),
              confirmText: t("common.actions.remove"),
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  const existingRoleIds = clientRoles.map(role => role.role_id)

  return (
    <>
      <InformationCard
        title={t("clients.roles.title")}
        description={t("clients.roles.description")}
        icon={Shield}
        action={
          canAssign ? (
            <Button size="sm" className="gap-2" onClick={() => setAssignDialogOpen(true)}>
              <Plus className="h-4 w-4" />
              {t("clients.roles.assign")}
            </Button>
          ) : undefined
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("clients.roles.loadError")}</p>
          )}

          {data && clientRoles.length === 0 && (
            <EmptyState
              icon={Shield}
              title={t("clients.roles.emptyTitle")}
              description={t("clients.roles.emptyDescription")}
            />
          )}

          {data && clientRoles.length > 0 && (
            <div className="space-y-3">
              {paginatedRoles.map((role) => (
                <div
                  key={role.role_id}
                  // The name link covers the whole row (stretched link), so the row is
                  // one link and the menu is a sibling control, never nested (UIX-234).
                  data-md-listing-item
                  className="relative flex items-start justify-between gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/50"
                >
                  <div className="flex items-start gap-3">
                    <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                      <Shield className="size-4" />
                    </div>
                      <div className="space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <Link
                            to={`/roles/${role.role_id}`}
                            className="text-sm font-medium after:absolute after:inset-0 focus-visible:outline-none focus-visible:after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-ring"
                          >
                            {role.name}
                          </Link>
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
                        <div className="flex items-center gap-1 text-xs text-muted-foreground">
                          <Calendar className="h-3 w-3" />
                          {t("clients.roles.added", { date: formatDateTime(role.created_at, "dateLong") })}
                        </div>
                      </div>
                  </div>
                  <div className="relative z-10">
                    <RowActions items={roleActions(role)} />
                  </div>
                </div>
              ))}
            </div>
          )}

          {data && clientRoles.length > 0 && (
            <div className="pt-4 border-t">
              <DataTablePagination table={table} rowCount={clientRoles.length} />
            </div>
          )}
        </div>
      </InformationCard>

      <AssignClientRolesDialog
        open={assignDialogOpen}
        onOpenChange={setAssignDialogOpen}
        clientId={clientId}
        existingRoleIds={existingRoleIds}
      />
    </>
  )
}
