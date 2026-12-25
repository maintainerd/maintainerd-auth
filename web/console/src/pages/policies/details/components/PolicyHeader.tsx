import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import {
  CalendarDays,
  Edit,
  FileText,
  MoreVertical,
  Pause,
  Play,
  Shield,
  Trash2,
} from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { useDeletePolicy, useUpdatePolicyStatus } from "@/hooks/usePolicies"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { SystemBadge } from "@/components/badges"
import { formatDateTime } from "@/lib/format"
import type { PolicyDetail, PolicyStatus } from "@/services/api/policies/types"
import { useStatusLabel } from "@/components/badges"

interface PolicyHeaderProps {
  policy: PolicyDetail
  policyId: string
  afterDeleteTo?: string
}

interface StatusAction {
  status: PolicyStatus
  labelKey: "policies.actions.activate" | "policies.actions.deactivate"
  titleKey: "policies.activateDialog.title" | "policies.deactivateDialog.title"
  descriptionKey: "policies.activateDialog.description" | "policies.deactivateDialog.description"
  icon: typeof Play
}

const STATUS_ACTIONS: Record<PolicyStatus, StatusAction> = {
  active: {
    status: "active",
    labelKey: "policies.actions.activate",
    titleKey: "policies.activateDialog.title",
    descriptionKey: "policies.activateDialog.description",
    icon: Play,
  },
  inactive: {
    status: "inactive",
    labelKey: "policies.actions.deactivate",
    titleKey: "policies.deactivateDialog.title",
    descriptionKey: "policies.deactivateDialog.description",
    icon: Pause,
  },
}

export function PolicyHeader({ policy, policyId, afterDeleteTo }: PolicyHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const statusLabel = useStatusLabel()
  const deletePolicyMutation = useDeletePolicy()
  const updateStatusMutation = useUpdatePolicyStatus()
  // Only what the caller's role can do is offered; the server refuses the rest (UIX-321).
  const mayUpdate = useCan("policy:update")
  const mayDelete = useCan("policy:delete")
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<StatusAction | null>(null)

  const handleDelete = async () => {
    try {
      await deletePolicyMutation.mutateAsync(policyId)
      showSuccess(t("policies.toasts.deleted"))
      navigate(afterDeleteTo ?? `/policies`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ policyId, data: { status: statusAction.status } })
      showSuccess(t("policies.toasts.statusUpdated", { status: statusLabel(statusAction.status) }))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  // Availability mirrors the backend rules: system policies cannot be edited,
  // change status, or be deleted.
  const statusActions = !mayUpdate || policy.is_system
    ? []
    : Object.values(STATUS_ACTIONS).filter((action) => action.status !== policy.status)

  const attributes: DetailAttribute[] = [
    {
      icon: Shield,
      label: t("policies.header.type"),
      value: policy.is_system ? t("policies.header.systemPolicy") : t("policies.header.customPolicy"),
    },
    {
      icon: FileText,
      label: t("policies.header.policyVersion"),
      value: <span className="font-mono text-xs">{policy.version}</span>,
    },
    {
      icon: FileText,
      label: t("policies.header.documentVersion"),
      value: <span className="font-mono text-xs">{policy.document.version}</span>,
    },
    {
      icon: CalendarDays,
      label: t("policies.header.created"),
      value: formatDateTime(policy.created_at, "date"),
    },
    {
      icon: CalendarDays,
      label: t("policies.header.lastUpdated"),
      value: formatDateTime(policy.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Shield className="size-6" />
          </div>
        }
        title={policy.name}
        badge={
          <div className="flex items-center gap-2">
            <StatusBadge status={policy.status} />
            <SystemBadge isSystem={policy.is_system} />
          </div>
        }
        subtitle={policy.description}
        attributes={attributes}
        actions={
          !policy.is_system && (
            <>
              {mayUpdate && (
                <Button
                  data-md-details-edit-button
                  variant="outline"
                  size="sm"
                  className="h-9 gap-2"
                  onClick={() =>
                    navigate(`/policies/${policyId}/edit`, {
                      state: { from: `/policies/${policyId}`, backLabel: t("policies.details.backToPolicyDetails") },
                    })
                  }
                >
                  <Edit className="size-4" />
                  {t("policies.header.edit")}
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
                          {t("policies.actions.delete")}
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
        // Deactivate stops the policy from governing services → red confirm.
        // Activate is restorative → normal confirm.
        variant={statusAction && statusAction.status !== "active" ? "destructive" : "default"}
        confirmText={statusAction ? t(statusAction.labelKey) : undefined}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("policies.deleteDialog.title")}
        description={t("policies.deleteDialog.description")}
        itemName={policy.name}
        isDeleting={deletePolicyMutation.isPending}
      />
    </>
  )
}
