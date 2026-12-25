import { useState } from "react"
import { Link, useNavigate } from "react-router-dom"
import { Edit, Trash2, MoreVertical, Workflow, Box, CalendarDays, Play, Pause } from "lucide-react"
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
import { useDeleteRegistrationFlow, useUpdateRegistrationFlowStatus } from "@/hooks/useRegistrationFlows"
import { useCan, useCanAccess } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { EMPTY_VALUE, formatDateTime } from "@/lib/format"
import { useTranslation } from "react-i18next"
import type { RegistrationFlowDetail, RegistrationFlowStatus } from "@/services/api/registration-flows/types"

interface RegistrationFlowHeaderProps {
  /** The detail projection — the header renders the resolved nested client. */
  registrationFlow: RegistrationFlowDetail
  registrationFlowId: string
}

export function RegistrationFlowHeader({ registrationFlow, registrationFlowId }: RegistrationFlowHeaderProps) {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const deleteMutation = useDeleteRegistrationFlow()
  const updateStatusMutation = useUpdateRegistrationFlowStatus()
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<RegistrationFlowStatus | null>(null)
  // The header offers only what the caller's role can do; the server refuses the rest (UIX-298).
  const mayEdit = useCanAccess()(`/registration-flows/${registrationFlowId}/edit`)
  const mayUpdate = useCan("registration-flow:update")
  const mayDelete = useCan("registration-flow:delete")

  const handleDelete = async () => {
    try {
      await deleteMutation.mutateAsync(registrationFlowId)
      showSuccess(t("registrationFlows.actions.deleted"))
      navigate(`/registration-flows`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ registrationFlowId, data: { status: statusAction } })
      showSuccess(statusAction === "active" ? t("registrationFlows.actions.activated") : t("registrationFlows.actions.deactivated"))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system flows can't change status or be deleted.
  const isActive = registrationFlow.status === "active"
  const canActivate = mayUpdate && !registrationFlow.is_system && !isActive
  const canDeactivate = mayUpdate && !registrationFlow.is_system && isActive
  const canDelete = mayDelete && !registrationFlow.is_system
  const hasMenu = canActivate || canDeactivate || canDelete

  // Show the client by its human name (display_name preferred) with the OAuth
  // identifier as mono secondary text — a bare UUID told the operator nothing,
  // and the identifier is what actually appears in a registration link.
  const client = registrationFlow.client
  const clientLabel = client ? client.display_name || client.name : null

  const attributes: DetailAttribute[] = [
    {
      icon: Box,
      label: t("registrationFlows.header.client"),
      value: client ? (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Link
            to={`/clients/${client.client_id}`}
            className="truncate font-medium underline underline-offset-4"
          >
            {clientLabel}
          </Link>
          <span className="break-all font-mono text-xs text-muted-foreground">{client.identifier}</span>
        </div>
      ) : (
        <span className="text-muted-foreground">{EMPTY_VALUE}</span>
      ),
    },
    { icon: CalendarDays, label: t("registrationFlows.columns.created"), value: formatDateTime(registrationFlow.created_at, "date") },
    { icon: CalendarDays, label: t("registrationFlows.header.lastUpdated"), value: formatDateTime(registrationFlow.updated_at, "date") },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Workflow className="size-6" />
          </div>
        }
        title={registrationFlow.name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={registrationFlow.status} />
            <SystemBadge isSystem={registrationFlow.is_system} />
          </div>
        }
        subtitle={registrationFlow.description}
        attributes={attributes}
        actions={
          <>
            {mayEdit && (
              <Button
                data-md-details-edit-button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() =>
                  navigate(`/registration-flows/${registrationFlowId}/edit`, {
                    state: { from: `/registration-flows/${registrationFlowId}`, backLabel: t("registrationFlows.header.backToDetails") },
                  })
                }
              >
                <Edit className="size-4" />
                {t("registrationFlows.header.edit")}
              </Button>
            )}
            {hasMenu && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                    <span className="sr-only">{t("common.actions.openActions")}</span>
                    <MoreVertical className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {canActivate && (
                    <DropdownMenuItem
                      onClick={() => setStatusAction("active")}
                    >
                      <Play className="mr-2 size-4" />
                      {t("registrationFlows.actions.activate")}
                    </DropdownMenuItem>
                  )}
                  {canDeactivate && (
                    <DropdownMenuItem
                      onClick={() => setStatusAction("inactive")}
                      className="text-destructive focus:text-destructive"
                    >
                      <Pause className="mr-2 size-4" />
                      {t("registrationFlows.actions.deactivate")}
                    </DropdownMenuItem>
                  )}
                  {canDelete && (
                    <>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        onClick={() => setShowDeleteDialog(true)}
                        className="text-destructive focus:text-destructive"
                      >
                        <Trash2 className="mr-2 size-4" />
                        {t("registrationFlows.actions.delete")}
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
        title={statusAction === "active"
          ? t("registrationFlows.actions.activate")
          : statusAction === "inactive" ? t("registrationFlows.actions.deactivate") : ""}
        description={statusAction === "active"
          ? t("registrationFlows.actions.activateDescription")
          : statusAction === "inactive" ? t("registrationFlows.actions.deactivateDescription") : ""}
        variant={statusAction === "inactive" ? "destructive" : "default"}
        confirmText={statusAction === "active" ? t("registrationFlows.actions.activateConfirm") : t("registrationFlows.actions.deactivateConfirm")}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("registrationFlows.actions.delete")}
        description={t("registrationFlows.header.deleteDescription")}
        itemName={registrationFlow.name}
        isDeleting={deleteMutation.isPending}
      />
    </>
  )
}
