import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { FormPasswordField, applyServerErrors } from '@/components/form'
import { FormPasswordFieldWithPolicy } from '@/components/inputs'
import { useAuth } from '@/hooks/useAuth'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useTenant } from '@/hooks/useTenant'
import { useChangePassword, useSendPasswordResetLink } from '@/hooks/useAccount'
import { isRateLimitError, rateLimitMessage } from '@/services/api/rateLimit'
import { SecurityFormPage, SECURITY_ROUTE } from './components/SecurityFormPage'

interface PasswordForm {
  current_password: string
  new_password: string
  confirm_password: string
}

export default function ChangePasswordPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, parseError } = useToast()
  const { getCurrentTenant } = useTenant()
  const [useResetLink, setUseResetLink] = useState(false)
  const [resetSent, setResetSent] = useState(false)
  const [throttled, setThrottled] = useState<string | null>(null)

  // Drives the live requirement checklist so the rules shown match the tenant's
  // actual policy rather than a hardcoded guess.
  const passwordConfig = getCurrentTenant()?.password_config

  // The reset-link fallback emails the account's own address. The signed-in
  // account lives in one place, the auth store (UIX-110).
  const { account } = useAuth()

  const form = useForm<PasswordForm>({
    defaultValues: { current_password: '', new_password: '', confirm_password: '' },
  })

  // A failure is shown next to the button, not in a toast (UIX-111).
  const resetMutation = useSendPasswordResetLink(account?.email ?? '', {
    onSuccess: () => setResetSent(true),
  })

  const changeMutation = useChangePassword({
    onSuccess: (result) => {
      showSuccess(
        result.reauthentication_required
          ? t('account.security.password.successReauth')
          : result.other_sessions_revoked
            ? t('account.security.password.successOthersRevoked')
            : t('account.security.password.success'),
      )
      navigate(SECURITY_ROUTE)
    },
    onError: (err) => {
      const status = (err as { status?: number }).status
      // The throttle is not a problem with either password, so it goes above the
      // form. Left on the new-password field it read as "your new password was
      // rejected", which would send the user off inventing a different one.
      if (isRateLimitError(err)) {
        setThrottled(rateLimitMessage(err))
        return
      }
      if (status === 401) {
        form.setError('current_password', { message: t('account.security.passwordIncorrect') })
        return
      }
      // Validation details go on their fields (UIX-104). Policy rejections
      // (too short, reused, breached) are about the NEW password, so they
      // belong on that field rather than in a toast.
      const parsed = parseError(err)
      const fields = { current_password: 'current_password', new_password: 'new_password' } as const
      if (!applyServerErrors(parsed, form.setError, fields)) {
        form.setError('new_password', { message: parsed.message || t('account.security.password.error') })
      }
    },
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const change = useMutateOnce(changeMutation.mutateAsync)
  const sendReset = useMutateOnce(resetMutation.mutateAsync)

  const onSubmit = form.handleSubmit((data) => {
    setThrottled(null)
    if (data.new_password !== data.confirm_password) {
      form.setError('confirm_password', { message: t('account.security.password.mismatch') })
      return
    }
    if (data.new_password === data.current_password) {
      form.setError('new_password', { message: t('account.security.password.sameAsCurrent') })
      return
    }
    void change({ currentPassword: data.current_password, newPassword: data.new_password })
  })

  return (
    <SecurityFormPage
      title={t('account.security.password.title')}
      description={t('account.security.password.description')}
      onSubmit={onSubmit}
      submitLabel={t('account.security.password.title')}
      pendingLabel={t('account.security.password.pending')}
      pending={changeMutation.isPending}
      dirty={form.formState.isDirty}
      alert={throttled}
      footer={
        <div className="border-t pt-4 text-sm text-muted-foreground">
          {resetSent ? (
            <p role="status" className="text-success-text">
              {t('account.security.password.reset.sent')}
            </p>
          ) : useResetLink ? (
            <div className="space-y-2">
              {resetMutation.isError && (
                <p role="alert" className="text-destructive">
                  {resetMutation.error instanceof Error && resetMutation.error.message
                    ? resetMutation.error.message
                    : t('account.security.password.reset.error')}
                </p>
              )}
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-full sm:w-auto"
                disabled={!account?.email}
                loading={resetMutation.isPending}
                loadingText={t('account.security.password.reset.sending')}
                onClick={() => void sendReset()}
              >
                {t('account.security.password.reset.send')}
              </Button>
            </div>
          ) : (
            <button
              type="button"
              className="underline underline-offset-4 hover:text-foreground"
              onClick={() => setUseResetLink(true)}
            >
              {t('account.security.password.reset.forgot')}
            </button>
          )}
        </div>
      }
    >
      <FormPasswordField
        label={t('account.security.currentPassword')}
        autoComplete="current-password"
        error={form.formState.errors.current_password?.message}
        {...form.register('current_password', { required: t('account.security.currentPasswordRequired') })}
      />
      <FormPasswordFieldWithPolicy
        label={t('account.security.password.newPassword')}
        autoComplete="new-password"
        error={form.formState.errors.new_password?.message}
        passwordConfig={passwordConfig}
        identity={{ email: account?.email }}
        {...form.register('new_password', { required: t('account.security.password.newPasswordRequired') })}
      />
      <FormPasswordField
        label={t('account.security.password.confirmPassword')}
        autoComplete="new-password"
        error={form.formState.errors.confirm_password?.message}
        {...form.register('confirm_password', { required: t('account.security.password.confirmPasswordRequired') })}
      />
    </SecurityFormPage>
  )
}
