import { useState } from "react"
import { useTranslation } from "react-i18next"
import { ChevronDown, ChevronRight, Key, Plus, Server, Trash2 } from "lucide-react"
import { Button, Badge, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { SystemBadge } from "@/components/badges"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useClientApis, useRemoveClientApi, useRemoveClientApiPermission } from "@/hooks/useClients"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { AddClientApiDialog } from "./AddClientApiDialog"
import { AddClientApiPermissionsDialog } from "./AddClientApiPermissionsDialog"
import type { ClientApiAssociation } from "@/services/api/clients/types"

interface ClientApisProps {
  clientId: string
}

export function ClientApis({ clientId }: ClientApisProps) {
  const { t } = useTranslation()
  const [expandedApis, setExpandedApis] = useState<Set<string>>(new Set())
  const [addApiDialogOpen, setAddApiDialogOpen] = useState(false)
  const [addPermissionsDialog, setAddPermissionsDialog] = useState<{
    open: boolean
    apiId: string | null
    apiName: string | null
    existingPermissionIds: string[]
  }>({
    open: false,
    apiId: null,
    apiName: null,
    existingPermissionIds: []
  })

  const { data, isLoading, error } = useClientApis(clientId)
  const removeApiMutation = useRemoveClientApi()
  const removePermissionMutation = useRemoveClientApiPermission()
  const { showSuccess, showError } = useToast()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-233).
  const canAddApi = useCan("client:api:create")
  const canRemoveApi = useCan("client:api:delete")
  const canAddPermission = useCan("client:api:permission:create")
  const canRemovePermission = useCan("client:api:permission:delete")

  const toggleApiExpanded = (apiId: string) => {
    const newExpanded = new Set(expandedApis)
    if (newExpanded.has(apiId)) {
      newExpanded.delete(apiId)
    } else {
      newExpanded.add(apiId)
    }
    setExpandedApis(newExpanded)
  }

  const removeApi = async (api: ClientApiAssociation) => {
    try {
      await removeApiMutation.mutateAsync({
        clientId,
        apiId: api.api.api_id
      })
      showSuccess(t("clients.apis.apiRemoved"))
    } catch (error) {
      showError(error)
    }
  }

  const removePermission = async (apiId: string, permissionId: string) => {
    try {
      await removePermissionMutation.mutateAsync({
        clientId,
        apiId,
        permissionId
      })
      showSuccess(t("clients.apis.permissionRemoved"))
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("clients.apis.title")}
        description={t("clients.apis.description")}
        icon={Server}
        action={
          canAddApi ? (
            <Button size="sm" onClick={() => setAddApiDialogOpen(true)}>
              <Plus className="mr-2 h-4 w-4" />
              {t("clients.apis.addApi")}
            </Button>
          ) : undefined
        }
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {error && (
            <p className="py-8 text-center text-sm text-destructive">{t("clients.apis.loadError")}</p>
          )}

          {data && data.apis.length === 0 && (
            <EmptyState
              icon={Server}
              title={t("clients.apis.emptyTitle")}
              description={t("clients.apis.emptyDescription")}
            />
          )}

          {data && data.apis.length > 0 && (
            <div className="space-y-3">
              {data.apis.map((item) => {
                const isExpanded = expandedApis.has(item.api.api_id)
                const permissions = item.permissions || []
                const apiActions: RowActionItem[] = ([
                  {
                    key: "add-permission",
                    label: t("clients.apis.addPermission"),
                    icon: Plus,
                    onSelect: () => setAddPermissionsDialog({
                      open: true,
                      apiId: item.api.api_id,
                      apiName: item.api.display_name,
                      existingPermissionIds: permissions.map((permission) => permission.permission_id),
                    }),
                  },
                  {
                    key: "remove-api",
                    label: t("clients.apis.removeApi"),
                    icon: Trash2,
                    destructive: true,
                    separatorBefore: true,
                    onSelect: () => removeApi(item),
                    confirm: {
                      title: t("clients.apis.removeApiTitle"),
                      description: t("clients.apis.removeApiDescription"),
                      confirmText: t("common.actions.remove"),
                      destructive: true,
                      itemName: item.api.display_name,
                    },
                  },
                ] as RowActionItem[]).filter(({ key }) =>
                  key === "add-permission" ? canAddPermission : key === "remove-api" ? canRemoveApi : true,
                )

                return (
                  <div data-md-listing-item key={item.client_api_id} className="rounded-lg border p-4">
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex min-w-0 items-start gap-3">
                        <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                          <Server className="size-5" />
                        </div>
                        <div className="min-w-0 space-y-1">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-sm font-semibold">{item.api.display_name}</span>
                            <StatusBadge status={item.api.status} />
                            <SystemBadge isSystem={item.api.is_system} />
                          </div>
                          <p className="text-sm text-muted-foreground">{item.api.description}</p>
                          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                            <span className="font-mono">{item.api.name}</span>
                            {item.api.identifier && <span className="font-mono">{item.api.identifier}</span>}
                          </div>
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-2">
                        <Badge variant="secondary" className="text-xs">
                          {t("clients.apis.permissionCount", { count: permissions.length })}
                        </Badge>
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-8 w-8 p-0"
                          aria-expanded={isExpanded}
                          onClick={() => toggleApiExpanded(item.api.api_id)}
                        >
                          <span className="sr-only">{isExpanded ? t("clients.apis.collapse") : t("clients.apis.expand")}</span>
                          {isExpanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
                        </Button>
                        <RowActions items={apiActions} />
                      </div>
                    </div>

                    {isExpanded && (
                      <div className="mt-4 border-t pt-4">
                        <div className="mb-3 flex items-center justify-between gap-3">
                          <div>
                            <h3 className="text-sm font-semibold">{t("clients.apis.permissionsHeading")}</h3>
                            <p className="text-sm text-muted-foreground">{t("clients.apis.permissionsDescription")}</p>
                          </div>
                          {canAddPermission && (
                          <Button
                            size="sm"
                            variant="outline"
                            className="h-8 gap-2"
                            onClick={() => setAddPermissionsDialog({
                              open: true,
                              apiId: item.api.api_id,
                              apiName: item.api.display_name,
                              existingPermissionIds: permissions.map((permission) => permission.permission_id),
                            })}
                          >
                            <Plus className="size-4" />
                            {t("clients.apis.addPermission")}
                          </Button>
                          )}
                        </div>

                        {permissions.length === 0 ? (
                          <EmptyState
                            icon={Key}
                            title={t("clients.apis.noPermissionsTitle")}
                            description={t("clients.apis.noPermissionsDescription")}
                          />
                        ) : (
                          <div className="space-y-2">
                            {permissions.map((permission) => {
                              const permissionActions: RowActionItem[] = !canRemovePermission ? [] : [
                                {
                                  key: "remove-permission",
                                  label: t("clients.apis.removePermission"),
                                  icon: Trash2,
                                  destructive: true,
                                  onSelect: () => removePermission(item.api.api_id, permission.permission_id),
                                  confirm: {
                                    title: t("clients.apis.removePermission"),
                                    description: t("clients.apis.removePermissionDescription", { permission: permission.name, api: item.api.display_name }),
                                    confirmText: t("common.actions.remove"),
                                  },
                                },
                              ]

                              return (
                                <div
                                  key={permission.permission_id}
                                  data-md-listing-nested
                                  className="flex items-start justify-between gap-3 rounded-md border bg-background p-3"
                                >
                                  <div className="min-w-0 space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                      <span className="font-mono text-sm font-medium">{permission.name}</span>
                                      <StatusBadge status={permission.status} />
                                      <SystemBadge isSystem={permission.is_system} />
                                    </div>
                                    <p className="text-sm text-muted-foreground">{permission.description}</p>
                                  </div>
                                  <RowActions items={permissionActions} />
                                </div>
                              )
                            })}
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </div>
      </InformationCard>

      {/* Add API Dialog */}
      <AddClientApiDialog
        open={addApiDialogOpen}
        onOpenChange={setAddApiDialogOpen}
        clientId={clientId}
      />

      {/* Add Permissions Dialog */}
      {addPermissionsDialog.apiId && (
        <AddClientApiPermissionsDialog
          open={addPermissionsDialog.open}
          onOpenChange={(open) => setAddPermissionsDialog({
            open,
            apiId: null,
            apiName: null,
            existingPermissionIds: []
          })}
          clientId={clientId}
          apiId={addPermissionsDialog.apiId}
          apiName={addPermissionsDialog.apiName || ""}
          existingPermissionIds={addPermissionsDialog.existingPermissionIds}
        />
      )}
    </>
  )
}
