import { useState } from "react"
import { useNavigate } from "react-router-dom"
import {
  Archive,
  CalendarDays,
  Edit,
  MoreVertical,
  Pause,
  Play,
  Server,
  Trash2,
  XCircle,
} from "lucide-react"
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
import { SystemBadge } from "@/components/badges"
import { useDeleteService, useUpdateServiceStatus } from "@/hooks/useServices"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import { useTranslation } from "react-i18next"
import type { ServiceResponse, ServiceStatus } from "@/services/api/services/types"
import { useStatusLabel } from "@/components/badges"

interface ServiceHeaderProps {
  service: ServiceResponse
  serviceId: string
}

interface StatusAction {
  status: ServiceStatus
  labelKey: `services.actions.status.${ServiceStatus}.label`
  titleKey: `services.actions.status.${ServiceStatus}.title`
  descriptionKey: `services.actions.status.${ServiceStatus}.description`
  icon: typeof Play
}

const STATUS_ACTIONS: Record<ServiceStatus, StatusAction> = {
  active: {
    status: "active",
    labelKey: "services.actions.status.active.label",
    titleKey: "services.actions.status.active.title",
    descriptionKey: "services.actions.status.active.description",
    icon: Play,
  },
  maintenance: {
    status: "maintenance",
    labelKey: "services.actions.status.maintenance.label",
    titleKey: "services.actions.status.maintenance.title",
    descriptionKey: "services.actions.status.maintenance.description",
    icon: Pause,
  },
  deprecated: {
    status: "deprecated",
    labelKey: "services.actions.status.deprecated.label",
    titleKey: "services.actions.status.deprecated.title",
    descriptionKey: "services.actions.status.deprecated.description",
    icon: Archive,
  },
  inactive: {
    status: "inactive",
    labelKey: "services.actions.status.inactive.label",
    titleKey: "services.actions.status.inactive.title",
    descriptionKey: "services.actions.status.inactive.description",
    icon: XCircle,
  },
}

export function ServiceHeader({ service, serviceId }: ServiceHeaderProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteServiceMutation = useDeleteService()
  const updateStatusMutation = useUpdateServiceStatus()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayUpdate = useCan("service:update")
  const mayDelete = useCan("service:delete")
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<StatusAction | null>(null)

  const handleDelete = async () => {
    try {
      await deleteServiceMutation.mutateAsync(serviceId)
      showSuccess(t("services.actions.deleted"))
      navigate(`/services`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ serviceId, data: { status: statusAction.status } })
      showSuccess(t("services.actions.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system services cannot be edited,
  // change status, or be deleted.
  const statusActions = !mayUpdate || service.is_system
    ? []
    : Object.values(STATUS_ACTIONS).filter((action) => action.status !== service.status)

  const attributes: DetailAttribute[] = [
    {
      icon: Server,
      label: t("services.header.serviceName"),
      value: <span className="font-mono text-xs">{service.name}</span>,
    },
    {
      icon: Server,
      label: t("services.columns.version"),
      value: <span className="font-mono text-xs">{service.version}</span>,
    },
    {
      icon: CalendarDays,
      label: t("services.columns.created"),
      value: formatDateTime(service.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("services.header.lastUpdated"),
      value: formatDateTime(service.updated_at, "date"),
    },
    {
      icon: Server,
      label: t("services.header.type"),
      value: service.is_system ? t("services.header.systemService") : t("services.header.customService"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Server className="size-6" />
          </div>
        }
        title={service.display_name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={service.status} />
            <SystemBadge isSystem={service.is_system} />
          </div>
        }
        subtitle={service.description}
        attributes={attributes}
        actions={
          !service.is_system && (
            <>
              {mayUpdate && (
                <Button
                  data-md-details-edit-button
                  variant="outline"
                  size="sm"
                  className="h-9 gap-2"
                  onClick={() =>
                    navigate(`/services/${serviceId}/edit`, {
                      state: { from: `/services/${serviceId}`, backLabel: t("services.header.backToDetails") },
                    })
                  }
                >
                  <Edit className="size-4" />
                  {t("services.header.edit")}
                </Button>
              )}
              {(statusActions.length > 0 || mayDelete) && (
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
                        className={
                          action.status !== "active"
                            ? "text-destructive focus:text-destructive"
                            : undefined
                        }
                      >
                        <action.icon className="mr-2 size-4" />
                        {t(action.labelKey)}
                      </DropdownMenuItem>
                    ))}
                    {mayDelete && (
                      <>
                        {statusActions.length > 0 && <DropdownMenuSeparator />}
                        <DropdownMenuItem
                          onClick={() => setShowDeleteDialog(true)}
                          className="text-destructive focus:text-destructive"
                        >
                          <Trash2 className="mr-2 size-4" />
                          {t("services.actions.delete")}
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
        title={statusAction ? t(statusAction.titleKey) : ""}
        description={statusAction ? t(statusAction.descriptionKey) : ""}
        // Everything except Activate takes the service (partly) out of use →
        // red confirm. Activate is restorative → normal confirm.
        variant={statusAction && statusAction.status !== "active" ? "destructive" : "default"}
        confirmText={statusAction ? t(statusAction.labelKey) : undefined}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("services.actions.delete")}
        description={t("services.header.deleteDescription")}
        itemName={service.name}
        isDeleting={deleteServiceMutation.isPending}
      />
    </>
  )
}
