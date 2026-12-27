import { useState } from "react"
import { useParams, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Mail, Send, Ban, MoreVertical, Workflow, CalendarClock, CalendarDays, CheckCircle2 } from "lucide-react"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { ConfirmationDialog } from "@/components/dialog"
import { DetailLayout, DetailHeaderCard, StatusBadge, type DetailAttribute } from "@/components/details"
import { useInvite, useResendInvite, useRevokeInvite } from "@/hooks/useInvites"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"

export default function InviteDetailsPage() {
  const { t } = useTranslation()
  const { inviteId } = useParams<{ inviteId: string }>()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const resendMutation = useResendInvite()
  const revokeMutation = useRevokeInvite()
  const [showRevoke, setShowRevoke] = useState(false)

  const { data: invite, isLoading, isError, error } = useInvite(inviteId)
  const isPending = invite?.status === "pending"
  const canResend = isPending || invite?.status === "expired"

  // A second click while the request is in flight is ignored (UIX-296).
  const resend = useSubmitOnce(async () => {
    try {
      await resendMutation.mutateAsync(inviteId!)
      showSuccess(t("invitations.toasts.resent"))
    } catch (error) {
      showError(error)
    }
  })

  const revoke = async () => {
    try {
      await revokeMutation.mutateAsync(inviteId!)
      showSuccess(t("invitations.toasts.revoked"))
    } catch (error) {
      showError(error)
    }
  }

  const attributes: DetailAttribute[] = invite
    ? [
        {
          icon: Workflow,
          label: t("invitations.details.registrationFlow"),
          value: invite.registration_flow_name ?? (invite.registration_flow_id ? "—" : t("invitations.details.defaultRegistration")),
        },
        { icon: CalendarDays, label: t("invitations.details.invited"), value: formatDateTime(invite.created_at, "date") },
        { icon: CalendarClock, label: t("invitations.details.expires"), value: formatDateTime(invite.expires_at, "date") },
        { icon: CheckCircle2, label: t("invitations.details.accepted"), value: formatDateTime(invite.used_at, "date") },
      ]
    : []

  return (
    <DetailLayout
      backLabel={t("invitations.details.backLabel")}
      onBack={() => navigate(`/invites`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !invite}
      notFoundTitle={t("invitations.details.notFoundTitle")}
      notFoundDescription={t("invitations.details.notFoundDescription")}
    >
      {invite && (
        <>
          <DetailHeaderCard
            leading={
              <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
                <Mail className="size-6" />
              </div>
            }
            title={invite.invited_email}
            badge={<StatusBadge status={invite.status} />}
            subtitle={
              invite.registration_flow_name
                ? t("invitations.details.subtitleFlow", { flow: invite.registration_flow_name })
                : t("invitations.details.subtitleDefault")
            }
            attributes={attributes}
            actions={
              canResend ? (
                <>
                  <Button
                    data-md-details-edit-button
                    variant="outline"
                    size="sm"
                    className="h-9 gap-2"
                    onClick={resend}
                    disabled={resendMutation.isPending}
                  >
                    <Send className="size-4" />
                    {t("invitations.details.resend")}
                  </Button>
                  {isPending && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
                          <span className="sr-only">{t("common.actions.openActions")}</span>
                          <MoreVertical className="size-4" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem
                          onClick={() => setShowRevoke(true)}
                          className="text-destructive focus:text-destructive"
                        >
                          <Ban className="mr-2 size-4" />
                          {t("invitations.actions.revoke")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </>
              ) : undefined
            }
          />

          <ConfirmationDialog
            open={showRevoke}
            onOpenChange={setShowRevoke}
            onConfirm={revoke}
            title={t("invitations.revokeDialog.title")}
            description={t("invitations.revokeDialog.description", { email: invite.invited_email })}
            confirmText={t("invitations.revokeDialog.confirm")}
            variant="destructive"
            isLoading={revokeMutation.isPending}
          />
        </>
      )}
    </DetailLayout>
  )
}
