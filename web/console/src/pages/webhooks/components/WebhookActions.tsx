import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Trash2, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateWebhookStatus, useDeleteWebhook } from "@/hooks/useWebhooks"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Webhook } from "@/services/api/webhooks/types"
import { webhooksBackState } from "../webhookNavigation"

interface WebhookActionsProps {
  webhook: Webhook
}

export function WebhookActions({ webhook }: WebhookActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const updateStatusMutation = useUpdateWebhookStatus()
  const deleteWebhookMutation = useDeleteWebhook()

  // The menu offers only what the caller's role can do; the server refuses the rest (UIX-290).
  const mayUpdate = useCan("webhook-endpoint:update")
  const mayDelete = useCan("webhook-endpoint:delete")

  const changeStatus = async (status: "active" | "inactive") => {
    try {
      await updateStatusMutation.mutateAsync({
        webhookId: webhook.webhook_endpoint_id,
        data: { status },
      })
      showSuccess(status === "active" ? t("webhooks.actions.toast.activated") : t("webhooks.actions.toast.deactivated"))
    } catch (error) {
      showError(error)
    }
  }

  const isActive = webhook.status === "active"

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("webhooks.actions.view"),
      icon: Eye,
      onSelect: () =>
        navigate(`/webhooks/${webhook.webhook_endpoint_id}`, { state: webhooksBackState() }),
    },
    ...(mayUpdate
      ? [
        {
          key: "edit",
          label: t("webhooks.actions.edit"),
          icon: Edit,
          onSelect: () =>
            navigate(`/webhooks/${webhook.webhook_endpoint_id}/edit`, { state: webhooksBackState() }),
        } satisfies RowActionItem,
        ]
      : []),
    ...(!mayUpdate
      ? []
      : isActive
      ? [
          {
            key: "deactivate",
            label: t("webhooks.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("webhooks.actions.deactivate"),
              description: t("webhooks.actions.deactivateConfirm.description"),
              confirmText: t("webhooks.actions.deactivateConfirm.confirm"),
            },
          } satisfies RowActionItem,
        ]
      : [
          {
            key: "activate",
            label: t("webhooks.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("webhooks.actions.activate"),
              description: t("webhooks.actions.activateConfirm.description"),
              confirmText: t("webhooks.actions.activateConfirm.confirm"),
            },
          } satisfies RowActionItem,
        ]),
    ...(mayDelete
      ? [
        {
          key: "delete",
          label: t("webhooks.actions.delete"),
          icon: Trash2,
          destructive: true,
          separatorBefore: true,
          onSelect: async () => {
            try {
              await deleteWebhookMutation.mutateAsync(webhook.webhook_endpoint_id)
              showSuccess(t("webhooks.actions.toast.deleted"))
            } catch (error) {
              showError(error)
            }
          },
          confirm: {
            title: t("webhooks.actions.delete"),
            description: t("webhooks.actions.deleteConfirm.description"),
            destructive: true,
            itemName: webhook.url,
          },
        } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
