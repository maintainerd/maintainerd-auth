import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Edit, Play, Pause } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUpdateEmailTemplateStatus } from "@/hooks/useEmailTemplates"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { EmailTemplate } from "@/services/api/email-templates/types"

interface EmailTemplateActionsProps {
  template: EmailTemplate
}

export function EmailTemplateActions({ template }: EmailTemplateActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError } = useToast()
  const updateStatusMutation = useUpdateEmailTemplateStatus()
  // Edit and status changes need :update; the server refuses them otherwise (UIX-290).
  const mayUpdate = useCan("email-template:update")
  const from = `${location.pathname}${location.search}` || "/branding?tab=email-templates"
  const listState = { from, backLabel: t("branding.emailTemplates.backToList") }

  // The hook confirms success; the error is this caller's to report.
  const changeStatus = async (status: "active" | "inactive") => {
    try {
      await updateStatusMutation.mutateAsync({
        id: template.emailTemplateId,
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
      label: t("branding.emailTemplates.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/branding/email-templates/${template.emailTemplateId}`, { state: listState }),
    },
    ...(mayUpdate
      ? [
        {
          key: "edit",
          label: t("branding.emailTemplates.actions.edit"),
          icon: Edit,
          onSelect: () => navigate(`/branding/email-templates/${template.emailTemplateId}/edit`, { state: listState }),
        } satisfies RowActionItem,
        ]
      : []),
    ...(canEditStatus && isActive
      ? [
          {
            key: "deactivate",
            label: t("branding.emailTemplates.actions.deactivate"),
            icon: Pause,
            destructive: true,
            onSelect: () => changeStatus("inactive"),
            confirm: {
              title: t("branding.emailTemplates.status.deactivateTitle"),
              description: t("branding.emailTemplates.status.deactivateDescription"),
              confirmText: t("branding.emailTemplates.actions.deactivate"),
            },
          } satisfies RowActionItem,
        ]
      : []),
    ...(canEditStatus && !isActive
      ? [
          {
            key: "activate",
            label: t("branding.emailTemplates.actions.activate"),
            icon: Play,
            onSelect: () => changeStatus("active"),
            confirm: {
              title: t("branding.emailTemplates.status.activateTitle"),
              description: t("branding.emailTemplates.status.activateDescription"),
              confirmText: t("branding.emailTemplates.actions.activate"),
            },
          } satisfies RowActionItem,
        ]
      : []),
  ]

  return <RowActions items={items} />
}
