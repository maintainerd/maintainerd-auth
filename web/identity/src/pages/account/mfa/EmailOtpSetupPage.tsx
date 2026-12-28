import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Mail, ShieldCheck, Trash2 } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@maintainerd/maintainerd-ui"
import { LoadFailed } from "@/components/LoadFailed"
import { FormCodeField, FormEmailField } from "@/components/inputs"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useMfaStatus, useBeginEmailOtpEnrollment, useVerifyEmailOtpEnrollment, useDisableEmailOtp } from "@/hooks/useMfa"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton, MFA_HUB_ROUTE } from "./MfaShell"

export default function EmailOtpSetupPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { account } = useAuth()
  const { showSuccess, showError } = useToast()

  const { data, isLoading, isError, refetch } = useMfaStatus({ retry: false })
  const enabled = data?.is_email_otp_available ?? false

  const [step, setStep] = useState<"idle" | "verify">("idle")
  const [email, setEmail] = useState(account?.email ?? "")
  const [code, setCode] = useState("")
  const [showDisable, setShowDisable] = useState(false)

  const sendMutation = useBeginEmailOtpEnrollment({
    onSuccess: () => { setStep("verify"); showSuccess(t("mfa.emailOtp.codeSent")) },
  })
  // Send and verify errors show on their field, not as toasts (UIX-111).

  const verifyMutation = useVerifyEmailOtpEnrollment({
    onSuccess: () => {
      showSuccess(t("mfa.emailOtp.enabled"))
      navigate(MFA_HUB_ROUTE)
    },
  })

  const disableMutation = useDisableEmailOtp({
    onSuccess: () => {
      showSuccess(t("mfa.emailOtp.removed"))
      navigate(MFA_HUB_ROUTE)
    },
    onError: (e) => showError(e),
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const send = useMutateOnce(sendMutation.mutateAsync)
  const verify = useMutateOnce(verifyMutation.mutateAsync)
  const disable = useMutateOnce(disableMutation.mutateAsync)

  if (isLoading) {
    return <MFASetupShell><MfaSetupSkeleton /></MFASetupShell>
  }
  // Unread, every factor would look switched off.
  if (isError) {
    return <MFASetupShell><LoadFailed onRetry={() => void refetch()} /></MFASetupShell>
  }

  // ── Manage (already enabled) ──────────────────────────────────────────────
  if (enabled) {
    return (
      <MFASetupShell>
        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <ListingItemIcon className="size-10 text-success-text">
                <ShieldCheck className="size-5" />
              </ListingItemIcon>
              <div>
                <CardTitle className="text-base">{t("mfa.emailOtp.activeTitle")}</CardTitle>
                <CardDescription>{t("mfa.emailOtp.activeDescription")}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <Button
              variant="outline"
              className="text-destructive hover:text-destructive"
              onClick={() => setShowDisable(true)}
              disabled={disableMutation.isPending}
            >
              <Trash2 className="mr-2 size-4" /> {t("mfa.emailOtp.remove")}
            </Button>
          </CardContent>
        </Card>

        <ConfirmRemoveDialog
          open={showDisable}
          onOpenChange={setShowDisable}
          onConfirm={() => void disable()}
          title={t("mfa.emailOtp.remove")}
          description={t("mfa.emailOtp.removeDescription")}
          isLoading={disableMutation.isPending}
        />
      </MFASetupShell>
    )
  }

  // ── Setup wizard ──────────────────────────────────────────────────────────
  return (
    <MFASetupShell>
      {step === "idle" && (
        <Card>
          <CardHeader>
            <div className="flex items-center gap-3">
              <ListingItemIcon className="size-10">
                <Mail className="size-5 text-muted-foreground" />
              </ListingItemIcon>
              <div>
                <CardTitle className="text-base">{t("mfa.emailOtp.setupTitle")}</CardTitle>
                <CardDescription>{t("mfa.emailOtp.setupDescription")}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); if (email.trim()) void send(email.trim()) }}
            >
            <FormEmailField
              id="email"
              label={t("mfa.emailOtp.emailLabel")}
              placeholder={t("mfa.emailOtp.emailPlaceholder")}
              value={email}
              error={sendMutation.error?.message}
              onChange={(e) => setEmail(e.target.value)}
              description={t("mfa.emailOtp.emailDescription")}
            />
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <Button type="button" variant="outline" onClick={() => navigate(MFA_HUB_ROUTE)}>{t("common.actions.cancel")}</Button>
              <Button type="submit" disabled={!email.trim() || sendMutation.isPending}>
                <Mail className="mr-2 size-4" />
                {sendMutation.isPending ? t("mfa.emailOtp.sending") : t("mfa.emailOtp.send")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>
      )}

      {step === "verify" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("mfa.emailOtp.verifyTitle")}</CardTitle>
          <CardDescription>{t("mfa.emailOtp.verifyDescription", { email })}</CardDescription>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); if (code.length === 6) void verify({ email, code }) }}
            >
            <FormCodeField
              id="email-otp-code"
              label={t("mfa.emailOtp.codeLabel")}
              numeric
              placeholder="000000"
              maxLength={6}
              value={code}
              error={verifyMutation.error?.message}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
            />
            <div className="flex flex-wrap justify-between gap-2">
              <Button type="button" variant="ghost" onClick={() => { setStep("idle"); setCode("") }}>{t("common.actions.back")}</Button>
              <Button disabled={code.length !== 6 || verifyMutation.isPending} type="submit">
                {verifyMutation.isPending ? t("mfa.emailOtp.verifying") : t("mfa.emailOtp.verifyAndEnable")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>
      )}
    </MFASetupShell>
  )
}
