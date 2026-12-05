import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { MessageSquare, Phone, ShieldCheck, Trash2 } from "lucide-react"
import { Button } from "@/components/ui/button"
import { FormInputField } from "@/components/form"
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card"
import { ListingItemIcon } from "@/components/details/ListingItemCard"
import { useToast } from "@/hooks/useToast"
import { beginSMSEnrollment, verifySMSEnrollment, disableSMS, fetchMFAStatus } from "@/services/api/mfa"
import { MFASetupShell, ConfirmRemoveDialog, MfaSetupSkeleton, MFA_HUB_ROUTE } from "./MfaShell"

export default function SMSSetupPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const queryClient = useQueryClient()

  const { data, isLoading } = useQuery({ queryKey: ["mfa", "status"], queryFn: fetchMFAStatus, retry: false })
  const enabled = data?.is_sms_available ?? false

  const [step, setStep] = useState<"idle" | "verify">("idle")
  const [phone, setPhone] = useState("")
  const [code, setCode] = useState("")
  const [showDisable, setShowDisable] = useState(false)

  const sendMutation = useMutation({
    mutationFn: (p: string) => beginSMSEnrollment(p),
    onSuccess: () => { setStep("verify"); showSuccess(t("mfa.sms.codeSent")) },
  })
  // Send and verify errors show on their field, not as toasts (UIX-111).

  const verifyMutation = useMutation({
    mutationFn: (vars: { phone: string; code: string }) => verifySMSEnrollment(vars.phone, vars.code),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["mfa", "status"] })
      showSuccess(t("mfa.sms.enabled"))
      navigate(MFA_HUB_ROUTE)
    },
  })

  const disableMutation = useMutation({
    mutationFn: disableSMS,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["mfa", "status"] })
      showSuccess(t("mfa.sms.removed"))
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
          onConfirm={() => disableMutation.mutate()}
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
          <CardContent className="space-y-4">
            <FormInputField
              id="phone"
              label={t("mfa.sms.phoneLabel")}
              type="tel"
              placeholder={t("mfa.sms.phonePlaceholder")}
              value={phone}
              error={sendMutation.error?.message}
              onChange={(e) => setPhone(e.target.value)}
              description={t("mfa.sms.phoneDescription")}
            />
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={() => navigate(MFA_HUB_ROUTE)}>{t("common.actions.cancel")}</Button>
              <Button onClick={() => sendMutation.mutate(phone.trim())} disabled={!phone.trim() || sendMutation.isPending}>
                <Phone className="mr-2 size-4" />
                {sendMutation.isPending ? t("mfa.sms.sending") : t("mfa.sms.send")}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {step === "verify" && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("mfa.sms.verifyTitle")}</CardTitle>
          <CardDescription>{t("mfa.sms.verifyDescription", { phone })}</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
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
            <div className="flex justify-between gap-2">
              <Button variant="ghost" onClick={() => { setStep("idle"); setCode("") }}>{t("common.actions.back")}</Button>
              <Button disabled={code.length !== 6 || verifyMutation.isPending} onClick={() => verifyMutation.mutate({ phone, code })}>
                {verifyMutation.isPending ? t("mfa.sms.verifying") : t("mfa.sms.verifyAndEnable")}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}
    </MFASetupShell>
  )
}
