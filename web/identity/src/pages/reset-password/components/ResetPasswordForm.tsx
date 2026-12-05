import { useEffect, useMemo, useState } from "react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { useNavigate, useSearchParams } from "react-router-dom"
import { FormSubmitButton, FormPasswordField, PasswordRequirements, applyServerErrors } from "@/components/form"
import { FieldGroup } from "@/components/ui/field"
import { buildResetPasswordSchema, type ResetPasswordFormData } from "@/lib/validations"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import { AlertCircle, CheckCircle2 } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { useFlowLink } from '@/utils/flowContext'
import { fetchResetPasswordContext, type ResetPasswordContext } from '@/services/api/auth'

const ResetPasswordForm = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const flowTo = useFlowLink()
  const { resetPassword } = useAuth()
  const { getCurrentTenant } = useTenant()
  const { showSuccess, parseError } = useToast()
  const [resetPasswordError, setResetPasswordError] = useState<string | null>(null)
  const [passwordReset, setPasswordReset] = useState(false)
  const [passwordTyped, setPasswordTyped] = useState(false)
  // The account this link resets (UIX-113); a dead link shows the invalid page.
  const [account, setAccount] = useState<ResetPasswordContext | null>(null)
  const [linkDead, setLinkDead] = useState(false)

  // Get query params
  const clientId = searchParams.get('client_id')
  const tenantId = searchParams.get('tenant_id')
  const expires = searchParams.get('expires')
  const sig = searchParams.get('sig')
  const token = searchParams.get('token')

  // Check if all required query params are present
  const hasValidParams = Boolean((clientId ? 1 : 0) + (tenantId ? 1 : 0) === 1 && expires && sig && token) && !linkDead
  const requestId = searchParams.get('request_id')
  const passwordConfig = getCurrentTenant()?.password_config
  const resetSchema = useMemo(() => buildResetPasswordSchema(passwordConfig), [passwordConfig])

  const {
    register,
    handleSubmit,
    watch,
    setError,
    formState: { errors, isSubmitting }
  } = useForm<ResetPasswordFormData>({
    resolver: yupResolver(resetSchema),
    defaultValues: {
      password: "",
      confirmPassword: ""
    },
    mode: 'onSubmit',
    reValidateMode: 'onSubmit'
  })

  const passwordValue = watch("password") || ""

  useEffect(() => {
    if (!expires || !sig || !token || (clientId ? 1 : 0) + (tenantId ? 1 : 0) !== 1) return
    let cancelled = false
    fetchResetPasswordContext({
      client_id: clientId || undefined,
      tenant_id: tenantId || undefined,
      expires, sig, token,
      request_id: requestId || undefined,
    })
      .then((ctx) => { if (!cancelled) setAccount(ctx) })
      .catch((err: unknown) => {
        // 400/401: the link is unusable. Anything else (rate limit, network)
        // leaves the form usable without the account name.
        const status = (err as { status?: number })?.status
        if (!cancelled && (status === 400 || status === 401)) setLinkDead(true)
      })
    return () => { cancelled = true }
  }, [clientId, tenantId, expires, sig, token, requestId])

  const identity = account ? { email: account.email || undefined, username: account.username || undefined } : undefined

  useEffect(() => {
    if (passwordValue.length > 0) setPasswordTyped(true)
  }, [passwordValue])

  const onSubmit = async (data: ResetPasswordFormData) => {
    if (!hasValidParams) {
      setResetPasswordError(t('password.reset.invalidLink'))
      return
    }

    setResetPasswordError(null)
    try {
      await resetPassword({
        password: { new_password: data.password },
        queryParams: {
          client_id: clientId || undefined,
          tenant_id: tenantId || undefined,
          expires: expires!,
          sig: sig!,
          token: token!,
          request_id: requestId || undefined,
        }
      })
      setPasswordReset(true)
      showSuccess(t('password.reset.success'))
    } catch (error: unknown) {
      // Inline only: a flow error is not also a toast (UIX-111). A policy
      // refusal goes next to the new password (UIX-113).
      const parsed = parseError(error)
      const placed = applyServerErrors(parsed, setError, { new_password: "password" }, [["password", "password"]])
      setResetPasswordError(placed ? null : parsed.message || t('password.reset.failed'))
    }
  }

  if (!hasValidParams) {
    return (
      <div className="flex flex-col gap-8 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
            <AlertCircle className="size-7 text-destructive" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.reset-password-invalid.title')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('loginPages.reset-password-invalid.subtitle')}
          </p>
        </div>

        <div className="flex flex-col gap-2">
          <Button
            type="button"
            onClick={() => navigate('/forgot-password')}
            className="w-full"
          >
            {t('password.reset.requestNewLink')}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={() => navigate(flowTo('/login'))}
            className="w-full"
          >
            {t('common.actions.backToLogin')}
          </Button>
        </div>
      </div>
    )
  }

  if (passwordReset) {
    return (
      <div className="flex flex-col gap-8 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
            <CheckCircle2 className="size-7 text-success-text" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.reset-password-success.title')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('loginPages.reset-password-success.subtitle')}
          </p>
        </div>

        <Button
          type="button"
          onClick={() => navigate(flowTo('/login'))}
          className="w-full"
        >
          {t('password.reset.goToLogin')}
        </Button>
      </div>
    )
  }

  const confirmPasswordField = register("confirmPassword")

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.reset-password-form.title')}</h1>
        <p className="text-sm text-muted-foreground">
          {account ? (
            <Trans
              i18nKey="password.reset.subtitleForAccount"
              values={{ account: account.email || account.username }}
              components={{ account: <span className="font-medium text-foreground" /> }}
            />
          ) : (
            t('loginPages.reset-password-form.subtitle')
          )}
        </p>
      </div>

      <form onSubmit={handleSubmit(onSubmit)}>
        {/* Hidden identifier so password managers update the right saved entry. */}
        <input type="text" name="username" autoComplete="username" value={account?.username || account?.email || ""} readOnly hidden />
        <FieldGroup>
          {resetPasswordError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{resetPasswordError}</span>
            </div>
          )}
          <FormPasswordField
            label={t('password.reset.newPasswordLabel')}
            placeholder={t('password.reset.newPasswordPlaceholder')}
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.password?.message}
            required
            footer={
              passwordTyped ? (
                <PasswordRequirements password={passwordValue} config={passwordConfig} identity={identity} />
              ) : undefined
            }
            {...register("password")}
          />
          <FormPasswordField
            label={t('password.reset.confirmPasswordLabel')}
            placeholder={t('password.reset.confirmPasswordPlaceholder')}
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.confirmPassword?.message}
            required
            {...confirmPasswordField}
          />
          <FormSubmitButton
            isSubmitting={isSubmitting}
            submitText={t('password.reset.submit')}
            submittingText={t('password.reset.submitting')}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>
    </div>
  )
}

export default ResetPasswordForm
