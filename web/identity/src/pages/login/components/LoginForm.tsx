import { useEffect, useMemo, useRef, useState } from "react"
import { formatWait } from '@/lib/format'
import { Trans, useTranslation } from "react-i18next"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle, CheckCircle2, KeyRound, Mail } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import { FormInputField, FormPasswordField, FormSubmitButton } from "@/components/form"
import { buildLoginSchema, type LoginFormData } from "@/lib/validations"
import { useToast } from "@/hooks/useToast"
import { Link, useNavigate, useSearchParams } from "react-router-dom"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { LoginMFAStep } from "./LoginMFAStep"
import { LoginPasswordChangeStep } from "./LoginPasswordChangeStep"
import type { AccountEntity, ResetPasswordQueryParams } from '@/services/api/auth/types'
import { useLoginConnections, useSendMagicLink } from '@/hooks/useLogin'
import {
  normalizeOAuthAuthorizeSearch,
  getRequestId,
  safeAccountLinkReturnTo,
  safeAccountReturnTo,
  safeOAuthReturnTo,
} from '@/utils/oauthRedirect'
import { finishAuthStep } from '@/utils/oauthContinuation'
import type { OAuthConnection } from '@/services/api/oauth/types'
import { buildFirstPartyBrokerAuthorizeUrl } from '@/utils/oauthFlow'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import AuthDivider from '@/components/auth/AuthDivider'
import AuthPageHeading from '@/components/auth/AuthPageHeading'
import ProviderIcon from '@/components/icon/ProviderIcon'
import { useLoginPageCopy } from '@/hooks/useLoginPageCopy'
import { useCooldown } from '@/hooks/useCooldown'
import { errorCopy } from '@/services/api/errors'
import { flowSearch } from '@/utils/flowContext'
import { focusPageHeading } from '@/utils/focusPageHeading'
import i18n from '@/i18n'

type OAuthAuthorizeTarget = {
  pathname: string
  searchParams: URLSearchParams
}

function oauthAuthorizeTargetFromLoginParams(searchParams: URLSearchParams): OAuthAuthorizeTarget | null {
  const returnTo = safeOAuthReturnTo(searchParams.get('return_to'))
  if (!returnTo) {
    return null
  }

  const url = new URL(returnTo, window.location.origin)
  return {
    pathname: url.pathname,
    searchParams: new URLSearchParams(url.search),
  }
}

// A social sign-in for a tenant or client that requires MFA lands here with the
// login MFA challenge instead of a session (OAU-006). Verifying it creates the
// acr=2 session; return_to then resumes the original authorize request.
function federatedMfaChallengeFromParams(searchParams: URLSearchParams): { token: string; methods: string[]; totpDigits: number } | null {
  const token = searchParams.get('mfa_challenge')
  if (!token) return null
  const methods = (searchParams.get('mfa_methods') ?? '').split(',').filter(Boolean)
  return { token, methods, totpDigits: searchParams.get('mfa_totp_digits') === '8' ? 8 : 6 }
}

function providerButtonLabel(connection: OAuthConnection): string {
  const name = connection.display_name || connection.provider || connection.identifier
  return i18n.t('login.form.providerButton', { name })
}

