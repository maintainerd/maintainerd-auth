import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useNavigate } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { FormInputField, FormPasswordField, applyServerErrors } from '@/components/form'
import { useToast } from '@/hooks/useToast'
import { USERNAME_MAX, USERNAME_MIN, usernameProblem } from '@maintainerd/auth-platform/lib/username'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useChangeUsername } from '@/hooks/useAccount'
import { isRateLimitError, rateLimitMessage } from '@/services/api/rateLimit'
import { SecurityFormPage, SECURITY_ROUTE } from './components/SecurityFormPage'

interface UsernameForm {
  username: string
  current_password: string
}

export default function ChangeUsernamePage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, parseError } = useToast()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm<UsernameForm>({ defaultValues: { username: '', current_password: '' } })

  const mutation = useChangeUsername({
    onSuccess: () => {
      showSuccess(t('account.security.username.success'))
      navigate(SECURITY_ROUTE)
    },
    onError: (err) => {
      // The per-account password throttle is shared with the email, password and
      // delete-account forms, so it is not about anything on this page — it
      // belongs above the form, not on an input.
      if (isRateLimitError(err)) {
        setFormError(rateLimitMessage(err))
        return
      }
      if ((err as { status?: number }).status === 401) {
        form.setError('current_password', { message: t('account.security.passwordIncorrect') })
        return
      }
      // Surface a conflict on the field itself rather than only in a toast —
      // "already taken" is about this input and the user needs to edit it.
      // The API names the field new_username (ChangeUsernameDTO) (UIX-313).
      const fields = { new_username: 'username', current_password: 'current_password' } as const
      if (applyServerErrors(parseError(err), form.setError, fields, [
        ['already taken', 'username', t('account.security.username.taken')],
        ["account's own email", 'username', t('account.security.username.notOwnEmail')],
      ])) return
      setFormError(err instanceof Error && err.message ? err.message : t('account.security.username.error'))
    },
  })

  // A second submit while the request is in flight is ignored (UIX-306).
  const change = useMutateOnce(mutation.mutateAsync)

  return (
    <SecurityFormPage
      title={t('account.security.username.title')}
      description={t('account.security.username.description')}
      onSubmit={form.handleSubmit((data) => { setFormError(null); void change({ username: data.username.trim(), currentPassword: data.current_password }) })}
      submitLabel={t('common.actions.save')}
      pendingLabel={t('common.actions.saving')}
      pending={mutation.isPending}
      dirty={form.formState.isDirty}
      alert={formError}
    >
      <FormInputField
        label={t('account.security.username.newUsername')}
        placeholder={t('account.security.username.newUsername')}
        autoComplete="username"
        description={t('account.security.username.hint')}
        error={form.formState.errors.username?.message}
        {...form.register('username', {
          required: t('account.security.username.required'),
          // Mirrors the backend rule so the user is told before a round trip.
          validate: (value) => {
            const problem = usernameProblem(value.trim())
            return !problem || t(`account.security.username.${problem}`, { min: USERNAME_MIN, max: USERNAME_MAX })
          },
        })}
      />
      {/* Required by user.ChangeUsernameDTO — the service re-checks it against
          the stored hash before allowing an identifier change. */}
      <FormPasswordField
        label={t('account.security.currentPassword')}
        autoComplete="current-password"
        error={form.formState.errors.current_password?.message}
        {...form.register('current_password', { required: t('account.security.currentPasswordRequired') })}
      />
    </SecurityFormPage>
  )
}
