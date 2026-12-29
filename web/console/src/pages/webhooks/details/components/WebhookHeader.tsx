import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { type LucideIcon, Edit, Trash2, MoreVertical, Play, Pause, Webhook as WebhookIcon } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog, DeleteConfirmationDialog } from "@/components/dialog"
import { DetailHead, StatusBadge, type DetailFact } from "@/components/details"
import { useDeleteWebhook, useUpdateWebhookStatus } from "@/hooks/useWebhooks"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"
import type { UpdateWebhookStatusRequest, Webhook } from "@/services/api/webhooks/types"
import { webhookDetailState } from "../../webhookNavigation"

interface WebhookHeaderProps {
  webhook: Webhook
  webhookId: string
  afterDeleteTo?: string
}

interface StatusAction {
  status: UpdateWebhookStatusRequest["status"]
  label: string
  title: string
  description: string
  icon: LucideIcon
  destructive?: boolean
}

export function WebhookHeader({ webhook, webhookId, afterDeleteTo }: WebhookHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const deleteWebhookMutation = useDeleteWebhook()
  const updateStatusMutation = useUpdateWebhookStatus()
  const mayUpdate = useCan("webhook-endpoint:update")
  const mayDelete = useCan("webhook-endpoint:delete")
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<StatusAction | null>(null)

  const isActive = webhook.status === "active"
  const statusActions: StatusAction[] = isActive
    ? [
        {
          status: "inactive",
          label: t("webhooks.actions.deactivate"),
          title: t("webhooks.actions.deactivate"),
          description: t("webhooks.actions.deactivateConfirm.description"),
          icon: Pause,
          destructive: true,
        },
      ]
    : [
        {
          status: "active",
          label: t("webhooks.actions.activate"),
          title: t("webhooks.actions.activate"),
          description: t("webhooks.header.activateConfirmDescription"),
          icon: Play,
        },
      ]

  const handleDelete = async () => {
    try {
      await deleteWebhookMutation.mutateAsync(webhookId)
      showSuccess(t("webhooks.actions.toast.deleted"))
      navigate(afterDeleteTo ?? `/events?tab=webhooks`)
    } catch (error) {
      showError(error)
    }
  }

  const handleStatusChange = async () => {
    if (!statusAction) return
    try {
      await updateStatusMutation.mutateAsync({ webhookId, data: { status: statusAction.status } })
      showSuccess(statusAction.status === "active" ? t("webhooks.actions.toast.activated") : t("webhooks.actions.toast.deactivated"))
    } catch (error) {
      showError(error)
    } finally {
      setStatusAction(null)
    }
  }

  const attributes: DetailFact[] = [
    {
      label: t("webhooks.header.created"),
      value: formatDateTime(webhook.created_at, "date"),
    },
    {
      label: t("webhooks.header.lastUpdated"),
      value: formatDateTime(webhook.updated_at, "date"),
    },
  ]

  return (
    <>
      <DetailHead
        icon={WebhookIcon}
        title={<span className="font-mono text-base break-all">{webhook.url}</span>}
        badge={<StatusBadge status={webhook.status} />}
        subtitle={webhook.description ? <span>{webhook.description}</span> : undefined}
        attributes={attributes}
        actions={
          <>
            {mayUpdate && (
            <Button
              data-md-details-edit-button
              variant="outline"
              size="sm"
              className="h-9 gap-2"
              onClick={() =>
                navigate(`/webhooks/${webhookId}/edit`, {
                  state: webhookDetailState(webhookId),
                })
              }
            >
              <Edit className="size-4" />
              {t("webhooks.header.edit")}
            </Button>
            )}
            {(mayUpdate || mayDelete) && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                  <span className="sr-only">{t("common.actions.openActions")}</span>
                  <MoreVertical className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {mayUpdate && statusActions.map((action) => (
                  <DropdownMenuItem
                    key={action.status}
                    onClick={() => setStatusAction(action)}
                  >
                    <action.icon className="mr-2 size-4" />
                    {action.label}
                  </DropdownMenuItem>
                ))}
                {mayUpdate && mayDelete && <DropdownMenuSeparator />}
                {mayDelete && (
                  <DropdownMenuItem
                    onClick={() => setShowDeleteDialog(true)}
                    className="text-destructive focus:text-destructive"
                  >
                    <Trash2 className="mr-2 size-4" />
                    {t("webhooks.actions.delete")}
                  </DropdownMenuItem>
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
        title={statusAction?.title ?? ""}
        description={statusAction?.description ?? ""}
        confirmText={statusAction?.label}
        variant={statusAction?.destructive ? "destructive" : "default"}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("webhooks.actions.delete")}
        description={t("webhooks.actions.deleteConfirm.description")}
        itemName={webhook.url}
        isDeleting={deleteWebhookMutation.isPending}
      />
    </>
  )
}
