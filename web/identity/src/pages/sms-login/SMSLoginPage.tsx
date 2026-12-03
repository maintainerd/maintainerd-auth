import { useState, type FormEvent } from "react"
import { Link, useNavigate, useSearchParams } from "react-router-dom"
import { MessageSquare, ArrowLeft, AlertCircle } from "lucide-react"
import { Button } from "@/components/ui/button"
import { FormCodeField, FormPhoneField } from "@/components/inputs"
import LoginLayout from "@/components/layout/LoginLayout"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import { useAuth } from "@/hooks/useAuth"
import { useFinishSignIn } from "@/hooks/useFinishSignIn"
import { LoginMFAStep } from "@/pages/login/components/LoginMFAStep"
import { post } from "@/services/api/client"
import { API_ENDPOINTS, TOKEN_DELIVERY_HEADER } from "@/services/api/config"
import type { LoginResponse } from "@/services/api/auth/types"
import { publicAuthQuery } from "@/utils/clientContext"

export default function SMSLoginPage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { currentTenant } = useTenant()
  const { showSuccess } = useToast()
  const { refreshAccount } = useAuth()
  const finishSignIn = useFinishSignIn()

  const [phone, setPhone] = useState("")
  const [code, setCode] = useState("")
  const [otpSent, setOtpSent] = useState(false)
  const [sending, setSending] = useState(false)
  const [verifying, setVerifying] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [mfaChallenge, setMfaChallenge] = useState<{ token: string; methods: string[]; totpDigits: number } | null>(null)

  // Set when the user was routed here from login/magic-link because the tenant
  // requires phone verification. A successful SMS code verifies the phone and
  // signs them in. Read once and clear so it doesn't persist across visits.
  const [phoneVerificationRequired] = useState(() => {
    const flagged = sessionStorage.getItem("phone_verification_required") === "1"
    if (flagged) sessionStorage.removeItem("phone_verification_required")
    return flagged
  })

  // The way back keeps the OAuth flow (client_id, request_id, return_to).
  const loginLink = { pathname: "/login", search: searchParams.toString() }

  const handleSendCode = async () => {
    if (!phone) return
    setSending(true)
    setError(null)
    try {
      // Auth context belongs in the QUERY STRING: the backend reads it with
      // authenticationContextQuery, and the request DTO has no client_id /
      // tenant_id fields at all, so body values were silently discarded.
      // publicAuthQuery also resolves to the surface client rather than a
      // tenant slug, which this endpoint rejects outright.
      await post(`${API_ENDPOINTS.AUTH.SMS_LOGIN_SEND}?${publicAuthQuery()}`, { phone })
      setOtpSent(true)
      showSuccess("Verification code sent")
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : "Failed to send code")
    } finally {
      setSending(false)
    }
  }

  const handleVerify = async () => {
    if (!phone || code.length < 6) return
    setVerifying(true)
    setError(null)
    try {
      // Cookie delivery like every other sign-in (UIX-102): the session lands
      // as httpOnly cookies and no bearer value reaches page script.
      const response = await post<LoginResponse>(
        `${API_ENDPOINTS.AUTH.SMS_LOGIN_VERIFY}?${publicAuthQuery()}`,
        { phone, otp: code },
        { headers: TOKEN_DELIVERY_HEADER },
      )
      if (response.data?.mfa_required) {
        setMfaChallenge({
          token: response.data.mfa_challenge_token ?? "",
          methods: response.data.mfa_allowed_methods ?? [],
          totpDigits: response.data.mfa_totp_digits ?? 6,
        })
        return
      }
      const account = await refreshAccount()
      if (!account) {
        setError("We could not sign you in on this device. Please try again.")
        return
      }
      finishSignIn(account)
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : "Verification failed")
    } finally {
      setVerifying(false)
    }
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void (otpSent ? handleVerify() : handleSendCode())
  }

  if (mfaChallenge) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="space-y-6 w-full max-w-sm">
          <div className="space-y-2 text-center">
            <h1 className="text-2xl font-bold">Two-step verification</h1>
            <p className="text-muted-foreground">Your code was accepted. Confirm a second factor to finish signing in.</p>
          </div>
          <LoginMFAStep
            challengeToken={mfaChallenge.token}
            allowedMethods={mfaChallenge.methods}
            totpDigits={mfaChallenge.totpDigits}
            clientId={searchParams.get("client_id") || undefined}
            onVerified={(result) => finishSignIn(result.account)}
            onCancel={() => navigate(loginLink, { replace: true })}
          />
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="space-y-6 w-full max-w-sm">
        <Link to={loginLink} className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeft className="h-3 w-3" /> Back to login
        </Link>

        {phoneVerificationRequired && (
          <div className="rounded-md border border-warning/30 bg-warning-subtle p-3 text-sm text-foreground">
            Your phone must be verified before you can sign in. Enter your number to receive a code;
            verifying it completes sign-in. If your email address is not verified yet, verify it first
            from the link we emailed you.
          </div>
        )}

        <div className="space-y-2 text-center">
          <div className="mx-auto flex size-12 items-center justify-center rounded-full bg-muted">
            <MessageSquare className="size-6" />
          </div>
          <h1 className="text-2xl font-bold">Sign in with SMS</h1>
          <p className="text-muted-foreground">
            {otpSent
              ? `Enter the verification code sent to ${phone}`
              : "Enter your phone number to receive a one-time code"}
          </p>
        </div>

        <form className="space-y-3" onSubmit={onSubmit} noValidate>
          {error && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <FormPhoneField
            label="Phone number"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            placeholder="+1234567890"
            disabled={otpSent}
          />

          {otpSent && (
            <FormCodeField
              label="Verification code"
              numeric
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
              placeholder="000000"
              maxLength={6}
              autoComplete="one-time-code"
              autoFocus
            />
          )}

          {!otpSent ? (
            <Button type="submit" className="w-full" disabled={sending || !phone}>
              {sending ? "Sending…" : "Send Code"}
            </Button>
          ) : (
            <Button type="submit" className="w-full" disabled={verifying || code.length < 6}>
              {verifying ? "Verifying…" : "Verify & Sign In"}
            </Button>
          )}

          {otpSent && (
            <Button type="button" variant="link" className="w-full text-sm" onClick={handleSendCode} disabled={sending}>
              Resend code
            </Button>
          )}
        </form>
      </div>
    </LoginLayout>
  )
}
