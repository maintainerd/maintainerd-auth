import { useEffect, useState } from "react"
import { ExternalLink, ShieldCheck } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Label,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  cn,
} from "@maintainerd/maintainerd-ui"
import { FormCodeField } from "@/components/inputs"
import { MFA_METHOD_META as METHOD_META } from "@maintainerd/auth-platform/lib/mfaMethods"
import { useToast } from "@/hooks/useToast"
import { errorCode } from "@/services/api/errors"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useMfaStatus } from "@/hooks/useMfa"
import { useStepUpChallenge, useSendStepUpSms, useSendStepUpEmailOtp, useVerifyStepUp } from "@/hooks/useStepUp"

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
  const [challengeToken, setChallengeToken] = useState("")
  const [methods, setMethods] = useState<string[]>([])
  const [method, setMethod] = useState("")
  const [code, setCode] = useState("")
  const [smsSent, setSmsSent] = useState(false)
  const [emailOtpSent, setEmailOtpSent] = useState(false)

  const challengeMutation = useStepUpChallenge({
    onSuccess: (res) => {
      const allowed = res.allowed_methods?.filter((m) => METHOD_META[m]) ?? []
      setChallengeToken(res.challenge_token)
      setMethods(allowed)
      setMethod(allowed[0] ?? "")
    },
    // handleOpenChange, not the raw prop: closing via onOpenChange skips
    // onCancel, so the step-up bridge's pending promise never settles. One
    // failed challenge then wedged EVERY later step-up action — revoke
    // sessions, delete account — until a full page reload.
    // An account without a second factor gets the way to set one up (UIX-335).
    onError: (e) => {
      if (errorCode(e) === "no_second_factor") return
      showError(e)
      handleOpenChange(false)
    },
  })

  // Sending and verifying fail inline, next to the code, like the console's
  // dialog: a toast is missed by screen readers and vanishes mid-typing (UIX-111).
  const smsMutation = useSendStepUpSms({
    onSuccess: () => setSmsSent(true),
  })

  const emailOtpMutation = useSendStepUpEmailOtp({
    onSuccess: () => setEmailOtpSent(true),
  })

  const verifyMutation = useVerifyStepUp({
    onSuccess: () => { onVerified(); onOpenChange(false) },
  })
  // A second click while a request is in flight is ignored (UIX-306).
  const verify = useMutateOnce(verifyMutation.mutateAsync)
  const sendSms = useMutateOnce(smsMutation.mutateAsync)
  const sendEmailOtp = useMutateOnce(emailOtpMutation.mutateAsync)
  const failed = verifyMutation.error ?? smsMutation.error ?? emailOtpMutation.error
  const inlineError = failed ? (failed instanceof Error && failed.message ? failed.message : t("components.stepUp.verificationFailed")) : null

  // Reset and request a fresh challenge each time the dialog opens.
  useEffect(() => {
    if (open) {
      setChallengeToken(""); setMethods([]); setMethod(""); setCode(""); setSmsSent(false); setEmailOtpSent(false)
      verifyMutation.reset(); smsMutation.reset(); emailOtpMutation.reset()
      challengeMutation.mutate()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  // Back from setting up a factor in the other tab: look again.
  const waitingForFactor = open && challengeMutation.isError
  useEffect(() => {
    if (!waitingForFactor) return
    const again = () => challengeMutation.mutate()
    window.addEventListener("focus", again)
    return () => window.removeEventListener("focus", again)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [waitingForFactor])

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
  const { data: mfaStatus } = useMfaStatus({ enabled: open, staleTime: 5 * 60 * 1000 })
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
            <p className="text-sm text-muted-foreground">{t("components.stepUp.noFactor")}</p>
            <Button variant="outline" size="sm" onClick={() => window.open("/account/mfa", "_blank", "noopener,noreferrer")}>
              {t("components.stepUp.setUpFactor")}
              <ExternalLink className="ml-2 size-3.5" />
            </Button>
          </div>
        ) : (
          <form
            id="stepup-form"
            className="space-y-4"
            noValidate
            onSubmit={(e) => { e.preventDefault(); if (canSubmit) void verify({ challengeToken, method, code }) }}
          >
            {methods.length > 1 && (
              <div className="space-y-2">
                <Label id="mfa-method-label">{t("components.stepUp.methodLabel")}</Label>
                <div className="grid gap-2" role="radiogroup" aria-labelledby="mfa-method-label">
                  {methods.map((m) => {
                    const Icon = METHOD_META[m].icon
                    const selected = m === method
                    return (
                      <button
                        key={m}
                        type="button"
                        data-md-option-card
                        data-state={selected ? "open" : undefined}
                        role="radio"
                        aria-checked={selected}
                        onClick={() => { setMethod(m); setCode(""); setSmsSent(false); setEmailOtpSent(false); verifyMutation.reset(); smsMutation.reset(); emailOtpMutation.reset() }}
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
              <p className="auth-security-panel rounded-lg border p-3 text-sm text-muted-foreground">
                {t("components.stepUp.usePasskeyHint")}
              </p>
            ) : (
              <>
                {method === "sms" && (
                  <Button type="button" variant="outline" size="sm" onClick={() => void sendSms()} disabled={smsMutation.isPending}>
                    {smsMutation.isPending ? t("components.stepUp.sending") : smsSent ? t("components.stepUp.resendCode") : t("components.stepUp.sendSms")}
                  </Button>
                )}
                {method === "email_otp" && (
                  <Button type="button" variant="outline" size="sm" onClick={() => void sendEmailOtp()} disabled={emailOtpMutation.isPending}>
                    {emailOtpMutation.isPending ? t("components.stepUp.sending") : emailOtpSent ? t("components.stepUp.resendCode") : t("components.stepUp.sendEmail")}
                  </Button>
                )}

                <FormCodeField
                  id="stepup-code"
                  label={meta?.codeLabel ?? t("components.stepUp.codeLabel")}
                  numeric={numeric}
                  placeholder={numeric ? "000000" : t("components.stepUp.backupCodePlaceholder")}
                  value={code}
                  onChange={(e) => setCode(numeric ? e.target.value.replace(/\D/g, "").slice(0, codeLength) : e.target.value)}
                  description={method === "backup_code" ? t("components.stepUp.backupCodeHint") : undefined}
                />
              </>
            )}
            {inlineError && (
              <p role="alert" className="text-sm text-destructive">
                {inlineError}
              </p>
            )}
          </form>
        )}

        <DialogFooter>
          <Button type="button" variant="ghost" onClick={() => handleOpenChange(false)}>{t("common.actions.cancel")}</Button>
          <Button type="submit" form="stepup-form" disabled={!canSubmit}>
            {verifyMutation.isPending
              ? (isWebAuthn ? t("components.stepUp.waitingForDevice") : t("components.stepUp.verifying"))
              : (isWebAuthn ? t("components.stepUp.usePasskey") : t("common.actions.verify"))}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
