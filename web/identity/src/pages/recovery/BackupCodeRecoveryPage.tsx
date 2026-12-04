import { useState, type FormEvent } from "react"
import { useNavigate, Link, useSearchParams } from "react-router-dom"
import { AlertCircle, KeyRound, ArrowLeft } from "lucide-react"
import { Button } from "@/components/ui/button"
import { FormCodeField, FormEmailField } from "@/components/inputs"
import { FormPasswordField } from "@/components/form"
import LoginLayout from "@/components/layout/LoginLayout"
import { useAuth } from "@/hooks/useAuth"
import { useFinishSignIn } from "@/hooks/useFinishSignIn"
import { post } from "@/services/api/client"
import { API_ENDPOINTS, TOKEN_DELIVERY_HEADER } from "@/services/api/config"
import { isRateLimitError, rateLimitMessage } from "@/services/api/rateLimit"
import { resolvePublicAuthContext } from "@/utils/clientContext"
import { useFlowLink } from '@/utils/flowContext'

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

/** Heading + explanation shared by every terminal state on this page. */
function RecoveryNotice({
  tone,
  title,
  children,
}: {
  tone: 'error' | 'success'
  title: string
  children: React.ReactNode
}) {
  return (
    <div className="space-y-2 text-center">
      <div
        className={`mx-auto flex size-12 items-center justify-center rounded-full ${
          tone === 'error' ? 'bg-destructive/10' : 'bg-success-subtle'
        }`}
      >
        {tone === 'error'
          ? <AlertCircle className="size-6 text-destructive" />
          : <KeyRound className="size-6 text-success-text" />}
      </div>
      <h1 className="text-2xl font-bold">{title}</h1>
      <p className="text-muted-foreground">{children}</p>
    </div>
  )
}

export default function BackupCodeRecoveryPage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { refreshAccount } = useAuth()
  const finishSignIn = useFinishSignIn()
  const flowTo = useFlowLink()

  const [email, setEmail] = useState(searchParams.get("email")?.trim() ?? "")
  const [password, setPassword] = useState("")
  const [code, setCode] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [emailError, setEmailError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const [recoveredWithoutSession, setRecoveredWithoutSession] = useState(false)
  const [throttled, setThrottled] = useState<string | null>(null)

  // user.VerifyBackupCodeDTO requires email, password (the first factor; the
  // code is the second), code and client_id. provider_id is optional: the
  // client_id identifies the client, so the lockout page's plain /recovery link
  // works (UIX-102); older links that carry it still send it.
  const clientId = resolvePublicAuthContext({
    clientId: searchParams.get("client_id")?.trim() || undefined,
  }).clientId
  const providerId = searchParams.get("provider_id")?.trim() || undefined

  const handleRecover = async (e: FormEvent) => {
    e.preventDefault()
    const trimmedEmail = email.trim()
    if (!EMAIL_PATTERN.test(trimmedEmail)) {
      setEmailError("Enter the email address on your account.")
      return
    }
    setEmailError(null)
    setThrottled(null)
    setError(null)
    if (!password || !code.trim() || !clientId) return

    setLoading(true)
    try {
      // Cookie delivery like every other sign-in (UIX-102).
      await post(API_ENDPOINTS.AUTH.RECOVERY_BACKUP_CODE, {
        email: trimmedEmail,
        password,
        code: code.trim(),
        client_id: clientId,
        ...(providerId ? { provider_id: providerId } : {}),
      }, { headers: TOKEN_DELIVERY_HEADER })

      // The code is spent now; confirm this browser holds the session before
      // routing, so a failure reads as "sign in with your password", not as
      // "my code didn't work".
      const account = await refreshAccount()
      if (!account) {
        setRecoveredWithoutSession(true)
        return
      }
      finishSignIn(account)
    } catch (e: unknown) {
      // The recovery throttle answers 403, not 429, so without this the user is
      // told "You don't have permission to perform this action." for a code that
      // is probably fine — and a toast disappears long before the cooldown does.
      if (isRateLimitError(e)) {
        setThrottled(rateLimitMessage(e))
        return
      }
      setError(e instanceof Error ? e.message : "Recovery failed")
    } finally {
      setLoading(false)
    }
  }

  const backToLogin = (
    <Link to={{ pathname: "/login", search: searchParams.toString() }} className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
      <ArrowLeft className="h-3 w-3" /> Back to login
    </Link>
  )

  // Without a client the request cannot pass validation, so say so up front
  // instead of letting the user type a single-use backup code into a form that
  // is guaranteed to reject it.
  if (!clientId) {
    return (
      <LoginLayout>
        <div className="space-y-6 w-full max-w-sm">
          {backToLogin}
          <RecoveryNotice tone="error" title="This recovery link is incomplete">
            Backup-code recovery has to know which application you are signing in to. Start
            again from the sign-in page, or ask your administrator for a new recovery link.
          </RecoveryNotice>
          <Button className="w-full" onClick={() => navigate(flowTo("/login"), { replace: true })}>
            Go to sign in
          </Button>
        </div>
      </LoginLayout>
    )
  }

  if (recoveredWithoutSession) {
    return (
      <LoginLayout>
        <div className="space-y-6 w-full max-w-sm">
          {backToLogin}
          <RecoveryNotice tone="success" title="Backup code accepted">
            Your code was accepted and has now been used, but we could not sign you in on this
            device. Sign in with your password to continue — you will not need this code again.
          </RecoveryNotice>
          <Button className="w-full" onClick={() => navigate(flowTo("/login"), { replace: true })}>
            Go to sign in
          </Button>
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout>
      <div className="space-y-6 w-full max-w-sm">
        {backToLogin}

        <div className="space-y-2 text-center">
          <div className="mx-auto flex size-12 items-center justify-center rounded-full bg-muted">
            <KeyRound className="size-6" />
          </div>
          <h1 className="text-2xl font-bold">Backup Code Recovery</h1>
          <p className="text-muted-foreground">
            Enter your email address, your password and one of your saved backup codes to regain access to your account.
          </p>
        </div>

        <form className="space-y-3" onSubmit={handleRecover} noValidate>
          {(throttled || error) && (
            <p
              role="alert"
              className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
            >
              {throttled ?? error}
            </p>
          )}

          <FormEmailField
            label="Email address"
            value={email}
            onChange={(e) => { setEmail(e.target.value); setEmailError(null) }}
            error={emailError ?? undefined}
            autoComplete="username"
          />

          <FormPasswordField
            label="Password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />

          <FormCodeField
            label="Backup code"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            placeholder="Enter your backup code"
            autoComplete="off"
          />

          <Button type="submit" className="w-full" disabled={loading || !password || !code.trim()}>
            {loading ? "Verifying…" : "Recover Account"}
          </Button>
        </form>
      </div>
    </LoginLayout>
  )
}
