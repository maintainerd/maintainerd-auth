import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { MessageSquare, Phone, ShieldCheck, Trash2 } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@maintainerd/maintainerd-ui"
import { LoadFailed } from "@/components/LoadFailed"
import { FormInputField } from "@/components/form"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useMfaStatus, useBeginSmsEnrollment, useVerifySmsEnrollment, useDisableSms } from "@/hooks/useMfa"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton, MFA_HUB_ROUTE } from "./MfaShell"

export default function SMSSetupPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()

  const { data, isLoading, isError, refetch } = useMfaStatus({ retry: false })
  const enabled = data?.is_sms_available ?? false

  const [step, setStep] = useState<"idle" | "verify">("idle")
  const [phone, setPhone] = useState("")
  const [phoneError, setPhoneError] = useState<string>()
  const [code, setCode] = useState("")
  const [showDisable, setShowDisable] = useState(false)

  const sendMutation = useBeginSmsEnrollment({
    onSuccess: () => { setStep("verify"); showSuccess(t("mfa.sms.codeSent")) },
  })
  // Send and verify errors show on their field, not as toasts (UIX-111).

  const verifyMutation = useVerifySmsEnrollment({
    onSuccess: () => {
      showSuccess(t("mfa.sms.enabled"))
      navigate(MFA_HUB_ROUTE)
    },
  })

  const disableMutation = useDisableSms({
    onSuccess: () => {
      showSuccess(t("mfa.sms.removed"))
      navigate(MFA_HUB_ROUTE)
    },
    onError: (e) => showError(e),
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const send = useMutateOnce(sendMutation.mutateAsync)
  const verify = useMutateOnce(verifyMutation.mutateAsync)
  const disable = useMutateOnce(disableMutation.mutateAsync)

  // Without the country code no provider can deliver the message (AUN-033).
  const requestCode = () => {
    if (phone.trim().startsWith("+")) void send(phone.trim())
    else setPhoneError(t("mfa.sms.countryCode"))
  }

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
                <CardTitle className="text-base">{t("mfa.sms.activeTitle")}</CardTitle>
                <CardDescription>{t("mfa.sms.activeDescription")}</CardDescription>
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
              <Trash2 className="mr-2 size-4" /> {t("mfa.sms.remove")}
            </Button>
          </CardContent>
        </Card>

        <ConfirmRemoveDialog
          open={showDisable}
          onOpenChange={setShowDisable}
          onConfirm={() => void disable()}
          title={t("mfa.sms.remove")}
          description={t("mfa.sms.removeDescription")}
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
                <MessageSquare className="size-5 text-muted-foreground" />
              </ListingItemIcon>
              <div>
                <CardTitle className="text-base">{t("mfa.sms.setupTitle")}</CardTitle>
                <CardDescription>{t("mfa.sms.setupDescription")}</CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); if (phone.trim()) requestCode() }}
            >
            <FormInputField
              id="phone"
              label={t("mfa.sms.phoneLabel")}
              type="tel"
              placeholder={t("mfa.sms.phonePlaceholder")}
              value={phone}
              error={phoneError ?? sendMutation.error?.message}
              onChange={(e) => { setPhone(e.target.value); setPhoneError(undefined) }}
              description={t("mfa.sms.phoneDescription")}
            />
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <Button type="button" variant="outline" onClick={() => navigate(MFA_HUB_ROUTE)}>{t("common.actions.cancel")}</Button>
              <Button type="submit" disabled={!phone.trim() || sendMutation.isPending}>
                <Phone className="mr-2 size-4" />
                {sendMutation.isPending ? t("mfa.sms.sending") : t("mfa.sms.send")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>
      )}

      {step === "verify" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("mfa.sms.verifyTitle")}</CardTitle>
          <CardDescription>{t("mfa.sms.verifyDescription", { phone })}</CardDescription>
          </CardHeader>
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); if (code.length === 6) void verify({ phone, code }) }}
            >
            <FormInputField
              id="sms-code"
              label={t("mfa.sms.codeLabel")}
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="000000"
              maxLength={6}
              className="text-center font-mono tracking-[0.5em]"
              value={code}
              error={verifyMutation.error?.message}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
            />
            <div className="flex flex-wrap justify-between gap-2">
              <Button type="button" variant="ghost" onClick={() => { setStep("idle"); setCode("") }}>{t("common.actions.back")}</Button>
              <Button disabled={code.length !== 6 || verifyMutation.isPending} type="submit">
                {verifyMutation.isPending ? t("mfa.sms.verifying") : t("mfa.sms.verifyAndEnable")}
              </Button>
            </div>
            </form>
          </CardContent>
        </Card>
      )}
    </MFASetupShell>
  )
}
