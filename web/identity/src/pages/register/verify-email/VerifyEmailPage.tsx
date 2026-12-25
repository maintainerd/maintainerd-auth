import { useState } from "react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useForm } from "react-hook-form"
import * as yup from 'yup'
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle, Mail, CheckCircle } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"
import { lazyT } from "@/i18n"
import { FieldGroup, Button } from "@maintainerd/maintainerd-ui"
import { FormSubmitButton } from "@/components/form"
import { FormCodeField } from "@/components/inputs"
import { useResendEmailVerification, useVerifyEmail } from "@/hooks/useEmailVerification"
import LoginLayout from "@/components/layout/LoginLayout"
import { useTenant } from "@/hooks/useTenant"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { getRequestId } from "@/utils/oauthRedirect"
import { finishAuthStep } from "@/utils/oauthContinuation"
import { useFlowLink } from '@/utils/flowContext'

const schema = yup.object({
  code: yup
    .string()
    .required(lazyT('register.verifyEmail.codeRequired'))
    .matches(/^\d{6}$/, lazyT('register.verifyEmail.codeFormat')),
})

type FormData = yup.InferType<typeof schema>

export default function VerifyEmailPage() {
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const flowTo = useFlowLink()
  const { currentTenant } = useTenant()
  const { isAuthenticated, refreshAccount } = useAuth()
  const { showSuccess } = useToast()
  const verifyEmail = useVerifyEmail()
  const resendEmailVerification = useResendEmailVerification()
  const [error, setError] = useState<string | null>(null)
  const [resending, setResending] = useState(false)
  const [verified, setVerified] = useState(false)

  const email = sessionStorage.getItem('register_email') || ''

  // Note: the already-verified / wrong-step redirect is handled centrally by
  // RouteGuard before this page renders.

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting }
  } = useForm<FormData>({
    resolver: yupResolver(schema),
    defaultValues: { code: "" },
  })

  // Six digits only, like the SMS and MFA code fields (UIX-249).
  const codeField = register('code')

  const onSubmit = async (data: FormData) => {
    setError(null)
    try {
      await verifyEmail.mutateAsync({ email, otp: data.code })

      // Active sign-up session: apply the shared continuation rule — continue the
      // pending OAuth authorize (request_id) once fully registered, else route to
      // the next detour step (profile) threading the handle. Otherwise (verified
      // from a login redirect with no session yet) show the success screen and
      // send them to sign in.
      if (isAuthenticated) {
        sessionStorage.removeItem('register_email')
        const fresh = await refreshAccount()
        finishAuthStep({
          returnTo: searchParams.get('return_to'),
          account: fresh,
          tenant: currentTenant,
          requestId: getRequestId(searchParams),
          navigate,
        })
        return
      }
      sessionStorage.removeItem('register_email')
      setVerified(true)
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : t('register.verifyEmail.failed')
      setError(msg)
    }
  }

  const handleResend = async () => {
    setResending(true)
    setError(null)
    try {
      await resendEmailVerification.mutateAsync(email)
      showSuccess(t('register.verifyEmail.resent'))
    } catch (err: unknown) {
      // Inline only: a flow error is not also a toast (UIX-111).
      setError(err instanceof Error ? err.message : t('register.verifyEmail.resendFailed'))
    } finally {
      setResending(false)
    }
  }

  if (verified) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="flex flex-col gap-6 text-center">
          <div className="flex flex-col items-center gap-3">
            <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
              <CheckCircle className="size-7 text-success-text" />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.verify-email-success.title')}</h1>
            <p className="text-sm text-muted-foreground max-w-xs">
              {t('loginPages.verify-email-success.subtitle')}
            </p>
          </div>
          <Button className="w-full" onClick={() => navigate(flowTo('/login'), { replace: true })}>
            {t('common.actions.signIn')}
          </Button>
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-6">
        <div className="flex flex-col items-center gap-3 text-center">
          <div className="flex size-14 items-center justify-center rounded-full bg-primary/10">
            <Mail className="size-7 text-primary" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.verify-email-form.title')}</h1>
          <p className="text-sm text-muted-foreground">
            <Trans
              i18nKey="register.verifyEmail.codeSentTo"
              values={{ email: email || t('register.verifyEmail.yourEmail') }}
              components={{ strong: <strong /> }}
            />
          </p>
        </div>

        {error && (
          <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 size-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <form onSubmit={handleSubmit(onSubmit)}>
          <FieldGroup>
            <FormCodeField
              label={t('register.verifyEmail.codeLabel')}
              placeholder="000000"
              numeric
              disabled={isSubmitting}
              error={errors.code?.message}
              required
              maxLength={6}
              {...codeField}
              onChange={(e) => {
                e.target.value = e.target.value.replace(/\D/g, '').slice(0, 6)
                return codeField.onChange(e)
              }}
            />
            <FormSubmitButton
              isSubmitting={isSubmitting}
              submitText={t('register.verifyEmail.submit')}
              submittingText={t('register.verifyEmail.submitting')}
              className="w-full"
            />
          </FieldGroup>
        </form>

        <div className="flex flex-col items-center gap-1">
          <Button variant="link" size="sm" onClick={handleResend} loading={resending} className="text-muted-foreground">
            {t('register.verifyEmail.resend')}
          </Button>
          <Button
            type="button"
            variant="link"
            size="sm"
            onClick={() => navigate(flowTo('/login'))}
            className="text-muted-foreground"
          >
            {t('common.actions.backToLogin')}
          </Button>
        </div>
      </div>
    </LoginLayout>
  )
}
