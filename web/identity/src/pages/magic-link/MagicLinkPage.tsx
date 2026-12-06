import { useCallback, useEffect, useState, useRef } from "react"
import { useSearchParams, useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { CheckCircle2, AlertCircle, ArrowRight, ShieldCheck } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import { useVerifyMagicLink } from "@/hooks/useLogin"
import { useTenant } from "@/hooks/useTenant"
import LoginLayout from "@/components/layout/LoginLayout"
import AppLoadingScreen from "@/components/layout/AppLoadingScreen"
import { LoginMFAStep } from "@/pages/login/components/LoginMFAStep"
import { errorCode } from "@/services/api/errors"
import type { AccountEntity } from "@/services/api/auth/types"
import { useFlowLink } from '@/utils/flowContext'
import i18n from "@/i18n"

export default function MagicLinkPage() {
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const flowTo = useFlowLink()
  const { currentTenant } = useTenant()
  const [status, setStatus] = useState<"verifying" | "mfa" | "success" | "error">("verifying")
  const [errorMessage, setErrorMessage] = useState("")
  const [successPath, setSuccessPath] = useState("")
  const [mfaChallenge, setMfaChallenge] = useState<{ token: string; methods: string[]; totpDigits: number } | null>(null)
  const verifiedRef = useRef(false)
  const { mutateAsync: verifyMagicLink } = useVerifyMagicLink()

  const finishAuthentication = useCallback((account: AccountEntity | null | undefined) => {
    const tenantSlug = account?.tenant?.name
    if (!tenantSlug) {
      setStatus("error")
      setErrorMessage(i18n.t("login.magicLink.sessionFailed"))
      return
    }
    setSuccessPath("/login-success")
    setStatus("success")
  }, [])

  useEffect(() => {
    if (verifiedRef.current) return
    const hasSingleAuthContext = searchParams.has("client_id") !== searchParams.has("tenant_id")
    const hasSignedLink = searchParams.has("expires") && searchParams.has("sig")

    if (!searchParams.get("token") || !hasSingleAuthContext || !hasSignedLink) {
      setStatus("error")
      setErrorMessage(i18n.t("login.magicLink.invalidLink"))
      return
    }

    verifiedRef.current = true

    async function verify() {
      try {
        const { response, account } = await verifyMagicLink(searchParams.toString())
        if (response.data?.mfa_required) {
          const challengeToken = response.data.mfa_challenge_token
          if (!challengeToken) {
            throw new Error(i18n.t("login.magicLink.mfaStartFailed"))
          }
          setMfaChallenge({
            token: challengeToken,
            // Defensive filtering: the backend already excludes this redundant
            // method, but the UI must never offer the same mailbox twice.
            methods: (response.data.mfa_allowed_methods ?? []).filter((method) => method !== "email_otp"),
            // 8-digit authenticator tenants cannot finish without it (UIX-102).
            totpDigits: response.data.mfa_totp_digits ?? 6,
          })
          setStatus("mfa")
          return
        }
        finishAuthentication(account)
      } catch (err) {
        const msg = err instanceof Error ? err.message : ""
        // Magic-link proves email but not phone. When the tenant requires phone
        // verification, route to SMS login (the verification path) instead of a
        // dead-end error, preserving the auth context.
        if (errorCode(err) === "phone_not_verified") {
          sessionStorage.setItem("phone_verification_required", "1")
          navigate({ pathname: "/sms-login", search: searchParams.toString() }, { replace: true })
          return
        }
        setStatus("error")
        setErrorMessage(
          msg || i18n.t("login.magicLink.expired")
        )
      }
    }

    verify()
  }, [finishAuthentication, searchParams, navigate, verifyMagicLink])

  useEffect(() => {
    if (status !== "success" || !successPath) return

    const timer = window.setTimeout(() => {
      window.location.assign(successPath)
    }, 3000)

    return () => window.clearTimeout(timer)
  }, [successPath, status])

  // The same splash every other transition uses — only the message changes.
  if (status === "verifying") {
    return <AppLoadingScreen branding={currentTenant?.branding} message={t("loginPages.magic-link-verifying.title")} />
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      {status === "success" && (
        <div className="flex flex-col gap-8 text-center" role="status" aria-live="polite">
          <div className="flex flex-col items-center gap-3">
            <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
              <CheckCircle2 className="size-7 text-success-text" />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">{t("loginPages.magic-link-success.title")}</h1>
            <p className="max-w-xs text-sm text-muted-foreground">
              {t("loginPages.magic-link-success.subtitle")}
            </p>
          </div>

          <Button className="w-full" onClick={() => window.location.assign(successPath)}>
            {t("common.actions.continue")}
            <ArrowRight className="ml-2 size-4" />
          </Button>

          <p className="text-xs text-muted-foreground">
            {t("login.magicLink.redirecting")}
          </p>
        </div>
      )}

      {status === "mfa" && mfaChallenge && (
        <div className="flex flex-col gap-8">
          <div className="flex flex-col items-center gap-3 text-center">
            <div className="flex size-14 items-center justify-center rounded-full bg-primary/10">
              <ShieldCheck className="size-7 text-primary" />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">{t("loginPages.magic-link-mfa.title")}</h1>
            <p className="max-w-xs text-sm text-muted-foreground">
              {t("loginPages.magic-link-mfa.subtitle")}
            </p>
          </div>

          <LoginMFAStep
            challengeToken={mfaChallenge.token}
            allowedMethods={mfaChallenge.methods}
            totpDigits={mfaChallenge.totpDigits}
            clientId={searchParams.get("client_id") || undefined}
            tenantId={searchParams.get("tenant_id") || undefined}
            onVerified={(result) => finishAuthentication(result.account)}
            onCancel={() => navigate(flowTo("/login"), { replace: true })}
          />
        </div>
      )}

      {status === "error" && (
        <div className="flex flex-col gap-8 text-center" role="alert">
          <div className="flex flex-col items-center gap-3">
            <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
              <AlertCircle className="size-7 text-destructive" />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">{t("loginPages.magic-link-error.title")}</h1>
            <p className="max-w-xs text-sm text-muted-foreground">{errorMessage}</p>
          </div>

          <Button className="w-full" onClick={() => navigate(flowTo("/login"), { replace: true })}>
            {t("common.actions.backToSignIn")}
          </Button>
        </div>
      )}
    </LoginLayout>
  )
}
