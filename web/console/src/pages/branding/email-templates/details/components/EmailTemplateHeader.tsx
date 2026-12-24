import { formatRelative } from "@/lib/format"
import { useState } from "react"
import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, MoreVertical, Play, Pause, Mail, Activity, CalendarDays } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { useUpdateEmailTemplateStatus } from "@/hooks/useEmailTemplates"
import { useToast } from "@/hooks/useToast"
import { useCan } from "@/hooks/useAccess"
import type { EmailTemplate, EmailTemplateStatus } from "@/services/api/email-templates/types"

interface EmailTemplateHeaderProps {
  template: EmailTemplate
  templateId: string
}

interface PendingStatusAction {
  status: EmailTemplateStatus
  title: string
  description: string
}

export function EmailTemplateHeader({ template, templateId }: EmailTemplateHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError } = useToast()
  const updateStatusMutation = useUpdateEmailTemplateStatus()

  const [showStatusDialog, setShowStatusDialog] = useState(false)
  const [pendingStatusAction, setPendingStatusAction] = useState<PendingStatusAction | null>(null)

  const handleStatusChange = (status: EmailTemplateStatus, title: string, description: string) => {
    setPendingStatusAction({ status, title, description })
    setShowStatusDialog(true)
  }

  const handleConfirmStatusChange = async () => {
    if (!pendingStatusAction) return
    try {
      await updateStatusMutation.mutateAsync({
        id: templateId,
        data: { status: pendingStatusAction.status }
      })
      setShowStatusDialog(false)
      setPendingStatusAction(null)
    } catch (error) {
      showError(error)
    }
  }

  const mayUpdate = useCan("email-template:update")
  const canEditStatus = mayUpdate && !template.isSystem
  const detailPath = `${location.pathname}${location.search}`

  const attributes: DetailAttribute[] = [
    { icon: Activity, label: t("branding.emailTemplates.details.subject"), value: template.subject },
    { icon: CalendarDays, label: t("branding.templateDetails.created"), value: formatRelative(new Date(template.createdAt)) },
    { icon: CalendarDays, label: t("branding.templateDetails.updated"), value: formatRelative(new Date(template.updatedAt)) },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <Mail className="size-6" />
          </div>
        }
        title={template.name}
        badge={<StatusBadge status={template.status} />}
        subtitle={template.subject}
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
                navigate(`/branding/email-templates/${templateId}/edit`, {
                  state: { from: detailPath, backLabel: t("branding.emailTemplates.backToDetails") },
                })
              }
            >
              <Edit className="size-4" />
              {t("branding.templateDetails.edit")}
            </Button>
            )}
            {canEditStatus && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                    <span className="sr-only">{t("common.actions.openActions")}</span>
                    <MoreVertical className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {template.status === 'inactive' ? (
                    <DropdownMenuItem
                      onClick={() =>
                        handleStatusChange(
                          'active',
                          t("branding.emailTemplates.status.activateTitle"),
                          t("branding.emailTemplates.status.activateDescription"),
                        )
                      }
                    >
                      <Play className="mr-2 size-4" />
                      {t("branding.emailTemplates.actions.activate")}
                    </DropdownMenuItem>
                  ) : (
                    <DropdownMenuItem
                      onClick={() =>
                        handleStatusChange(
                          'inactive',
                          t("branding.emailTemplates.status.deactivateTitle"),
                          t("branding.emailTemplates.status.deactivateDescription"),
                        )
                      }
                      className="text-destructive focus:text-destructive"
                    >
                      <Pause className="mr-2 size-4" />
                      {t("branding.emailTemplates.actions.deactivate")}
                    </DropdownMenuItem>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </>
        }
      />

      <ConfirmationDialog
        open={showStatusDialog}
        onOpenChange={setShowStatusDialog}
        onConfirm={handleConfirmStatusChange}
        title={pendingStatusAction?.title || t("branding.templateDetails.changeStatusTitle")}
        description={pendingStatusAction?.description || t("branding.templateDetails.changeStatusDescription")}
        confirmText={pendingStatusAction?.status === "active" ? t("branding.templateDetails.activate") : t("branding.templateDetails.deactivate")}
        cancelText={t("common.actions.cancel")}
        variant={pendingStatusAction?.status === "inactive" ? "destructive" : "default"}
        isLoading={updateStatusMutation.isPending}
      />
    </>
  )
}
