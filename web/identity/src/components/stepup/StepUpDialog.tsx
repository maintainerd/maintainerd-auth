import { useEffect, useState } from "react"
import { ShieldCheck } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { FormCodeField } from "@/components/inputs"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import { getAssertion } from "@/lib/webauthn"
import { MFA_METHOD_META as METHOD_META, extractMFACode } from "@/lib/mfaMethods"
import { useToast } from "@/hooks/useToast"
import { beginWebAuthnAuthentication, issueStepUpChallenge, sendStepUpSMS, sendStepUpEmailOtp, verifyStepUp, fetchMFAStatus } from "@/services/api/mfa"
import { useMutation, useQuery } from "@tanstack/react-query"

interface StepUpDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Called with an elevated (acr=2) access token once verification succeeds. */
  onVerified: (accessToken: string) => void
  /** Called when the user dismisses the dialog without verifying. */
  onCancel?: () => void
  title?: string
  description?: string
}

/**
 * Prompts the user to re-confirm their identity with a second factor and returns
 * an elevated access token. Gates sensitive actions the backend protects with
 * step-up (acr=2) — both self-service (delete account, revoke sessions) and, via
 * the global step-up interceptor, admin actions (assign role, delete user, …).
 */
export function StepUpDialog({ open, onOpenChange, onVerified, onCancel, title, description }: StepUpDialogProps) {
  const { showError } = useToast()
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
    // handleOpenChange, not the raw prop: closing via onOpenChange skips
    // onCancel, so the step-up bridge's pending promise never settles. One
    // failed challenge then wedged EVERY later step-up action — revoke
    // sessions, delete account — until a full page reload.
    onError: (e) => { showError(e); handleOpenChange(false) },
  })

  // Sending and verifying fail inline, next to the code, like the console's
  // dialog: a toast is missed by screen readers and vanishes mid-typing (UIX-111).
  const smsMutation = useMutation({
    mutationFn: sendStepUpSMS,
    onSuccess: () => setSmsSent(true),
  })

  const emailOtpMutation = useMutation({
    mutationFn: sendStepUpEmailOtp,
    onSuccess: () => setEmailOtpSent(true),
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
    onSuccess: (res) => { onVerified(res.access_token); onOpenChange(false) },
  })
  const failed = verifyMutation.error ?? smsMutation.error ?? emailOtpMutation.error
  const inlineError = failed ? (failed instanceof Error && failed.message ? failed.message : "Verification failed. Try again.") : null

  // Reset and request a fresh challenge each time the dialog opens.
  useEffect(() => {
    if (open) {
      setChallengeToken(""); setMethods([]); setMethod(""); setCode(""); setSmsSent(false); setEmailOtpSent(false)
      verifyMutation.reset(); smsMutation.reset(); emailOtpMutation.reset()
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
            {title ?? "Confirm it's you"}
          </DialogTitle>
          <DialogDescription>
            {description ?? "This is a sensitive action. Verify with a second factor to continue."}
          </DialogDescription>
        </DialogHeader>

        {challengeMutation.isPending ? (
          <p className="py-8 text-center text-sm text-muted-foreground">Preparing verification…</p>
        ) : methods.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            No second factor is available on your account. Set up MFA first to perform this action.
          </p>
        ) : (
          <form
            id="stepup-form"
            className="space-y-4"
            noValidate
            onSubmit={(e) => { e.preventDefault(); if (canSubmit) verifyMutation.mutate() }}
          >
            {methods.length > 1 && (
              <div className="space-y-2">
                <Label id="mfa-method-label">Verification method</Label>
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
                        onClick={() => { setMethod(m); setCode(""); setSmsSent(false); setEmailOtpSent(false) }}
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
                Use your passkey to continue.
              </p>
            ) : (
              <>
                {method === "sms" && (
                  <Button type="button" variant="outline" size="sm" onClick={() => smsMutation.mutate()} disabled={smsMutation.isPending}>
                    {smsMutation.isPending ? "Sending…" : smsSent ? "Resend code" : "Send code to my phone"}
                  </Button>
                )}
                {method === "email_otp" && (
                  <Button type="button" variant="outline" size="sm" onClick={() => emailOtpMutation.mutate()} disabled={emailOtpMutation.isPending}>
                    {emailOtpMutation.isPending ? "Sending…" : emailOtpSent ? "Resend code" : "Send code to my email"}
                  </Button>
                )}

                <FormCodeField
                  id="stepup-code"
                  label={numeric ? `${meta?.label} code` : (meta?.label ?? "Code")}
                  numeric={numeric}
                  placeholder={numeric ? "000000" : "Enter one backup code"}
                  value={code}
                  onChange={(e) => setCode(numeric ? e.target.value.replace(/\D/g, "").slice(0, codeLength) : e.target.value)}
                  description={method === "backup_code" ? "Enter a single code from your saved list. Each one works only once." : undefined}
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
          <Button type="button" variant="ghost" onClick={() => handleOpenChange(false)}>Cancel</Button>
          <Button type="submit" form="stepup-form" disabled={!canSubmit}>
            {verifyMutation.isPending
              ? (isWebAuthn ? "Waiting for device…" : "Verifying…")
              : (isWebAuthn ? "Use passkey" : "Verify")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
