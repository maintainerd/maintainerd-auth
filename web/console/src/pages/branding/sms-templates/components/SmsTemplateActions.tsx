import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateSmsTemplateStatus } from "@/hooks/useSmsTemplates"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { SmsTemplate } from "@/services/api/sms-templates/types"

interface SmsTemplateActionsProps {
  template: SmsTemplate
}

export function SmsTemplateActions({ template }: SmsTemplateActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError } = useToast()
  const updateStatusMutation = useUpdateSmsTemplateStatus()
  // Edit and status changes need :update; the server refuses them otherwise (UIX-290).
  const mayUpdate = useCan("sms-template:update")
  const from = `${location.pathname}${location.search}` || "/branding?tab=sms-templates"
  const listState = { from, backLabel: t("branding.smsTemplates.backToList") }

  // The hook confirms success; the error is this caller's to report.
  const changeStatus = async (status: "active" | "inactive") => {
    try {
      await updateStatusMutation.mutateAsync({
        id: template.smsTemplateId,
        data: { status },
      })
    } catch (error) {
      showError(error)
    }
  }

  const isActive = template.status === "active"
  const canEditStatus = mayUpdate && !template.isSystem

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("branding.smsTemplates.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/branding/sms-templates/${template.smsTemplateId}`, { state: listState }),
    },
    ...(mayUpdate
      ? [
        {
          key: "edit",
          label: t("branding.smsTemplates.actions.edit"),
          icon: Edit,
          onSelect: () => navigate(`/branding/sms-templates/${template.smsTemplateId}/edit`, { state: listState }),
        } satisfies RowActionItem,
        ]
      : []),
    ...(canEditStatus && isActive
      ? [
          {
            key: "deactivate",
            label: t("branding.smsTemplates.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("branding.smsTemplates.status.deactivateTitle"),
              description: t("branding.smsTemplates.status.deactivateDescription"),
              confirmText: t("branding.smsTemplates.actions.deactivate"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canEditStatus && !isActive
      ? [
          {
            key: "activate",
            label: t("branding.smsTemplates.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("branding.smsTemplates.status.activateTitle"),
              description: t("branding.smsTemplates.status.activateDescription"),
              confirmText: t("branding.smsTemplates.actions.activate"),
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
