import { useEffect, useMemo, useState } from "react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { useNavigate, useSearchParams, Link } from "react-router-dom"
import { AlertCircle, Mail } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"
import { FormSkeleton } from "@/components/ui/skeleton-patterns"
import { FormSubmitButton, FormPasswordField, PasswordRequirements, FormConsentCheckbox, applyServerErrors } from "@/components/form"
import { Field, FieldLabel } from "@/components/ui/field"
import { FieldGroup } from "@/components/ui/field"
import { Button } from "@/components/ui/button"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import { resolvePostAuthRoute, loginSuccessRoute } from "@/utils/postAuthRoute"
import { rememberOAuthReturnTo, clearOAuthReturnTo, rememberInviteCallback } from "@/utils/oauthRedirect"
import { fetchInviteContext } from "@/services/api/auth"
import * as yup from "yup"
import { lazyT } from "@/i18n"
import { buildPasswordValidation, acceptTermsValidation } from "@/lib/validations/authSchema"
import type { PasswordConfigPublic } from "@/services/api/tenants/types"

interface InviteFormData {
  password: string
  confirmPassword: string
  acceptTerms: boolean
}

function buildInviteSchema(cfg?: PasswordConfigPublic) {
  return yup.object({
    // Reuse the shared tenant password policy so invite registration enforces
    // exactly the same rules as standard registration and reset-password.
    password: buildPasswordValidation(cfg),
    confirmPassword: yup
      .string()
      .required(lazyT('register.invite.confirmPasswordRequired'))
      .oneOf([yup.ref('password')], lazyT('register.invite.passwordsMustMatch')),
    acceptTerms: acceptTermsValidation(),
  })
}

