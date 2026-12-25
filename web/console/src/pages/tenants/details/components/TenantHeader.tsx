import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { Building2, CalendarDays, Edit, Fingerprint, Hash, MoreVertical, User, Trash2, Play, Pause, Ban } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { useDeleteTenant, useUpdateTenantStatus } from "@/hooks/useTenants"
import { useToast } from "@/hooks/useToast"
import { useControlledMode } from "@/hooks/useSetup"
import { useCan } from "@/hooks/useAccess"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import { SystemBadge } from "@/components/badges"
import type { TenantEntity, TenantStatus } from "@/services/api/tenants/types"
import { useTranslation } from "react-i18next"
import { useStatusLabel } from "@/components/badges"

interface TenantHeaderProps {
  tenant: TenantEntity
  tenantId: string
}

interface StatusAction {
  status: TenantStatus
  labelKey: "tenants.actions.activate" | "tenants.actions.deactivate" | "tenants.actions.suspend"
  descriptionKey:
    | "tenants.actions.activateDescription"
    | "tenants.actions.deactivateDescription"
    | "tenants.actions.suspendDescription"
    | "tenants.actions.reactivateSuspendedDescription"
    | "tenants.actions.activatePendingDescription"
  icon: typeof Play
}

// Partial + a `?? []` fallback at the call site: an unmapped status must
// degrade to "no status actions", never to undefined that the caller maps over.
const STATUS_ACTIONS: Partial<Record<TenantStatus, StatusAction[]>> = {
  // A pending tenant is still awaiting its first owner; assigning one flips it
  // to active automatically (internal/tenant/service_member.go:151-156). These
  // are the manual overrides for operators who do not want to wait.
  pending: [
    { status: "active", labelKey: "tenants.actions.activate", descriptionKey: "tenants.actions.activatePendingDescription", icon: Play },
    { status: "suspended", labelKey: "tenants.actions.suspend", descriptionKey: "tenants.actions.suspendDescription", icon: Ban },
  ],
  inactive: [
    { status: "active", labelKey: "tenants.actions.activate", descriptionKey: "tenants.actions.activateDescription", icon: Play },
  ],
  active: [
    { status: "inactive", labelKey: "tenants.actions.deactivate", descriptionKey: "tenants.actions.deactivateDescription", icon: Pause },
    { status: "suspended", labelKey: "tenants.actions.suspend", descriptionKey: "tenants.actions.suspendDescription", icon: Ban },
  ],
  suspended: [
    { status: "active", labelKey: "tenants.actions.activate", descriptionKey: "tenants.actions.reactivateSuspendedDescription", icon: Play },
  ],
}

export function TenantHeader({ tenant, tenantId }: TenantHeaderProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteTenantMutation = useDeleteTenant()
  const updateStatusMutation = useUpdateTenantStatus()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<StatusAction | null>(null)
  // TEN-017: on a controlled instance core owns status and delete; the backend refuses them.
  const controlled = useControlledMode()
  // A role that may only read tenants is offered no write (UIX-269).
  const canUpdate = useCan("tenant:update")
  const canDelete = useCan("tenant:delete")

  const handleDelete = async () => {
    try {
      await deleteTenantMutation.mutateAsync({ tenantId, confirmName: tenant.name })
      showSuccess(t("tenants.actions.deleted"))
      navigate(`/tenants`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ tenantId, status: statusAction.status })
      showSuccess(t("tenants.actions.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  const statusActions = tenant.is_system || !canUpdate
    ? []
    : (STATUS_ACTIONS[tenant.status] ?? [])

  const attributes: DetailAttribute[] = [
    { icon: Fingerprint, label: t("tenants.header.tenantId"), value: <span className="font-mono text-xs">{tenant.tenant_id}</span> },
    { icon: Hash, label: t("tenants.header.name"), value: <span className="font-mono text-xs">{tenant.name}</span> },
    { icon: User, label: t("tenants.header.description"), value: tenant.description || <span className="text-muted-foreground">{EMPTY_VALUE}</span> },
    { icon: CalendarDays, label: t("tenants.header.created"), value: formatDateTime(tenant.created_at, "date") },
    { icon: CalendarDays, label: t("tenants.header.lastUpdated"), value: formatDateTime(tenant.updated_at, "date") },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Building2 className="size-6" />
          </div>
        }
        title={tenant.display_name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={tenant.status} />
            {tenant.is_system && <SystemBadge isSystem />}
          </div>
        }
        subtitle={<span className="font-mono text-xs text-muted-foreground">{tenant.name}</span>}
        attributes={attributes}
        actions={
          // Root IT edits the root tenant's display name and description; its
          // slug, status and existence are fixed (MTN-011, MTN-022).
          <>
              {canUpdate && (
              <Button
                data-md-details-edit-button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() =>
                  navigate(`/tenants/${tenantId}/edit`, {
                    state: { from: `/tenants/${tenantId}`, backLabel: t("tenants.header.backToDetails") },
                  })
                }
              >
                <Edit className="size-4" />
                {t("tenants.header.edit")}
              </Button>
              )}
              {!tenant.is_system && !controlled && (statusActions.length > 0 || canDelete) && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                    <span className="sr-only">{t("common.actions.openActions")}</span>
                    <MoreVertical className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {statusActions.map((action) => (
                    <DropdownMenuItem
                      key={action.status}
                      onClick={() => setStatusAction(action)}
                      className={action.status !== "active" ? "text-destructive focus:text-destructive" : undefined}
                    >
                      <action.icon className="mr-2 size-4" />
                      {t(action.labelKey)}
                    </DropdownMenuItem>
                  ))}
                  {canDelete && (
                    <>
                      {statusActions.length > 0 && <DropdownMenuSeparator />}
                      <DropdownMenuItem onClick={() => setShowDeleteDialog(true)} className="text-destructive focus:text-destructive">
                        <Trash2 className="mr-2 size-4" />
                        {t("tenants.actions.delete")}
                      </DropdownMenuItem>
                    </>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
              )}
          </>
        }
      />

      <ConfirmationDialog
        open={!!statusAction}
        onOpenChange={(open) => { if (!open) setStatusAction(null) }}
        onConfirm={handleStatusChange}
        title={statusAction ? t(statusAction.labelKey) : ""}
        description={statusAction ? t(statusAction.descriptionKey) : ""}
        variant={statusAction && statusAction.status !== "active" ? "destructive" : "default"}
        confirmText={statusAction ? t(statusAction.labelKey) : undefined}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("tenants.actions.delete")}
        description={t("tenants.header.deleteDescription")}
        itemName={tenant.name}
        isDeleting={deleteTenantMutation.isPending}
      />
    </>
  )
}
