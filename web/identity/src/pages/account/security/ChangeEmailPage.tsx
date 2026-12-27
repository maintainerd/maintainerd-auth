import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { FormPasswordField, applyServerErrors } from '@/components/form'
import { FormCodeField, FormEmailField } from '@/components/inputs'
import { useAuth } from '@/hooks/useAuth'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useInitiateEmailChange, useVerifyEmailChange } from '@/hooks/useAccount'
import { isRateLimitError, rateLimitMessage } from '@/services/api/rateLimit'
import { SecurityFormPage, SECURITY_ROUTE } from './components/SecurityFormPage'

interface EmailForm {
  new_email: string
  current_password: string
}

interface CodeForm {
  otp: string
}

export default function ChangeEmailPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, parseError } = useToast()
  const { refreshAccount } = useAuth()
  const [sent, setSent] = useState(false)
  const [pendingEmail, setPendingEmail] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm<EmailForm>({ defaultValues: { new_email: '', current_password: '' } })

  const mutation = useInitiateEmailChange({
    onSuccess: (_data, vars) => {
      setPendingEmail(vars.newEmail)
      setSent(true)
    },
    onError: (err) => {
      const status = (err as { status?: number }).status
      if (isRateLimitError(err)) {
        setFormError(rateLimitMessage(err))
        return
      }
      // Only a 403 the server tagged `step_up_required` is a step-up problem —
      // the interceptor already ran and retried the ceremony, so reaching here
      // means it was cancelled or unavailable. Any other 403 is a genuine
      // permission denial and must keep the server's own explanation.
      if (status === 403 && (err as { code?: string }).code === 'step_up_required') {
        setFormError(t('account.security.email.stepUpRequired'))
        return
      }
      if (status === 401) {
        form.setError('current_password', { message: t('account.security.passwordIncorrect') })
        return
      }
      // The uniqueness check answers 400 with "already in use"; it belongs on
      // the field the user can fix, like any validation detail.
      const fields = { new_email: 'new_email', current_password: 'current_password' } as const
      if (applyServerErrors(parseError(err), form.setError, fields, [['already in use', 'new_email', t('account.security.email.inUse')]])) return
      setFormError(err instanceof Error && err.message ? err.message : t('account.security.email.error'))
    },
  })

  const codeForm = useForm<CodeForm>({ defaultValues: { otp: '' } })

  const verifyMutation = useVerifyEmailChange({
    onSuccess: () => {
      showSuccess(t('account.security.email.success'))
      void refreshAccount()
      navigate(SECURITY_ROUTE)
    },
    onError: (err) => {
      const status = (err as { status?: number }).status
      if (status === 400 || status === 401 || status === 404) {
        codeForm.setError('otp', { message: t('account.security.email.code.invalid') })
        return
      }
      setFormError(err instanceof Error && err.message ? err.message : t('account.security.email.code.error'))
    },
  })

  // A second submit while a request is in flight is ignored (UIX-306).
  const initiate = useMutateOnce(mutation.mutateAsync)
  const verify = useMutateOnce(verifyMutation.mutateAsync)

  // Step 2. The backend emails a 6-digit OTP, so this page has to collect it —
  // without this the flow dead-ended: the code arrived with nowhere to enter it.
  if (sent) {
    return (
      <SecurityFormPage
        title={t('account.security.email.code.title')}
        description={t('account.security.email.code.description', { email: pendingEmail })}
        onSubmit={codeForm.handleSubmit((data) => { setFormError(null); void verify(data.otp.trim()) })}
        submitLabel={t('account.security.email.code.submit')}
        pendingLabel={t('account.security.email.code.pending')}
        pending={verifyMutation.isPending}
        dirty={codeForm.formState.isDirty}
        alert={formError}
      >
        <FormCodeField
          label={t('account.security.email.code.label')}
          numeric
          placeholder="000000"
          maxLength={6}
          autoComplete="one-time-code"
          error={codeForm.formState.errors.otp?.message}
          {...codeForm.register('otp', {
            required: t('account.security.email.code.required'),
            pattern: { value: /^\d{6}$/, message: t('account.security.email.code.pattern') },
          })}
        />
        <button
          type="button"
          className="text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground"
          onClick={() => { setSent(false); codeForm.reset() }}
        >
          {t('account.security.email.code.useDifferent')}
        </button>
      </SecurityFormPage>
    )
  }

  return (
    <SecurityFormPage
      title={t('account.security.email.title')}
      description={t('account.security.email.description')}
      onSubmit={form.handleSubmit((data) => { setFormError(null); void initiate({ newEmail: data.new_email.trim(), currentPassword: data.current_password }) })}
      submitLabel={t('account.security.email.submit')}
      pendingLabel={t('account.security.email.pending')}
      pending={mutation.isPending}
      dirty={form.formState.isDirty}
      alert={formError}
    >
      <FormEmailField
          label={t('account.security.email.newEmail')}
          placeholder={t('account.security.email.newEmailPlaceholder')}
          autoComplete="email"
          error={form.formState.errors.new_email?.message}
          {...form.register('new_email', {
            required: t('account.security.email.required'),
            pattern: {
              value: /^[^\s@]+@[^\s@]+\.[^\s@]+$/,
              message: t('account.security.email.invalid'),
            },
        })}
      />
      {/* Required by user.ChangeEmailRequestDTO. */}
      <FormPasswordField
        label={t('account.security.currentPassword')}
        autoComplete="current-password"
        error={form.formState.errors.current_password?.message}
        {...form.register('current_password', { required: t('account.security.currentPasswordRequired') })}
      />
    </SecurityFormPage>
  )
}