const RegisterInviteForm = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const { registerInvite, refreshAccount, isAuthenticated, account, logout } = useAuth()
  const { getCurrentTenant } = useTenant()
  const { showSuccess, parseError } = useToast()
  const [registerError, setRegisterError] = useState<string | null>(null)
  const [signingOut, setSigningOut] = useState(false)

  const urlEmail = searchParams.get('email') || ''
  const inviteToken = searchParams.get('invite_token') || ''

  // The invite is checked BEFORE the form renders. The probe used to run only
  // when callback_url was missing, kept nothing but callback_url, and dropped
  // every error — so a revoked or expired invite (410 Gone) looked exactly like
  // a valid one until the user had filled in the form, chosen a password and
  // pressed submit. Verifying up front costs one request and turns that dead end
  // into something the user can act on.
  const [inviteCheck, setInviteCheck] = useState<
    { state: 'checking' } | { state: 'valid'; email?: string; callbackUrl?: string | null } | { state: 'invalid'; message?: string }
  >(inviteToken ? { state: 'checking' } : { state: 'valid' })

  useEffect(() => {
    if (!inviteToken) {
      setInviteCheck({ state: 'valid' })
      return
    }
    let cancelled = false
    setInviteCheck({ state: 'checking' })
    fetchInviteContext(inviteToken)
      .then((ctx) => {
        if (cancelled) return
        setInviteCheck({ state: 'valid', email: ctx.email, callbackUrl: ctx.callback_url })
      })
      .catch((error: unknown) => {
        if (cancelled) return
        setInviteCheck({
          state: 'invalid',
          // No server message: the render falls back to the catalog copy.
          message: error instanceof Error && error.message ? error.message : undefined,
        })
      })
    return () => { cancelled = true }
  }, [inviteToken])

  // The signed URL's email is authoritative — it is covered by the signature —
  // but the probe's copy is a valid fallback for a link that omitted it, which
  // previously dead-ended on "missing the email parameter".
  const invitedEmail = urlEmail || (inviteCheck.state === 'valid' ? inviteCheck.email ?? '' : '')

  // The post-registration callback comes ONLY from the invite-context probe. The
  // backend validated that value against the inviting client's registered
  // redirect URIs before storing the invite; the link's own `callback_url`
  // parameter carries no guarantee this app can check, because the signature
  // covering it is only ever verified server-side. Preferring the parameter — as
  // this did — meant a rewritten invite link could bounce the newly registered
  // user to an attacker origin, launched from the tenant's own identity domain
  // and from a page they had every reason to trust. No probe value means no
  // external redirect at all.
  const inviteCallback = inviteCheck.state === 'valid' ? inviteCheck.callbackUrl ?? null : null

  const passwordConfig = getCurrentTenant()?.password_config
  const inviteSchema = useMemo(() => buildInviteSchema(passwordConfig), [passwordConfig])

  const {
    register,
    handleSubmit,
    watch,
    setError,
    formState: { errors, isSubmitting }
  } = useForm<InviteFormData>({
    resolver: yupResolver(inviteSchema),
    defaultValues: {
      password: "",
      confirmPassword: "",
      acceptTerms: false
    },
    mode: 'onSubmit',
    reValidateMode: 'onSubmit'
  })

  const passwordValue = watch("password") || ""

  const [passwordTyped, setPasswordTyped] = useState(false)
  useEffect(() => {
    if (passwordValue.length > 0) setPasswordTyped(true)
  }, [passwordValue])

  const onSubmit = async (data: InviteFormData) => {
    setRegisterError(null)
    try {
      await registerInvite(invitedEmail, data.password)

      if (invitedEmail) {
        sessionStorage.setItem('register_email', invitedEmail)
      }
      showSuccess(t('register.invite.accountCreated'))

      // Store the guard's own output, never the caller's string, so the value a
      // registration detour later resumes is byte-for-byte the one that passed
      // the check. A rejected callback is simply not remembered.
      const safeCallback = rememberInviteCallback(inviteCallback)

      const account = await refreshAccount()
      const dest = resolvePostAuthRoute(account, getCurrentTenant())
      if (dest === loginSuccessRoute() && safeCallback) {
        window.location.assign(safeCallback)
        return
      }
      const oauthReturnTo = dest === loginSuccessRoute()
        ? rememberOAuthReturnTo(searchParams.get('return_to'))
        : null
      if (dest === loginSuccessRoute() && !oauthReturnTo) {
        clearOAuthReturnTo()
      }
      navigate(oauthReturnTo || dest, { replace: true })
    } catch (error: unknown) {
      // A password-policy refusal goes on the password; the rest above the form.
      const parsed = parseError(error)
      const placed = applyServerErrors(parsed, setError, { password: "password" }, [["password", "password"]])
      setRegisterError(placed ? null : parsed.message || t('register.invite.failed'))
    }
  }

  if (inviteCheck.state === 'checking') {
    return (
      <div role="status">
        <FormSkeleton fields={3} />
        <span className="sr-only">{t('register.invite.checking')}</span>
      </div>
    )
  }

  if (inviteCheck.state === 'invalid') {
    return (
      <div className="flex flex-col gap-8 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
            <AlertCircle className="size-7 text-destructive" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('register.invite.unusableTitle')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('register.invite.unusableDescription', { message: inviteCheck.message ?? t('register.invite.noLongerValid') })}
          </p>
        </div>

        <Button asChild className="w-full">
          <Link to="/login">{t('common.actions.backToSignIn')}</Link>
        </Button>
      </div>
    )
  }

  // An invite is addressed to a specific email. If a different account is already
  // signed in on this browser, accepting the invite would silently swap sessions —
  // so make the user sign out first and offer a one-click way to do it.
  const mismatchedSession = isAuthenticated && !!account && account.email !== invitedEmail

  if (mismatchedSession && invitedEmail) {
    const handleSignOut = async () => {
      setSigningOut(true)
      try {
        await logout()
      } catch {
        setSigningOut(false)
      }
    }
    return (
      <div className="flex flex-col gap-6 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-primary/10">
            <Mail className="size-7 text-primary" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.invite-session-mismatch.title')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            <Trans
              i18nKey="register.invite.sessionMismatch"
              values={{ currentEmail: account?.email ?? '', invitedEmail }}
              components={{
                current: <span className="font-medium text-foreground" />,
                invited: <span className="font-medium text-foreground" />,
              }}
            />
          </p>
        </div>

        <Button className="w-full" onClick={handleSignOut} disabled={signingOut}>
          {signingOut ? t('register.invite.signingOut') : t('register.invite.signOutToContinue')}
        </Button>
      </div>
    )
  }

  if (!invitedEmail) {
    return (
      <div className="flex flex-col gap-8 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
            <AlertCircle className="size-7 text-destructive" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.invite-invalid.title')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('loginPages.invite-invalid.subtitle')}
          </p>
        </div>

        <Button asChild className="w-full">
          <Link to="/login">{t('common.actions.backToSignIn')}</Link>
        </Button>
      </div>
    )
  }

  const confirmPasswordField = register("confirmPassword")
  const acceptTermsField = register("acceptTerms")

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.invite-accept.title')}</h1>
        <p className="text-sm text-muted-foreground">
          {t('loginPages.invite-accept.subtitle')}
        </p>
      </div>

      <form onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {registerError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{registerError}</span>
            </div>
          )}

          {/* Read-only email: uses the shared Field scaffold so its label sits
              the same distance above its control as every other field. */}
          <Field>
            <FieldLabel>{t('register.invite.emailLabel')}</FieldLabel>
            <div className="flex h-9 items-center gap-2 rounded-md border border-input bg-muted/50 px-3 text-sm text-muted-foreground">
              <Mail className="size-4 shrink-0" />
              <span>{invitedEmail}</span>
            </div>
          </Field>

          <FormPasswordField
            label={t('register.invite.passwordLabel')}
            placeholder={t('register.invite.passwordPlaceholder')}
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.password?.message}
            required
            footer={
              passwordTyped ? (
                <PasswordRequirements password={passwordValue} config={passwordConfig} />
              ) : undefined
            }
            {...register("password")}
          />
          <FormPasswordField
            label={t('register.invite.confirmPasswordLabel')}
            placeholder={t('register.invite.confirmPasswordPlaceholder')}
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.confirmPassword?.message}
            required
            {...confirmPasswordField}
          />
          <FormConsentCheckbox
            error={errors.acceptTerms?.message}
            termsUrl={getCurrentTenant()?.branding?.terms_of_service_url}
            privacyUrl={getCurrentTenant()?.branding?.privacy_policy_url}
            {...acceptTermsField}
          />
          <FormSubmitButton
            isSubmitting={isSubmitting}
            submitText={t('register.invite.submit')}
            submittingText={t('register.invite.submitting')}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>

      <div className="text-center text-sm text-muted-foreground">
        <Trans
          i18nKey="register.invite.haveAccount"
          components={{
            anchor: <Link to="/login" className="font-medium text-primary underline-offset-4 hover:underline" />,
          }}
        />
      </div>
    </div>
  )
}

export default RegisterInviteForm
