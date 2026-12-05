import { useEffect, useState, type FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { AlertCircle } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { FormCodeField } from "@/components/inputs"
import { cn } from "@/lib/utils"
import { getAssertion } from "@/lib/webauthn"
import { MFA_METHOD_META as METHOD_META, extractMFACode } from "@/lib/mfaMethods"
import { useCooldown } from "@/hooks/useCooldown"
import { errorCode, errorMessage } from "@/services/api/errors"
import { useAuth } from "@/hooks/useAuth"
import { sendMFALoginSMS, sendMFALoginEmailOtp, beginMFALoginWebAuthn } from "@/services/api/auth"
import type { AccountEntity, ResetPasswordQueryParams } from "@/services/api/auth/types"
import { useMutation } from "@tanstack/react-query"

interface LoginMFAStepProps {
  challengeToken: string
  allowedMethods: string[]
  tenantId?: string
  clientId?: string
  /** Called after the MFA step succeeds and the session is established. */
  onVerified: (result: {
    account: AccountEntity | null
    /** Password must be changed before a session is issued (with the ticket). */
    passwordChangeRequired?: boolean
    passwordChangeParams?: ResetPasswordQueryParams
  }) => void
  /** Return to the username/password form. */
  onCancel: () => void
  /**
   * Authenticator code length for this tenant, 6 or 8, from the login
   * challenge. Assuming 6 makes a totp_digits=8 tenant impossible to log into:
   * the input caps below the length of the code the authenticator shows.
   */
  totpDigits?: number
}

/**
 * Second login step shown when the account has MFA enrolled. The user confirms
 * a factor (TOTP/SMS/backup code/passkey); on success the backend issues an
 * acr=2 session so every step-up-gated action works for the whole session.
 */
export function LoginMFAStep({ challengeToken, allowedMethods, tenantId, clientId, onVerified, onCancel, totpDigits = 6 }: LoginMFAStepProps) {
  const { t } = useTranslation()
  const { completeMFALogin } = useAuth()
  // Errors stay in the step, not in a 5-second toast; a throttle counts down
  // and keeps the challenge on screen (UIX-107, UIX-112).
  const [error, setError] = useState<string | null>(null)
  const { secondsLeft, start: startCooldown } = useCooldown()
  const onError = (e: unknown) => {
    setError(errorMessage(e, t("login.mfa.verifyFailed")))
    if (errorCode(e) === "rate_limited") startCooldown((e as { retryAfter?: number }).retryAfter)
  }

  const methods = allowedMethods.filter((m) => METHOD_META[m])
  const [method, setMethod] = useState(methods[0] ?? "")
  const [code, setCode] = useState("")
  const [smsSent, setSmsSent] = useState(false)
  const [emailOtpSent, setEmailOtpSent] = useState(false)
  const [rememberDevice, setRememberDevice] = useState(false)

  useEffect(() => {
    if (!method && methods.length > 0) setMethod(methods[0])
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [allowedMethods])

  const smsMutation = useMutation({
    mutationFn: () => sendMFALoginSMS(challengeToken, { tenantId, clientId }),
    onMutate: () => setError(null),
    onSuccess: () => setSmsSent(true),
    onError,
  })

  const emailOtpMutation = useMutation({
    mutationFn: () => sendMFALoginEmailOtp(challengeToken, { tenantId, clientId }),
    onMutate: () => setError(null),
    onSuccess: () => setEmailOtpSent(true),
    onError,
  })

  const verifyMutation = useMutation({
    mutationFn: async () => {
      if (METHOD_META[method]?.webauthn) {
        const options = await beginMFALoginWebAuthn(challengeToken, { tenantId, clientId })
        const assertion = await getAssertion(options)
        return completeMFALogin(challengeToken, method, { assertion }, tenantId, clientId, rememberDevice)
      }
      return completeMFALogin(challengeToken, method, { code: extractMFACode(method, code) }, tenantId, clientId, rememberDevice)
    },
    onMutate: () => setError(null),
    onSuccess: (result) => onVerified(result),
    onError,
  })

  // Only the authenticator honours the tenant's digit policy; SMS and email OTP
  // are always 6, set by the sender's own format.
  const codeLength = method === "totp" ? totpDigits : 6
  const meta = METHOD_META[method]
  const isWebAuthn = meta?.webauthn ?? false
  const numeric = meta?.numeric ?? false
  const canSubmit = isWebAuthn
    ? !verifyMutation.isPending
    : Boolean(method) && Boolean(code.trim()) && !verifyMutation.isPending && (!numeric || code.length === codeLength)

  if (methods.length === 0) {
    return (
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">
          {t("login.mfa.noMethods")}
        </p>
        <Button variant="ghost" onClick={onCancel}>{t("common.actions.backToLogin")}</Button>
      </div>
    )
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (canSubmit && secondsLeft === 0) verifyMutation.mutate()
  }

  return (
    <form className="flex flex-col gap-4" onSubmit={onSubmit} noValidate>
      {error && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
        >
          <AlertCircle className="mt-0.5 size-4 shrink-0" />
          <span>{error}</span>
        </div>
      )}
      {secondsLeft > 0 && (
        <p role="status" aria-live="polite" className="text-sm text-muted-foreground">
          {t("login.mfa.retryIn", { seconds: secondsLeft })}
        </p>
      )}
      {methods.length > 1 && (
        <div className="space-y-2">
          <Label id="mfa-method-label">{t("login.mfa.methodLabel")}</Label>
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
          {t("login.mfa.passkeyPrompt")}
        </p>
      ) : (
        <>
          {method === "sms" && (
            <Button type="button" variant="outline" size="sm" onClick={() => smsMutation.mutate()} disabled={smsMutation.isPending || secondsLeft > 0}>
              {smsMutation.isPending ? t("login.mfa.sending") : smsSent ? t("login.mfa.resendCode") : t("login.mfa.sendToPhone")}
            </Button>
          )}
          {method === "email_otp" && (
            <Button type="button" variant="outline" size="sm" onClick={() => emailOtpMutation.mutate()} disabled={emailOtpMutation.isPending || secondsLeft > 0}>
              {emailOtpMutation.isPending ? t("login.mfa.sending") : emailOtpSent ? t("login.mfa.resendCode") : t("login.mfa.sendToEmail")}
            </Button>
          )}
          <div>
            <FormCodeField
              id="login-mfa-code"
              label={meta?.codeLabel ?? t("login.mfa.codeFallbackLabel")}
              numeric={numeric}
              placeholder={numeric ? "0".repeat(codeLength) : t("login.mfa.backupCodePlaceholder")}
              value={code}
              onChange={(e) => setCode(numeric ? e.target.value.replace(/\D/g, "").slice(0, codeLength) : e.target.value)}
            />
            {method === "backup_code" && (
              <p className="text-xs text-muted-foreground">
                {t("login.mfa.backupCodeHint")}
              </p>
            )}
          </div>
        </>
      )}

      <label htmlFor="login-mfa-remember" className="flex items-center gap-2 text-sm text-muted-foreground">
        <input
          id="login-mfa-remember"
          type="checkbox"
          className="size-4 rounded border-input accent-primary"
          checked={rememberDevice}
          onChange={(e) => setRememberDevice(e.target.checked)}
          disabled={verifyMutation.isPending}
        />
        {t("login.mfa.trustDevice")}
      </label>

      <div className="flex items-center gap-2">
        <Button type="submit" disabled={!canSubmit || secondsLeft > 0} className="flex-1">
          {verifyMutation.isPending
            ? (isWebAuthn ? t("login.mfa.waitingForDevice") : t("login.mfa.verifying"))
            : (isWebAuthn ? t("login.mfa.usePasskey") : t("common.actions.verify"))}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel} disabled={verifyMutation.isPending}>{t("common.actions.cancel")}</Button>
      </div>
    </form>
  )
}
