import { useEffect, useState } from "react"
import { ExternalLink, ShieldCheck } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import { getAssertion } from "@/lib/webauthn"
import { MFA_METHOD_META as METHOD_META, extractMFACode } from "@/lib/mfaMethods"
import { useToast } from "@/hooks/useToast"
import { useAppSelector } from "@/store/hooks"
import { openIdentityAccount } from "@/lib/identityAccountUrl"
import { beginWebAuthnAuthentication, issueStepUpChallenge, sendStepUpSMS, sendStepUpEmailOtp, verifyStepUp, fetchMFAStatus } from "@/services/api/mfa"
import { useMutation, useQuery } from "@tanstack/react-query"

interface StepUpDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Called once verification succeeds and the session cookie is elevated (acr=2). */
  onVerified: () => void
  /** Called when the user dismisses the dialog without verifying. */
  onCancel?: () => void
  title?: string
  description?: string
}

/**
 * Prompts the user to re-confirm their identity with a second factor; the
 * backend then elevates the session cookie. Gates sensitive actions the backend protects with
 * step-up (acr=2) — both self-service (delete account, revoke sessions) and, via
 * the global step-up interceptor, admin actions (assign role, delete user, …).
 */
export function StepUpDialog({ open, onOpenChange, onVerified, onCancel, title, description }: StepUpDialogProps) {
  const { t } = useTranslation()
  const { showError } = useToast()
  const identityUrl = useAppSelector((state) => state.tenant.identityUrl)
  const [challengeToken, setChallengeToken] = useState("")
  const [methods, setMethods] = useState<string[]>([])
  const [method, setMethod] = useState("")
  const [code, setCode] = useState("")
  const [smsSent, setSmsSent] = useState(false)
  const [emailOtpSent, setEmailOtpSent] = useState(false)

  const challengeMutation = useMutation({
    mutationFn: issueStepUpChallenge,
    onSuccess: (res) => {
      const allowed = res.allowed_methods?.filter((m) => METHOD_META[m]) ?? []
      setChallengeToken(res.challenge_token)
      setMethods(allowed)
      setMethod(allowed[0] ?? "")
    },
    onError: (e) => { showError(e); onOpenChange(false) },
  })

  const smsMutation = useMutation({
    mutationFn: sendStepUpSMS,
    onSuccess: () => setSmsSent(true),
    onError: (e) => showError(e),
  })

  const emailOtpMutation = useMutation({
    mutationFn: sendStepUpEmailOtp,
    onSuccess: () => setEmailOtpSent(true),
    onError: (e) => showError(e),
  })

  const verifyMutation = useMutation({
    mutationFn: async () => {
      if (METHOD_META[method]?.webauthn) {
        const options = await beginWebAuthnAuthentication()
        const assertion = await getAssertion(options)
        return verifyStepUp(challengeToken, method, { assertion })
      }
      return verifyStepUp(challengeToken, method, { code: extractMFACode(method, code) })
    },
    onSuccess: () => { onVerified(); onOpenChange(false) },
    // Shown inline next to the code (UIX-017): a toast is missed by screen
    // readers and disappears while the user is still typing.
    onError: () => undefined,
  })
  const verifyError = verifyMutation.error
    ? (verifyMutation.error instanceof Error ? verifyMutation.error.message : t("components.stepUp.verifyFailed"))
    : null

  // Reset and request a fresh challenge each time the dialog opens.
  useEffect(() => {
    if (open) {
      setChallengeToken(""); setMethods([]); setMethod(""); setCode(""); setSmsSent(false); setEmailOtpSent(false)
      challengeMutation.mutate()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  // Treat any close-without-verify as a cancellation so callers (and the global
  // step-up bridge) can settle their pending promise.
  const handleOpenChange = (next: boolean) => {
    if (!next && !verifyMutation.isSuccess) onCancel?.()
    onOpenChange(next)
  }

  // The tenant's authenticator code length. This dialog runs for an
  // authenticated user, so the policy is readable here — unlike the login second
  // step, which has to be told. Assuming 6 would make step-up impossible on a
  // totp_digits=8 tenant: the submit button never enables.
  const { data: mfaStatus } = useQuery({
    queryKey: ["mfa", "status"],
    queryFn: fetchMFAStatus,
    enabled: open,
    staleTime: 5 * 60 * 1000,
  })
  // Only the authenticator honours the digit policy; SMS and email OTP are
  // always 6, set by the sender's own format.
  const codeLength = method === "totp" ? (mfaStatus?.totp_digits ?? 6) : 6

  const meta = METHOD_META[method]
  const isWebAuthn = meta?.webauthn ?? false
  const numeric = meta?.numeric ?? false
  const canSubmit = isWebAuthn
    ? !verifyMutation.isPending
    : Boolean(method) && Boolean(code.trim()) && !verifyMutation.isPending && (!numeric || code.length === codeLength)

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <ShieldCheck className="size-5 text-muted-foreground" />
            {title ?? t("components.stepUp.title")}
          </DialogTitle>
          <DialogDescription>
            {description ?? t("components.stepUp.description")}
          </DialogDescription>
        </DialogHeader>

        {challengeMutation.isPending ? (
          <p className="py-8 text-center text-sm text-muted-foreground">{t("components.stepUp.preparing")}</p>
        ) : methods.length === 0 ? (
          <div className="flex flex-col items-center gap-3 py-6 text-center">
            <p className="text-sm text-muted-foreground">
              {t("components.stepUp.noFactor")}
            </p>
            <Button variant="outline" size="sm" onClick={() => openIdentityAccount(identityUrl, "mfa")}>
              {t("components.stepUp.setUpFactor")}
              <ExternalLink className="ml-2 size-3.5" />
            </Button>
          </div>
        ) : (
          <div className="space-y-4">
            {methods.length > 1 && (
              <div className="space-y-2">
                <Label id="stepup-method-label">{t("components.stepUp.method")}</Label>
                <div className="grid gap-2" role="radiogroup" aria-labelledby="stepup-method-label">
                  {methods.map((m) => {
                    const Icon = METHOD_META[m].icon
                    const selected = m === method
                    return (
                      <button
                        key={m}
                        type="button"
                        role="radio"
                        aria-checked={selected}
                        onClick={() => { setMethod(m); setCode(""); setSmsSent(false); setEmailOtpSent(false); verifyMutation.reset() }}
                        className={cn(
                          "flex items-center gap-3 rounded-lg border p-3 text-left text-sm transition-colors",
                          selected ? "border-primary bg-accent" : "hover:bg-accent/50",
                        )}
                      >
                        <Icon className="size-4 text-muted-foreground" />
                        <span className="font-medium">{METHOD_META[m].label}</span>
                      </button>
                    )
                  })}
                </div>
              </div>
            )}

            {isWebAuthn ? (
              <p className="rounded-lg border bg-muted/40 p-3 text-sm text-muted-foreground">
                {t("components.stepUp.passkeyHint")}
              </p>
            ) : (
              <>
                {method === "sms" && (
                  <Button variant="outline" size="sm" onClick={() => smsMutation.mutate()} disabled={smsMutation.isPending}>
                    {smsMutation.isPending ? t("components.stepUp.sending") : smsSent ? t("components.stepUp.resendCode") : t("components.stepUp.sendSms")}
                  </Button>
                )}
                {method === "email_otp" && (
                  <Button variant="outline" size="sm" onClick={() => emailOtpMutation.mutate()} disabled={emailOtpMutation.isPending}>
                    {emailOtpMutation.isPending ? t("components.stepUp.sending") : emailOtpSent ? t("components.stepUp.resendCode") : t("components.stepUp.sendEmail")}
                  </Button>
                )}

                <div className="space-y-2">
                  <Label htmlFor="stepup-code">{numeric ? t("components.stepUp.methodCode", { method: meta?.label }) : (meta?.label ?? t("components.stepUp.code"))}</Label>
                  <Input
                    id="stepup-code"
                    inputMode={numeric ? "numeric" : "text"}
                    autoComplete="one-time-code"
                    placeholder={numeric ? "000000" : t("components.stepUp.backupPlaceholder")}
                    className={numeric ? "font-mono tracking-[0.4em] text-center" : "font-mono"}
                    value={code}
                    aria-invalid={verifyError ? true : undefined}
                    aria-describedby={verifyError ? "stepup-error" : undefined}
                    onChange={(e) => setCode(numeric ? e.target.value.replace(/\D/g, "").slice(0, codeLength) : e.target.value)}
                  />
                  {method === "backup_code" && (
                    <p className="text-xs text-muted-foreground">
                      {t("components.stepUp.backupHint")}
                    </p>
                  )}
                </div>
              </>
            )}
            {verifyError && (
              <p id="stepup-error" role="alert" className="text-sm text-destructive">
                {verifyError}
              </p>
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="ghost" onClick={() => handleOpenChange(false)}>{t("common.actions.cancel")}</Button>
          <Button onClick={() => verifyMutation.mutate()} disabled={!canSubmit}>
            {verifyMutation.isPending
              ? (isWebAuthn ? t("components.stepUp.waitingForDevice") : t("components.stepUp.verifying"))
              : (isWebAuthn ? t("components.stepUp.usePasskey") : t("components.stepUp.verify"))}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
