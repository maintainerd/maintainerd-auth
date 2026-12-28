import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Eye, Send, Ban } from "lucide-react"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useResendInvite, useRevokeInvite } from "@/hooks/useInvites"
import { useToast } from "@/hooks/useToast"
import type { Invite } from "@/services/api/invites/types"

interface InviteActionsProps {
  invite: Invite
}

export function InviteActions({ invite }: InviteActionsProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const resendMutation = useResendInvite()
  const revokeMutation = useRevokeInvite()

  const items: RowActionItem[] = [
    {
      key: "view",
      label: t("invitations.actions.viewDetails"),
      icon: Eye,
      onSelect: () => navigate(`/invites/${invite.invite_id}`),
    },
  ]

  // A pending invitation is sent again or withdrawn, an expired one sent again (IDP-053).
  if (invite.status === "pending" || invite.status === "expired") {
    items.push(
      {
        key: "resend",
        label: t("invitations.actions.resend"),
        icon: Send,
        onSelect: async () => {
          try {
            await resendMutation.mutateAsync(invite.invite_id)
            showSuccess(t("invitations.toasts.resent"))
          } catch (error) {
            showError(error)
          }
        },
      },
    )
  }
  if (invite.status === "pending") {
    items.push(
      {
        key: "revoke",
        label: t("invitations.actions.revoke"),
        icon: Ban,
        destructive: true,
        separatorBefore: true,
        onSelect: async () => {
          try {
            await revokeMutation.mutateAsync(invite.invite_id)
            showSuccess(t("invitations.toasts.revoked"))
          } catch (error) {
            showError(error)
          }
        },
        confirm: {
          title: t("invitations.revokeDialog.title"),
          description: t("invitations.revokeDialog.description", { email: invite.invited_email }),
          confirmText: t("invitations.revokeDialog.confirm"),
        },
      },
    )
  }

  return <RowActions items={items} />
}