const LoginForm = () => {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { login, account } = useAuth()
  const { getCurrentTenant, bootstrap } = useTenant()
  const { showSuccess } = useToast()
  const [loginError, setLoginError] = useState<string | null>(null)
  // A lockout keeps the flow and offers the ways out in place (UIX-107).
  const [loginLimit, setLoginLimit] = useState<'locked' | null>(null)
  const { secondsLeft, start: startCooldown } = useCooldown()
  const [mfaChallenge, setMfaChallenge] = useState<{ token: string; methods: string[]; totpDigits: number } | null>(() => federatedMfaChallengeFromParams(searchParams))
  const [passwordChange, setPasswordChange] = useState<{ identifier: string; params: ResetPasswordQueryParams } | null>(null)
  const [isSendingMagicLink, setIsSendingMagicLink] = useState(false)
  const [magicLinkSent, setMagicLinkSent] = useState(false)
  const [startingProvider, setStartingProvider] = useState<string | null>(null)

  // Page copy is tenant-configurable in the console branding editor; these
  // resolve to the same defaults its preview shows when unset.
  const pageCopy = useLoginPageCopy('login')
  const mfaCopy = useLoginPageCopy('login-mfa-code')
  const magicLinkCopy = useLoginPageCopy('login-magic-link-sent')
  const unavailableCopy = useLoginPageCopy('login-methods-unavailable')

  const currentTenant = getCurrentTenant()
  const clientId = searchParams.get('client_id') || undefined
  // Tenant comes from the domain bootstrap (its slug), never from a query param.
  const tenantId = currentTenant?.name ?? undefined
  const screenHint = searchParams.get('screen_hint') || undefined
  // A failed brokered login redirects here with error/error_description (see
  // the backend's ResolveBrokerErrorRedirect). Rendering them is what turns
  // "silently bounced back to login" into an actionable message — e.g. "user
  // not found and JIT provisioning is disabled for this provider".
  const brokerError = searchParams.get('error')
  // error_description is NOT rendered: it is free text from the URL, and inside
  // the tenant's branded card it is a content-spoofing vector. The code maps to
  // our own copy (UIX-108).
  const oauthAuthorizeTarget = useMemo(() => oauthAuthorizeTargetFromLoginParams(searchParams), [searchParams])
  // Account-link continuation: this sign-in exists to prove ownership of the
  // EXISTING account before its identity is linked to a federated one. Only the
  // existing credential (password) can prove that — offering the federated
  // buttons here just restarts the broker, hits the same email collision, and
  // loops back to /account-link forever.
  const accountLinkReturnTo = useMemo(() => safeAccountLinkReturnTo(searchParams.get('return_to')), [searchParams])
  const accountLinkProvider = useMemo(() => {
    if (!accountLinkReturnTo) return null
    const query = accountLinkReturnTo.split('?')[1] ?? ''
    const provider = new URLSearchParams(query).get('provider')
    if (!provider) return null
    return provider.charAt(0).toUpperCase() + provider.slice(1)
  }, [accountLinkReturnTo])
  const shouldLoadConnections = Boolean(clientId && oauthAuthorizeTarget)
  const connectionsQuery = useLoginConnections(clientId, shouldLoadConnections)
  const connections = shouldLoadConnections ? connectionsQuery.data ?? null : null
  const connectionsError = shouldLoadConnections && connectionsQuery.error
    ? (connectionsQuery.error instanceof Error ? connectionsQuery.error.message : i18n.t('login.form.connectionsLoadFailed'))
    : null
  const sendMagicLink = useSendMagicLink()
  const loginSchema = buildLoginSchema()
  const showSignUp = shouldLoadConnections ? connections?.registration_enabled !== false : currentTenant?.registration_config?.self_registration_enabled !== false
  const passwordEnabled = shouldLoadConnections ? connections?.password_enabled === true : true
  // Two sources, one shape. Mid-authorize, the in-flight request's client owns
  // the provider list and we fetch it for that client_id. Visited directly, the
  // tenant bootstrap already carried the surface client's providers, so they
  // render on first paint with no extra round trip.
  const providerConnections = accountLinkReturnTo
    ? []
    : shouldLoadConnections
      ? connections?.connections ?? []
      : bootstrap?.connections ?? []
  // Passwordless email sign-in is opt-in per client and off by default, so an
  // absent value means "don't offer it" — same source split as the providers.
  // Suppressed mid-account-link too: the magic-link landing page cannot carry
  // the /account-link return_to, so it would strand the link flow.
  const magicLinkEnabled = !accountLinkReturnTo && (shouldLoadConnections
    ? connections?.magic_link_enabled === true
    : bootstrap?.magic_link_enabled === true)
  const isLoadingConnections = shouldLoadConnections && !connections && !connectionsError

  // screen_hint=signup: redirect to the registration screen, carrying the same
  // OAuth authorize params so the sign-up flow can resume the authorize request
  // via /oauth/authorize/continue with the server-persisted request_id.
  useEffect(() => {
    if (screenHint === 'signup' && showSignUp) {
      const requestId = searchParams.get('request_id')
      if (requestId) {
        const params = new URLSearchParams(searchParams.toString())
        params.set('request_id', requestId)
        navigate({ pathname: '/register', search: params.toString() }, { replace: true })
      } else {
        navigate({ pathname: '/register', search: searchParams.toString() }, { replace: true })
      }
    }
  }, [screenHint, showSignUp, navigate, searchParams])

  const {
    register,
    handleSubmit,
    getValues,
    trigger,
    setError,
    formState: { errors, isSubmitting }
  } = useForm<LoginFormData>({
    resolver: yupResolver(loginSchema),
    defaultValues: {
      // OIDC login_hint pre-fills the identifier; a forced re-authentication
      // over a live session (prompt=login, max_age) continues as that user.
      email: searchParams.get('login_hint')?.trim()
        || (searchParams.get('prompt')?.split(' ').includes('login') ? account?.email : undefined)
        || "",
      password: ""
    },
    mode: 'onSubmit',
    reValidateMode: 'onSubmit'
  })

  // The federated MFA challenge is a bearer handle: once read into state it
  // leaves the address bar, history and any Referer (UIX-114).
  useEffect(() => {
    if (!searchParams.has('mfa_challenge')) return
    const params = new URLSearchParams(searchParams)
    for (const key of ['mfa_challenge', 'mfa_methods', 'mfa_totp_digits']) params.delete(key)
    navigate({ pathname: '/login', search: params.toString() }, { replace: true })
  }, [searchParams, navigate])

  // A step change (password → MFA → new password → link sent) replaces the
  // whole form: move focus to the new heading so it is announced (UIX-112).
  const step = passwordChange ? 'password-change' : mfaChallenge ? 'mfa' : magicLinkSent ? 'link-sent' : 'sign-in'
  const firstStep = useRef(true)
  useEffect(() => {
    if (firstStep.current) {
      firstStep.current = false
      return
    }
    focusPageHeading(currentTenant?.display_name || currentTenant?.name)
  }, [step, currentTenant?.display_name, currentTenant?.name])

  const finishLogin = (account: AccountEntity | null | undefined) => {
    // Single shared continuation rule: fully registered → continue the pending
    // OAuth authorize (request_id) or the dashboard; mid-registration → the next
    // detour step, threading request_id through the URL.
    const outcome = finishAuthStep({
      account,
      tenant: currentTenant,
      requestId: getRequestId(searchParams),
      // Present when the guard bounced an authorize request here to sign in;
      // it is what sends the user back to the calling app afterwards.
      returnTo: searchParams.get('return_to'),
      navigate,
    })
    // Only celebrate a completed direct sign-in; the OAuth continuation and the
    // verify/profile detours are not a finished first-party login.
    if (outcome === 'dashboard') {
      showSuccess(t('login.form.loginSuccess'))
    }
  }

  const onSubmit = async (data: LoginFormData) => {
    setLoginError(null)
    try {
      const response = await login(data.email, data.password)
      // MFA enrolled — show the second step; the session is issued there.
      if (response.mfaRequired) {
        setMfaChallenge({ token: response.challengeToken ?? '', methods: response.allowedMethods ?? [], totpDigits: response.totpDigits ?? 6 })
        return
      }
      // Password must be changed first — no session yet. The change step sets
      // it with the returned ticket and signs in.
      if (response.passwordChangeRequired) {
        if (response.passwordChangeParams) {
          setPasswordChange({ identifier: data.email, params: response.passwordChangeParams })
        } else {
          setLoginError(t('login.form.passwordChangeRequired'))
        }
        return
      }
      finishLogin(response.account)
    } catch (err: unknown) {
      // The thunk rejects with a plain {message, code, retryAfter} object.
      const failure = (err ?? {}) as { message?: string; code?: string; retryAfter?: number; responseData?: { details?: unknown } }
      // A 400 carries the reason per field ({details:{password:"…"}}); show it
      // instead of the bare "Validation failed" (UIX-247).
      const details = failure.responseData?.details
      const firstDetail = details && typeof details === 'object'
        ? Object.values(details).find((v): v is string => typeof v === 'string' && v !== '')
        : undefined
      const errorMessage = firstDetail
        || (failure.code === 'invalid_credentials' ? errorCopy(failure.code) : undefined)
        || failure.message
        || t('login.form.failed')

      if (failure.code === 'email_not_verified') {
        // Only an address can be verified; a username says nothing about it.
        if (data.email.includes('@')) sessionStorage.setItem('register_email', data.email.trim())
        else sessionStorage.removeItem('register_email')
        navigate({ pathname: '/email-verification', search: flowSearch(searchParams) }, { replace: true, state: { sendCode: true } })
        return
      }

      // require_phone_verification is enabled for this tenant and the account's
      // phone is not yet verified. SMS OTP login IS the verification path: a
      // successful code proves phone possession, marks it verified server-side,
      // and issues the session — so route there rather than dead-ending. Preserve
      // the auth context (client_id) so the public SMS flow resolves its client.
      if (failure.code === 'phone_not_verified') {
        sessionStorage.setItem('phone_verification_required', '1')
        navigate({ pathname: '/sms-login', search: searchParams.toString() }, { replace: true })
        return
      }

      if (failure.code === 'tenant_unavailable') return // the interceptor shows the status page

      if (failure.code === 'rate_limited' || failure.code === 'account_locked') {
        startCooldown(failure.retryAfter)
      }
      setLoginLimit(failure.code === 'account_locked' ? 'locked' : null)
      setLoginError(errorMessage)
    }
  }

  const handleMagicLink = async () => {
    const identifierField = 'email' as const
    const identifierIsValid = await trigger(identifierField)
    if (!identifierIsValid) return

    // The shared field accepts a username OR an email because that is what
    // password sign-in supports. A magic link has to be delivered somewhere, so
    // this path needs an actual address — checked here rather than in the schema
    // so it does not leak back onto the password path.
    const identifier = getValues('email').trim()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(identifier)) {
      setError(identifierField, { message: t('login.form.magicLinkEmailRequired') })
      return
    }

    setLoginError(null)
    setIsSendingMagicLink(true)
    try {
      await sendMagicLink.mutateAsync({
        email: identifier,
        context: { clientId, tenantId },
      })
      setMagicLinkSent(true)
    } catch (err: unknown) {
      setLoginError(err instanceof Error ? err.message : t('login.form.magicLinkSendFailed'))
    } finally {
      setIsSendingMagicLink(false)
    }
  }

  const handleBrokerLogin = async (connection: OAuthConnection) => {
    setLoginError(null)
    setStartingProvider(connection.identifier)

    // Mid-authorize: the in-flight request owns the flow and already carries the
    // caller's client_id, redirect_uri and PKCE — just add the provider hint and
    // let it resume. It redirects to the original app, not back here.
    if (oauthAuthorizeTarget) {
      const params = new URLSearchParams(oauthAuthorizeTarget.searchParams)
      params.set('idp_hint', connection.identifier)
      const query = normalizeOAuthAuthorizeSearch(params.toString())
      navigate(`${oauthAuthorizeTarget.pathname}?${query}`, { replace: true })
      return
    }

    // Visited directly: there is no authorize request to join, so this app
    // starts one of its own against the tenant's surface client and lands the
    // result on /callback.
    const surfaceClientId = bootstrap?.client?.client_id
    if (!surfaceClientId) {
      setStartingProvider(null)
      setLoginError(t('login.form.providerUnavailable'))
      return
    }

    try {
      const authorizeUrl = await buildFirstPartyBrokerAuthorizeUrl({
        clientId: surfaceClientId,
        idpHint: connection.identifier,
        returnTo: safeAccountReturnTo(searchParams.get('return_to')) ?? undefined,
      })
      navigate(authorizeUrl, { replace: true })
    } catch {
      setStartingProvider(null)
      setLoginError(t('login.form.providerStartFailed'))
    }
  }

  if (passwordChange) {
    return (
      <div className="space-y-6">
        <AuthPageHeading title={t('login.passwordChange.title')} subtitle={t('login.passwordChange.subtitle')} />
        <LoginPasswordChangeStep
          params={passwordChange.params}
          identifier={passwordChange.identifier}
          onChanged={finishLogin}
          onCancel={() => setPasswordChange(null)}
        />
      </div>
    )
  }

  if (mfaChallenge) {
    return (
      <div className="space-y-6">
        <AuthPageHeading title={mfaCopy.title} subtitle={mfaCopy.subtitle} />
        <LoginMFAStep
          challengeToken={mfaChallenge.token}
          allowedMethods={mfaChallenge.methods}
          totpDigits={mfaChallenge.totpDigits}
          clientId={clientId}
          tenantId={tenantId}
          onVerified={(result) => {
            // Forced password change comes after MFA; the change step signs in
            // without asking for the second factor again.
            if (result.passwordChangeRequired) {
              setMfaChallenge(null)
              if (result.passwordChangeParams) {
                setPasswordChange({ identifier: getValues('email'), params: result.passwordChangeParams })
              } else {
                setLoginError(t('login.form.passwordChangeRequired'))
              }
              return
            }
            finishLogin(result.account)
          }}
          onCancel={() => setMfaChallenge(null)}
        />
      </div>
    )
  }

  if (magicLinkSent) {
    return (
      <div className="space-y-6">
        <div className="space-y-3">
          <div className="flex justify-center">
            <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
              <CheckCircle2 className="size-7 text-success-text" />
            </div>
          </div>
          <AuthPageHeading title={magicLinkCopy.title} subtitle={magicLinkCopy.subtitle} />
        </div>

        <div className="space-y-4">
          <Button type="button" variant="outline" className="w-full" onClick={() => setMagicLinkSent(false)}>
            {t('login.form.backToPasswordSignIn')}
          </Button>
        </div>
      </div>
    )
  }

  // The form appears once, complete: which fields and providers it has depends
  // on the app (UIX-332).
  if (isLoadingConnections) return <AppLoadingScreen message={t('login.form.loadingMethods')} />

  return (
    <div className="space-y-6">
      <AuthPageHeading title={pageCopy.title} subtitle={pageCopy.subtitle} />

      {/* One uniform element stack, ordered to match the console's login-template
          preview: identity providers first, then the email/password form, then
          the secondary actions. */}
      <div className="space-y-4">
        {brokerError && (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
          >
            <AlertCircle className="mt-0.5 size-4 shrink-0" />
            <span>{errorCopy(brokerError) ?? t('login.form.brokerError')}</span>
          </div>
        )}

        {accountLinkReturnTo && (
          <div className="flex items-start gap-2.5 rounded-md border p-3 text-sm text-muted-foreground">
            <KeyRound className="mt-0.5 size-4 shrink-0" />
            <span>
              {accountLinkProvider
                ? t('login.form.accountLinkNotice', { provider: accountLinkProvider })
                : t('login.form.accountLinkNoticeExternal')}
            </span>
          </div>
        )}

        {connectionsError && (
          <div
            role="alert"
            className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
          >
            <AlertCircle className="mt-0.5 size-4 shrink-0" />
            <span>{connectionsError}</span>
          </div>
        )}

        {providerConnections.length > 0 && !connectionsError && (
          <>
            {providerConnections.map((connection) => (
              <Button
                key={connection.identifier}
                type="button"
                variant="outline"
                className="w-full"
                disabled={isSubmitting || isSendingMagicLink || startingProvider !== null}
                loading={startingProvider === connection.identifier}
                loadingText={t('login.form.redirecting')}
                onClick={() => void handleBrokerLogin(connection)}
              >
                <ProviderIcon provider={connection.provider} className="mr-2 size-4" />
                {providerButtonLabel(connection)}
              </Button>
            ))}

            {passwordEnabled && <AuthDivider label={t('login.form.orContinueWithEmail')} />}
          </>
        )}

        {passwordEnabled && !connectionsError && (
          <form noValidate
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault()
              handleSubmit(onSubmit)(e)
            }}
          >
            {loginError && (
              <div
                role="alert"
                className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
              >
                <AlertCircle className="mt-0.5 size-4 shrink-0" />
                <span>
                  {loginError}
                  {loginLimit === 'locked' && (
                    <>
                      {' '}
                      <Trans
                        i18nKey="login.form.lockedHelp"
                        components={{
                          reset: <Link to={{ pathname: '/forgot-password', search: searchParams.toString() }} className="font-medium underline underline-offset-4" />,
                          recovery: <Link to={{ pathname: '/recovery', search: searchParams.toString() }} className="font-medium underline underline-offset-4" />,
                        }}
                      />
                    </>
                  )}
                </span>
              </div>
            )}
            {secondsLeft > 0 && (
              <p role="timer" className="text-sm text-muted-foreground">
                {t('login.form.retryIn', { wait: formatWait(secondsLeft) })}
              </p>
            )}

            {/* FormInputField, not FormEmailField: sign-in accepts a username
                or an email, so type="email" would let the browser block a valid
                username before submit. autoComplete="username" is the correct
                token for a sign-in identifier even when it holds an email —
                it is what pairs with current-password for password managers. */}
            <FormInputField
              label={t('login.form.identifierLabel')}
              placeholder={t('login.form.identifierPlaceholder')}
              autoComplete="username"
              disabled={isSubmitting}
              error={errors.email?.message}
              required
              {...register("email")}
            />

            <FormPasswordField
              id="password"
              label={t('login.form.passwordLabel')}
              placeholder={t('login.form.passwordPlaceholder')}
              autoComplete="current-password"
              disabled={isSubmitting}
              error={errors.password?.message}
              required
              labelAction={
                <Link
                  to={{ pathname: '/forgot-password', search: searchParams.toString() }}
                  className="text-sm font-medium text-primary underline-offset-4 hover:underline"
                >
                  {t('login.form.forgotPassword')}
                </Link>
              }
              {...register("password")}
            />

            <FormSubmitButton
              isSubmitting={isSubmitting}
              submitText={t('common.actions.signIn')}
              submittingText={t('login.form.signingIn')}
              // A locked account is one account: another one may sign in here, and an
              // administrator may lift the lock early. The server answers either way.
              disabled={secondsLeft > 0 && loginLimit !== 'locked'}
              className="w-full"
            />

            {magicLinkEnabled && (
              <Button
                type="button"
                variant="outline"
                className="w-full"
                disabled={isSubmitting}
                loading={isSendingMagicLink}
                loadingText={t('login.form.sendingMagicLink')}
                onClick={handleMagicLink}
              >
                <Mail className="mr-2 size-4" />
                {t('login.form.emailMagicLink')}
              </Button>
            )}
          </form>
        )}

        {!passwordEnabled && providerConnections.length === 0 && !connectionsError && (
          <div className="rounded-md border p-3 text-center text-sm text-muted-foreground">
            {unavailableCopy.subtitle}
          </div>
        )}

        {/* Mirrors the register page's "Already have an account? Sign in" — the
            prompt reads as a sentence, with only the action as the link. */}
        {showSignUp && (
          <div className="text-center text-sm text-muted-foreground">
            <Trans
              i18nKey="login.form.noAccount"
              components={{
                signUp: (
                  <Link
                    to={{ pathname: "/register", search: searchParams.toString() }}
                    className="font-medium text-primary underline-offset-4 hover:underline"
                  />
                ),
              }}
            />
          </div>
        )}
      </div>
    </div>
  )
}

export default LoginForm
