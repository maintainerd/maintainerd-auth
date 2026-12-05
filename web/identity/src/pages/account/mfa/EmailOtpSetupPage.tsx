import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Mail, ShieldCheck, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { FormCodeField, FormEmailField } from "@/components/inputs"
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { beginEmailOtpEnrollment, verifyEmailOtpEnrollment, disableEmailOtp, fetchMFAStatus } from "@/services/api/mfa"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton, MFA_HUB_ROUTE } from "./MfaShell"

export default function EmailOtpSetupPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { account } = useAuth()
  const { showSuccess, showError } = useToast()
  const queryClient = useQueryClient()

  const { data, isLoading } = useQuery({ queryKey: ["mfa", "status"], queryFn: fetchMFAStatus, retry: false })
  const enabled = data?.is_email_otp_available ?? false

  const [step, setStep] = useState<"idle" | "verify">("idle")
  const [email, setEmail] = useState(account?.email ?? "")
  const [code, setCode] = useState("")
  const [showDisable, setShowDisable] = useState(false)

  const sendMutation = useMutation({
    mutationFn: (e: string) => beginEmailOtpEnrollment(e),
    onSuccess: () => { setStep("verify"); showSuccess(t("mfa.emailOtp.codeSent")) },
  })
  // Send and verify errors show on their field, not as toasts (UIX-111).

  const verifyMutation = useMutation({
    mutationFn: (vars: { email: string; code: string }) => verifyEmailOtpEnrollment(vars.email, vars.code),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["mfa", "status"] })
      showSuccess(t("mfa.emailOtp.enabled"))
      navigate(MFA_HUB_ROUTE)
    },
  })

  const disableMutation = useMutation({
    mutationFn: disableEmailOtp,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["mfa", "status"] })
      showSuccess(t("mfa.emailOtp.removed"))
      navigate(MFA_HUB_ROUTE)
    },
    onError: (e) => showError(e),
  })

  if (isLoading) {
    return <MFASetupShell><MfaSetupSkeleton /></MFASetupShell>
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
          onConfirm={() => disableMutation.mutate()}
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
          <CardContent className="space-y-4">
            <FormEmailField
              id="email"
              label={t("mfa.emailOtp.emailLabel")}
              placeholder={t("mfa.emailOtp.emailPlaceholder")}
              value={email}
              error={sendMutation.error?.message}
              onChange={(e) => setEmail(e.target.value)}
              description={t("mfa.emailOtp.emailDescription")}
            />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => navigate(MFA_HUB_ROUTE)}>{t("common.actions.cancel")}</Button>
              <Button onClick={() => sendMutation.mutate(email.trim())} disabled={!email.trim() || sendMutation.isPending}>
                <Mail className="mr-2 size-4" />
                {sendMutation.isPending ? t("mfa.emailOtp.sending") : t("mfa.emailOtp.send")}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {step === "verify" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("mfa.emailOtp.verifyTitle")}</CardTitle>
          <CardDescription>{t("mfa.emailOtp.verifyDescription", { email })}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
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
            <div className="flex justify-between gap-2">
              <Button variant="ghost" onClick={() => { setStep("idle"); setCode("") }}>{t("common.actions.back")}</Button>
              <Button disabled={code.length !== 6 || verifyMutation.isPending} onClick={() => verifyMutation.mutate({ email, code })}>
                {verifyMutation.isPending ? t("mfa.emailOtp.verifying") : t("mfa.emailOtp.verifyAndEnable")}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}
    </MFASetupShell>
  )
}
