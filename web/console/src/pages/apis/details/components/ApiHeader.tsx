import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import {
  CalendarDays,
  Edit,
  KeyRound,
  MoreVertical,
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
import { useDeleteApi, useUpdateApiStatus } from "@/hooks/useApis"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import type { Api, ApiStatus } from "@/services/api/api/types"
import { useStatusLabel } from "@/components/badges"

interface ApiHeaderProps {
  api: Api
  apiId: string
}

interface StatusAction {
  status: ApiStatus
  labelKey: "apis.statusActions.activate.label" | "apis.statusActions.deactivate.label"
  descriptionKey: "apis.statusActions.activate.description" | "apis.statusActions.deactivate.description"
  icon: typeof Play
}

const STATUS_ACTIONS: Record<ApiStatus, StatusAction> = {
  active: {
    status: "active",
    labelKey: "apis.statusActions.activate.label",
    descriptionKey: "apis.statusActions.activate.description",
    icon: Play,
  },
  inactive: {
    status: "inactive",
    labelKey: "apis.statusActions.deactivate.label",
    descriptionKey: "apis.statusActions.deactivate.description",
    icon: XCircle,
  },
}

export function ApiHeader({ api, apiId }: ApiHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deleteApiMutation = useDeleteApi()
  const updateStatusMutation = useUpdateApiStatus()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayUpdate = useCan("api:update")
  const mayDelete = useCan("api:delete")
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<StatusAction | null>(null)

  const handleDelete = async () => {
    try {
      await deleteApiMutation.mutateAsync(apiId)
      showSuccess(t("apis.actions.deleted"))
      navigate(`/apis`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ apiId, data: { status: statusAction.status } })
      showSuccess(t("apis.actions.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system APIs cannot be edited,
  // change status, or be deleted.
  const statusActions = !mayUpdate || api.is_system
    ? []
    : Object.values(STATUS_ACTIONS).filter((action) => action.status !== api.status)

  const attributes: DetailAttribute[] = [
    {
      icon: Server,
      label: t("apis.header.apiName"),
      value: <span className="font-mono text-xs">{api.name}</span>,
    },
    {
      icon: KeyRound,
      label: t("apis.header.identifier"),
      value: <span className="font-mono text-xs">{api.identifier}</span>,
    },
    {
      icon: Server,
      label: t("apis.header.service"),
      value: api.service?.display_name ?? <span className="text-muted-foreground">{EMPTY_VALUE}</span>,
    },
    {
      icon: CalendarDays,
      label: t("apis.header.created"),
      value: formatDateTime(api.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("apis.header.lastUpdated"),
      value: formatDateTime(api.updated_at, "date"),
    },
    {
      icon: Server,
      label: t("apis.header.type"),
      value: api.is_system ? t("apis.header.systemApi") : t("apis.header.customApi"),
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
        title={api.display_name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={api.status} />
            <SystemBadge isSystem={api.is_system} />
          </div>
        }
        subtitle={api.description}
        attributes={attributes}
        actions={
          !api.is_system && (
            <>
              {mayUpdate && (
                <Button
                  data-md-details-edit-button
                  variant="outline"
                  size="sm"
                  className="h-9 gap-2"
                  onClick={() =>
                    navigate(`/apis/${apiId}/edit`, {
                      state: { from: `/apis/${apiId}`, backLabel: t("apis.header.backToDetails") },
                    })
                  }
                >
                  <Edit className="size-4" />
                  {t("apis.header.edit")}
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
                          {t("apis.actions.delete")}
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
        title={statusAction ? t(statusAction.labelKey) : ""}
        description={statusAction ? t(statusAction.descriptionKey) : ""}
        // Deactivate takes the API out of use → red confirm. Activate is
        // restorative → normal confirm.
        variant={statusAction && statusAction.status !== "active" ? "destructive" : "default"}
        confirmText={statusAction ? t(statusAction.labelKey) : undefined}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("apis.actions.delete")}
        description={t("apis.header.deleteDescription")}
        itemName={api.name}
        isDeleting={deleteApiMutation.isPending}
      />
    </>
  )
}
