import { useState } from "react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { FormSubmitButton, applyServerErrors } from "@/components/form"
import { FormEmailField } from "@/components/inputs"
import { FieldGroup } from "@/components/ui/field"
import { Link, useSearchParams } from "react-router-dom"
import { forgotPasswordSchema, type ForgotPasswordFormData } from "@/lib/validations"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { AlertCircle, CheckCircle2 } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { useFlowLink } from '@/utils/flowContext'

const ForgotPasswordForm = () => {
  const { t } = useTranslation()
  const flowTo = useFlowLink()
  const [searchParams] = useSearchParams()
  const { forgotPassword } = useAuth()
  const { showSuccess, parseError } = useToast()
  const [forgotPasswordError, setForgotPasswordError] = useState<string | null>(null)
  const [emailSent, setEmailSent] = useState(false)

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting }
  } = useForm<ForgotPasswordFormData>({
    resolver: yupResolver(forgotPasswordSchema),
    defaultValues: {
      email: ""
    },
    mode: 'onSubmit',
    reValidateMode: 'onSubmit'
  })

  const onSubmit = async (data: ForgotPasswordFormData) => {
    setForgotPasswordError(null)
    try {
      await forgotPassword(data.email, searchParams.get("request_id") || undefined)
      setEmailSent(true)
      showSuccess(t('password.forgot.sent'))
    } catch (error: unknown) {
      // Inline only: a flow error is not also a toast (UIX-111); validation
      // details go on the email field (UIX-104).
      const parsed = parseError(error)
      const placed = applyServerErrors(parsed, setError, { email: "email" })
      setForgotPasswordError(placed ? null : parsed.message || t('password.forgot.failed'))
    }
  }

  if (emailSent) {
    return (
      <div className="flex flex-col gap-6 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
            <CheckCircle2 className="size-7 text-success-text" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.forgot-password-sent.title')}</h1>
          <p className="max-w-xs text-sm text-muted-foreground">
            {t('loginPages.forgot-password-sent.subtitle')}
          </p>
        </div>

        <Button asChild className="w-full">
          <Link to={flowTo('/login')}>{t('common.actions.backToLogin')}</Link>
        </Button>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.forgot-password-form.title')}</h1>
        <p className="text-sm text-muted-foreground">
          {t('loginPages.forgot-password-form.subtitle')}
        </p>
      </div>

      <form onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {forgotPasswordError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{forgotPasswordError}</span>
            </div>
          )}
          <FormEmailField
            label={t('password.forgot.emailLabel')}
            placeholder={t('password.forgot.emailPlaceholder')}
            disabled={isSubmitting}
            error={errors.email?.message}
            required
            {...register("email")}
          />
          <FormSubmitButton
            isSubmitting={isSubmitting}
            submitText={t('password.forgot.submit')}
            submittingText={t('password.forgot.submitting')}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>

      <div className="text-center text-sm text-muted-foreground">
        <Trans
          i18nKey="password.forgot.rememberPassword"
          components={{
            anchor: <Link to={flowTo('/login')} className="font-medium text-primary underline-offset-4 hover:underline" />,
          }}
        />
      </div>
    </div>
  )
}

export default ForgotPasswordForm
