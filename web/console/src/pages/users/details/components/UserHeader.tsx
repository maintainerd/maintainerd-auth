import { useState } from "react"
import {
  Edit,
  Trash2,
  MoreVertical,
  CheckCircle2,
  Phone,
  ShieldOff,
  KeyRound,
  Eraser,
  LockOpen, MailCheck, Smartphone } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import {
  Button,
  DropdownMenu,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@maintainerd/maintainerd-ui"
import { DropdownMenuContent } from "@/components/dropdown-menu"
import { DeleteConfirmationDialog, ConfirmationDialog } from "@/components/dialog"
import {
  useDeleteUser,
  useVerifyUserEmail,
  useVerifyUserPhone,
  useResetUserMfa,
  useUpdateUserStatus,
  useForcePasswordChange,
  useCreateErasureRequest,
  useUnlockUser,
} from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useAuth } from "@/hooks/useAuth"
import { useCan, useUserAccess } from "@/hooks/useAccess"
import { USER_MFA_RESET } from "@/lib/access"
import { useStatusLabel } from "@/components/badges"
import { STATUS_ACTIONS } from "../../components/userStatusActions"
import type { User, UserStatus } from "@/services/api/users/types"

interface UserHeaderProps {
  user: User
  userId: string
}

/** Edit and the menu of everything an administrator can do with a user, with their dialogs. */
export function UserHeader({ user, userId }: UserHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const mayResetMfa = useCan(USER_MFA_RESET)
  const deleteUserMutation = useDeleteUser()
  const verifyEmailMutation = useVerifyUserEmail()
  const verifyPhoneMutation = useVerifyUserPhone()
  const resetMfaMutation = useResetUserMfa()
  const updateStatusMutation = useUpdateUserStatus()
  const forcePasswordChangeMutation = useForcePasswordChange()
  const erasureRequestMutation = useCreateErasureRequest()
  const unlockMutation = useUnlockUser()
  const { canUpdate, canDelete } = useUserAccess(userId)
  const statusLabel = useStatusLabel()
  // The server refuses self-deletion (IDP-037); say so instead of offering it.
  const isSelf = useAuth().account?.user_id === userId
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [showVerifyEmailDialog, setShowVerifyEmailDialog] = useState(false)
  const [showVerifyPhoneDialog, setShowVerifyPhoneDialog] = useState(false)
  const [showResetMfaDialog, setShowResetMfaDialog] = useState(false)
  const [showForcePasswordDialog, setShowForcePasswordDialog] = useState(false)
  const [showUnlockDialog, setShowUnlockDialog] = useState(false)
  const [showErasureDialog, setShowErasureDialog] = useState(false)
  const [statusAction, setStatusAction] = useState<{ status: UserStatus; title: string; description: string } | null>(null)

  const runAction = async (mutate: () => Promise<unknown>, successMessage: string) => {
    try {
      await mutate()
      showSuccess(successMessage)
    } catch (error) {
      showError(error)
    }
  }

  const handleDelete = async () => {
    try {
      await deleteUserMutation.mutateAsync(userId)
      showSuccess(t("users.toasts.deleted"))
      navigate(`/users`)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <div className="flex shrink-0 items-center gap-2">
        {canUpdate && (
          <Button
            data-md-details-edit-button
            variant="outline"
            size="sm"
            className="h-9 gap-2"
            onClick={() =>
              navigate(`/users/${userId}/edit`, {
                state: { from: `/users/${userId}`, backLabel: t("users.header.backToUserDetails") },
              })
            }
          >
            <Edit className="size-4" />
            {t("users.header.edit")}
          </Button>
        )}
        {(canUpdate || canDelete) && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button data-md-details-menu-button variant="outline" size="sm" className="h-9 w-9 p-0">
              <span className="sr-only">{t("common.actions.openActions")}</span>
              <MoreVertical className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {canUpdate && (
              <>
                {(STATUS_ACTIONS[user.status] ?? []).map((action) => (
                  <DropdownMenuItem
                    key={action.status}
                    onClick={() => setStatusAction({ status: action.status, title: t(action.labelKey), description: t(action.descriptionKey) })}
                  >
                    <action.icon className="mr-2 size-4" />
                    {t(action.labelKey)}
                  </DropdownMenuItem>
                ))}
                <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => setShowVerifyEmailDialog(true)}>
              <CheckCircle2 className="mr-2 size-4" />
              {t("users.header.markEmailVerified")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setShowVerifyPhoneDialog(true)}>
              <Phone className="mr-2 size-4" />
              {t("users.header.markPhoneVerified")}
            </DropdownMenuItem>
            {mayResetMfa && <DropdownMenuItem onClick={() => setShowResetMfaDialog(true)}>
              <ShieldOff className="mr-2 size-4" />
              {t("users.header.resetMfa")}
            </DropdownMenuItem>}
            <DropdownMenuItem onClick={() => setShowForcePasswordDialog(true)}>
              <KeyRound className="mr-2 size-4" />
              {t("users.header.forcePasswordChange")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setShowUnlockDialog(true)}>
              <LockOpen className="mr-2 size-4" />
              {t("users.header.unlockAccount")}
            </DropdownMenuItem>
              </>
            )}
            {canDelete && (
              <>
                {canUpdate && <DropdownMenuSeparator />}
                <DropdownMenuItem
                  onClick={() => setShowErasureDialog(true)}
                  className="text-destructive focus:text-destructive"
                >
                  <Eraser className="mr-2 size-4" />
                  {t("users.header.eraseUserData")}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                {isSelf ? (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <span className="block">
                        <DropdownMenuItem disabled className="text-destructive">
                          <Trash2 className="mr-2 size-4" />
                          {t("users.actions.delete")}
                          <span className="sr-only">{t("users.actions.deleteSelfHint")}</span>
                        </DropdownMenuItem>
                      </span>
                    </TooltipTrigger>
                    <TooltipContent side="left">{t("users.actions.deleteSelfHint")}</TooltipContent>
                  </Tooltip>
                ) : (
                  <DropdownMenuItem
                    onClick={() => setShowDeleteDialog(true)}
                    className="text-destructive focus:text-destructive"
                  >
                    <Trash2 className="mr-2 size-4" />
                    {t("users.actions.delete")}
                  </DropdownMenuItem>
                )}
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
        )}
      </div>

      <DeleteConfirmationDialog
        open={showDeleteDialog}
        onOpenChange={setShowDeleteDialog}
        onConfirm={handleDelete}
        title={t("users.deleteDialog.title")}
        description={t("users.header.deleteDescription")}
        itemName={user.fullname || user.username}
        isDeleting={deleteUserMutation.isPending}
      />

      <ConfirmationDialog
        open={showVerifyEmailDialog}
        onOpenChange={setShowVerifyEmailDialog}
        onConfirm={() => runAction(() => verifyEmailMutation.mutateAsync(userId), t("users.header.emailVerified"))}
        icon={MailCheck}
        title={t("users.header.verifyEmailTitle")}
        description={t("users.header.verifyEmailDescription")}
        isLoading={verifyEmailMutation.isPending}
      />

      <ConfirmationDialog
        open={showVerifyPhoneDialog}
        onOpenChange={setShowVerifyPhoneDialog}
        onConfirm={() => runAction(() => verifyPhoneMutation.mutateAsync(userId), t("users.header.phoneVerified"))}
        icon={Smartphone}
        title={t("users.header.verifyPhoneTitle")}
        description={t("users.header.verifyPhoneDescription")}
        isLoading={verifyPhoneMutation.isPending}
      />

      <ConfirmationDialog
        open={showResetMfaDialog}
        onOpenChange={setShowResetMfaDialog}
        onConfirm={() => runAction(() => resetMfaMutation.mutateAsync(userId), t("users.header.mfaReset"))}
        icon={Smartphone}
        title={t("users.header.resetMfa")}
        description={t("users.header.resetMfaDescription")}
        confirmText={t("users.header.resetMfa")}
        isLoading={resetMfaMutation.isPending}
      />

      <ConfirmationDialog
        open={showForcePasswordDialog}
        onOpenChange={setShowForcePasswordDialog}
        onConfirm={() => runAction(() => forcePasswordChangeMutation.mutateAsync(userId), t("users.header.passwordChangeForced"))}
        icon={KeyRound}
        title={t("users.header.forcePasswordChange")}
        description={t("users.header.forcePasswordDescription")}
        confirmText={t("users.header.forcePasswordConfirm")}
        isLoading={forcePasswordChangeMutation.isPending}
      />

      <ConfirmationDialog
        open={showUnlockDialog}
        onOpenChange={setShowUnlockDialog}
        onConfirm={() => runAction(() => unlockMutation.mutateAsync(userId), t("users.header.unlocked"))}
        icon={LockOpen}
        title={t("users.header.unlockAccount")}
        description={t("users.header.unlockDescription")}
        confirmText={t("users.header.unlockConfirm")}
        isLoading={unlockMutation.isPending}
      />

      <ConfirmationDialog
        open={!!statusAction}
        onOpenChange={(open) => { if (!open) setStatusAction(null) }}
        onConfirm={() => {
          if (!statusAction) return
          runAction(
            () => updateStatusMutation.mutateAsync({ userId, data: { status: statusAction.status } }),
            t("users.toasts.statusUpdated", { status: statusLabel(statusAction.status) }),
          ).then(() => setStatusAction(null))
        }}
        title={statusAction?.title ?? ""}
        description={statusAction?.description ?? ""}
        // Suspend/Deactivate are disruptive (immediate logout, blocks sign-in) →
        // red confirm. Activate is restorative → normal confirm.
        variant={statusAction && statusAction.status !== "active" ? "destructive" : "default"}
        confirmText={statusAction?.status === "active" ? t("users.header.confirmActivate") : statusAction?.status === "suspended" ? t("users.header.confirmSuspend") : t("users.header.confirmDeactivate")}
        isLoading={updateStatusMutation.isPending}
      />

      <DeleteConfirmationDialog
        open={showErasureDialog}
        onOpenChange={setShowErasureDialog}
        onConfirm={() =>
          runAction(
            () => erasureRequestMutation.mutateAsync(userId),
            t("users.toasts.erasureRequested"),
          ).then(() => setShowErasureDialog(false))
        }
        title={t("users.header.eraseUserData")}
        description={t("users.header.eraseDescription")}
        itemName={user.fullname || user.username}
        confirmLabel={t("users.erasureDialog.confirm")}
        isDeleting={erasureRequestMutation.isPending}
      />

    </>
  )
}
