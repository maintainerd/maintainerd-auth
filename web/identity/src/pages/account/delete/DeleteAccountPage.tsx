import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useNavigate } from 'react-router-dom'
import { AlertCircle, ArrowLeft, ShieldAlert, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { FormPasswordField } from '@/components/form'
import { Button } from '@maintainerd/maintainerd-ui'
import { useAuth } from '@/hooks/useAuth'
import { useDeleteAccount } from '@/hooks/useAccount'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { ApiError } from '@/services/api/errors'
import { isRateLimitError, rateLimitMessage } from '@/services/api/rateLimit'
import { ACCOUNT_DELETION_SCHEDULED_ROUTE } from '@/utils/postAuthRoute'
import { reauthenticateRoute } from '@/utils/oauthRedirect'

const DATA_ROUTE = '/account/data'
const DELETE_ROUTE = '/account/delete'

interface DeleteForm {
  current_password: string
}

// Self-service account deletion (D1). The account is disabled at once and
// erased after the tenant's grace period; the user is emailed a link that
// cancels it until then. The request needs the current password, or a recent
// sign-in for an account that has none.
export default function DeleteAccountPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { account, logout } = useAuth()
  const graceDays = account?.account_deletion_grace_days ?? 14
  const [confirming, setConfirming] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm<DeleteForm>({ defaultValues: { current_password: '' } })

  const mutation = useDeleteAccount({
    onSuccess: async (result) => {
      // Land on the confirmation first. Dropping the local session while this
      // page is still mounted lets the route guard send the person to /login
      // over the confirmation, which then never stays on screen (UIX-309). The
      // confirmation is an open route, so it renders signed out too. flushSync:
      // as a transition the move waits for the page's chunk, and on a slow
      // connection the sign-out below overtakes it.
      const params = new URLSearchParams({ on: result.scheduled_for })
      if (result.erased) params.set('erased', '1')
      navigate(`${ACCOUNT_DELETION_SCHEDULED_ROUTE}?${params}`, { replace: true, flushSync: true })
      // Every session was revoked with the request; drop the local one too.
      try {
        await logout()
      } catch {
        // The session is already gone server-side, so /logout may refuse; the
        // local state is cleared either way.
      }
    },
    onError: (err) => {
      setConfirming(false)
      if (isRateLimitError(err)) {
        setFormError(rateLimitMessage(err))
        return
      }
      if ((err as { status?: number }).status === 401) {
        form.setError('current_password', { message: t('account.delete.passwordIncorrect') })
        return
      }
      setFormError(err instanceof Error && err.message ? err.message : t('account.delete.error'))
    },
  })
  // A second click while the request is in flight is ignored (UIX-306).
  const deleteAccount = useMutateOnce(mutation.mutateAsync)
  // IDP-020: an account with no password proves itself with a recent sign-in.
  const needsReauth = mutation.error instanceof ApiError && mutation.error.code === 'reauthentication_required'

  return (
    <AccountLayout title={t('account.data.title')}>
      <Link
        to={DATA_ROUTE}
        className="mb-6 inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="size-4" /> {t('account.delete.back')}
      </Link>

      <SettingsCard
        title={t('account.data.delete.title')}
        description={t('account.delete.description')}
        icon={Trash2}
        className="border-destructive/30"
        contentClassName="space-y-6"
      >
        <div className="flex gap-3 rounded-lg border border-warning/30 bg-warning-subtle p-4">
          <ShieldAlert className="mt-0.5 size-5 shrink-0 text-warning-text" />
          <div className="space-y-1 text-sm text-warning-text">
            <p className="font-medium">{t('account.delete.warning.title')}</p>
            <ul className="list-outside list-disc space-y-0.5 ps-4">
              <li>{t('account.delete.warning.signedOut')}</li>
              {graceDays > 0 ? (
                <li>{t('account.delete.warning.erasedAfter', { days: graceDays })}</li>
              ) : (
                <li>{t('account.delete.warning.erasedNow')}</li>
              )}
              <li>{t('account.delete.warning.appsLoseAccess')}</li>
            </ul>
          </div>
        </div>

        {needsReauth ? (
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning-subtle p-3 text-sm text-warning-text">
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{t('account.delete.reauth.message')}</span>
            </div>
            <Button
              className="w-full sm:w-auto"
              onClick={async () => {
                // Signed out first so every sign-in method (password, SMS,
                // provider) runs a fresh authentication; return_to brings the
                // user back here to finish.
                try {
                  await logout()
                } finally {
                  navigate(reauthenticateRoute(DELETE_ROUTE), { replace: true })
                }
              }}
            >
              {t('account.delete.reauth.action')}
            </Button>
          </div>
        ) : (
          <form noValidate
            className="w-full space-y-4"
            onSubmit={form.handleSubmit((data) => {
              setFormError(null)
              if (!confirming) {
                setConfirming(true)
                return
              }
              void deleteAccount(data.current_password)
            })}
          >
            {formError && (
              <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {formError}
              </p>
            )}
            <FormPasswordField
              label={t('account.delete.currentPassword')}
              autoComplete="current-password"
              description={t('account.delete.currentPasswordHint')}
              error={form.formState.errors.current_password?.message}
              {...form.register('current_password')}
            />
            {confirming && (
              <p className="text-sm font-medium text-destructive">
                {t('account.delete.confirm', { days: Math.max(graceDays, 0) })}
              </p>
            )}
            <div className="flex flex-col-reverse gap-2 pt-2 sm:flex-row sm:justify-end">
              <Button
                type="button"
                variant="outline"
                className="w-full sm:w-auto"
                onClick={() => (confirming ? setConfirming(false) : navigate(DATA_ROUTE))}
                disabled={mutation.isPending}
              >
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" variant="destructive" className="w-full sm:w-auto" disabled={mutation.isPending}>
                {mutation.isPending
                  ? t('account.delete.deleting')
                  : confirming ? t('account.delete.confirmAction') : t('account.data.delete.action')}
              </Button>
            </div>
          </form>
        )}
      </SettingsCard>
    </AccountLayout>
  )
}
