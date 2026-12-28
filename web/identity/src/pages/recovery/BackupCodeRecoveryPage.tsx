import { useState } from "react"
import { useForm } from "react-hook-form"
import { useNavigate, Link, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { AlertCircle, KeyRound, ArrowLeft } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import { FormCodeField, FormEmailField } from "@/components/inputs"
import { FormPasswordField } from "@/components/form"
import LoginLayout from "@/components/layout/LoginLayout"
import { useAuth } from "@/hooks/useAuth"
import { useFinishSignIn } from "@/hooks/useFinishSignIn"
import { useRecoverWithBackupCode } from "@/hooks/useMfa"
import { isRateLimitError, rateLimitMessage } from "@/services/api/rateLimit"
import { resolvePublicAuthContext } from "@/utils/clientContext"
import { useFlowLink } from '@/utils/flowContext'

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

interface RecoveryForm {
  email: string
  password: string
  code: string
}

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
      <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
      <p className="text-sm text-muted-foreground">{children}</p>
    </div>
  )
}

export default function BackupCodeRecoveryPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { refreshAccount } = useAuth()
  const finishSignIn = useFinishSignIn()
  const flowTo = useFlowLink()
  const recoverMutation = useRecoverWithBackupCode()

  const { register, handleSubmit, watch, clearErrors, formState: { errors, isSubmitting } } = useForm<RecoveryForm>({
    defaultValues: { email: searchParams.get("email")?.trim() ?? "", password: "", code: "" },
    // The email error is shown on submit and cleared on the next keystroke.
    reValidateMode: "onSubmit",
  })
  const password = watch("password")
  const code = watch("code")
  const [error, setError] = useState<string | null>(null)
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

  const handleRecover = async (values: RecoveryForm) => {
    setThrottled(null)
    setError(null)
    if (!values.password || !values.code.trim() || !clientId) return

    try {
      await recoverMutation.mutateAsync({
        email: values.email.trim(),
        password: values.password,
        code: values.code.trim(),
        client_id: clientId,
        provider_id: providerId,
      })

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
      setError(e instanceof Error ? e.message : t("login.recovery.failed"))
    }
  }

  const backToLogin = (
    <Link to={{ pathname: "/login", search: searchParams.toString() }} className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
      <ArrowLeft className="h-3 w-3" /> {t("common.actions.backToLogin")}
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
          <RecoveryNotice tone="error" title={t("login.recovery.incompleteTitle")}>
            {t("login.recovery.incompleteBody")}
          </RecoveryNotice>
          <Button className="w-full" onClick={() => navigate(flowTo("/login"), { replace: true })}>
            {t("login.recovery.goToSignIn")}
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
          <RecoveryNotice tone="success" title={t("login.recovery.acceptedTitle")}>
            {t("login.recovery.acceptedBody")}
          </RecoveryNotice>
          <Button className="w-full" onClick={() => navigate(flowTo("/login"), { replace: true })}>
            {t("login.recovery.goToSignIn")}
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
          <h1 className="text-2xl font-semibold tracking-tight">{t("loginPages.backup-code-recovery.title")}</h1>
          <p className="text-sm text-muted-foreground">
            {t("login.recovery.subtitle")}
          </p>
        </div>

        <form className="space-y-3" onSubmit={handleSubmit(handleRecover)} noValidate>
          {(throttled || error) && (
            <p
              role="alert"
              className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
            >
              {throttled ?? error}
            </p>
          )}

          <FormEmailField
            label={t("login.recovery.emailLabel")}
            {...register("email", {
              validate: (v) => EMAIL_PATTERN.test(v.trim()) || t("login.recovery.emailInvalid"),
              onChange: () => clearErrors("email"),
            })}
            error={errors.email?.message}
            autoComplete="username"
          />

          <FormPasswordField
            label={t("login.recovery.passwordLabel")}
            {...register("password")}
            autoComplete="current-password"
            required
          />

          <FormCodeField
            label={t("login.recovery.codeLabel")}
            {...register("code")}
            placeholder={t("login.recovery.codePlaceholder")}
            autoComplete="off"
          />

          <Button type="submit" className="w-full" disabled={isSubmitting || !password || !code.trim()}>
            {isSubmitting ? t("login.recovery.verifying") : t("login.recovery.submit")}
          </Button>
        </form>
      </div>
    </LoginLayout>
  )
}
