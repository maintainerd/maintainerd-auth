import { formatRelative } from "@/lib/format"
import { useState } from "react"
import { useLocation, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Edit, MoreVertical, Play, Pause, MessageSquare, CalendarDays } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog } from "@/components/dialog"
import { DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { useUpdateSmsTemplateStatus } from "@/hooks/useSmsTemplates"
import { useToast } from "@/hooks/useToast"
import { useCan } from "@/hooks/useAccess"
import type { SmsTemplate, SmsTemplateStatus } from "@/services/api/sms-templates/types"

interface SmsTemplateHeaderProps { template: SmsTemplate; templateId: string }
interface PendingStatusAction { status: SmsTemplateStatus; title: string; description: string }

export function SmsTemplateHeader({ template, templateId }: SmsTemplateHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError } = useToast()
  const updateStatusMutation = useUpdateSmsTemplateStatus()
  const [showStatusDialog, setShowStatusDialog] = useState(false)
  const [pendingStatusAction, setPendingStatusAction] = useState<PendingStatusAction | null>(null)

  const mayUpdate = useCan("sms-template:update")
  const canEditStatus = mayUpdate && !template.isSystem
  const detailPath = `${location.pathname}${location.search}`

  const attributes: DetailAttribute[] = [
    { icon: CalendarDays, label: t("branding.templateDetails.created"), value: formatRelative(new Date(template.createdAt)) },
    { icon: CalendarDays, label: t("branding.templateDetails.updated"), value: formatRelative(new Date(template.updatedAt)) },
  ]

  return (
    <>
      <DetailHeaderCard
        leading={
          <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <MessageSquare className="size-6" />
          </div>
        }
        title={template.name}
        badge={<StatusBadge status={template.status} />}
        subtitle={template.description}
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
                navigate(`/branding/sms-templates/${templateId}/edit`, {
                  state: { from: detailPath, backLabel: t("branding.smsTemplates.backToDetails") },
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
                      onClick={() => {
                        setPendingStatusAction({
                          status: 'active',
                          title: t("branding.smsTemplates.status.activateTitle"),
                          description: t("branding.smsTemplates.status.activateDescription"),
                        })
                        setShowStatusDialog(true)
                      }}
                    >
                      <Play className="mr-2 size-4" />
                      {t("branding.smsTemplates.actions.activate")}
                    </DropdownMenuItem>
                  ) : (
                    <DropdownMenuItem
                      onClick={() => {
                        setPendingStatusAction({
                          status: 'inactive',
                          title: t("branding.smsTemplates.status.deactivateTitle"),
                          description: t("branding.smsTemplates.status.deactivateDescription"),
                        })
                        setShowStatusDialog(true)
                      }}
                      className="text-destructive focus:text-destructive"
                    >
                      <Pause className="mr-2 size-4" />
                      {t("branding.smsTemplates.actions.deactivate")}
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
        onConfirm={async () => {
          if (!pendingStatusAction) return
          try {
            await updateStatusMutation.mutateAsync({ id: templateId, data: { status: pendingStatusAction.status } })
            setShowStatusDialog(false)
            setPendingStatusAction(null)
          } catch (error) {
            showError(error)
          }
        }}
        title={pendingStatusAction?.title || t("branding.templateDetails.changeStatusTitle")}
        description={pendingStatusAction?.description || ""}
        confirmText={pendingStatusAction?.status === "active" ? t("branding.templateDetails.activate") : t("branding.templateDetails.deactivate")}
        cancelText={t("common.actions.cancel")}
        variant={pendingStatusAction?.status === "inactive" ? "destructive" : "default"}
        isLoading={updateStatusMutation.isPending}
      />
    </>
  )
}
