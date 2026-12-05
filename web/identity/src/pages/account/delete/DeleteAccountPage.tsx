import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useMutation } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'
import { AlertCircle, ArrowLeft, ShieldAlert, Trash2 } from 'lucide-react'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { FormPasswordField } from '@/components/form'
import { Button } from '@/components/ui/button'
import { useAuth } from '@/hooks/useAuth'
import { ApiError } from '@/services/api/client'
import { deleteAccount } from '@/services/api/account'
import { isRateLimitError, rateLimitMessage } from '@/services/api/rateLimit'
import { ACCOUNT_DELETION_SCHEDULED_ROUTE } from '@/utils/postAuthRoute'

const DATA_ROUTE = '/account/data'

/** The grace period in words, as the warning and the button state it. */
function graceLabel(days: number): string {
  if (days <= 0) return 'immediately'
  return days === 1 ? 'after 1 day' : `after ${days} days`
}

interface DeleteForm {
  current_password: string
}

// Self-service account deletion (D1). The account is disabled at once and
// erased after the tenant's grace period; the user is emailed a link that
// cancels it until then. The request needs the current password, or a recent
// sign-in for an account that has none.
export default function DeleteAccountPage() {
  const navigate = useNavigate()
  const { account, logout } = useAuth()
  const graceDays = account?.account_deletion_grace_days ?? 14
  const [confirming, setConfirming] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm<DeleteForm>({ defaultValues: { current_password: '' } })

  const mutation = useMutation({
    mutationFn: (data: DeleteForm) => deleteAccount(data.current_password),
    onSuccess: async (result) => {
      // Every session was revoked with the request; drop the local one too.
      try {
        await logout()
      } finally {
        const params = new URLSearchParams({ on: result.scheduled_for })
        if (result.erased) params.set('erased', '1')
        navigate(`${ACCOUNT_DELETION_SCHEDULED_ROUTE}?${params}`, { replace: true })
      }
    },
    onError: (err) => {
      setConfirming(false)
      if (isRateLimitError(err)) {
        setFormError(rateLimitMessage(err))
        return
      }
      if ((err as { status?: number }).status === 401) {
        form.setError('current_password', { message: 'Current password is incorrect.' })
        return
      }
      setFormError(err instanceof Error && err.message ? err.message : 'Could not delete your account')
    },
  })
  // IDP-020: an account with no password proves itself with a recent sign-in.
  const needsReauth = mutation.error instanceof ApiError && mutation.error.code === 'reauthentication_required'

  return (
    <AccountLayout title="Data & Privacy">
      <Link
        to={DATA_ROUTE}
        className="mb-6 inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="size-4" /> Back to data & privacy
      </Link>

      <SettingsCard
        title="Delete account"
        description="Disable your account now and erase it with all its personal data."
        icon={Trash2}
        className="border-destructive/30"
        contentClassName="space-y-6"
      >
        <div className="flex gap-3 rounded-lg border border-warning/30 bg-warning-subtle p-4">
          <ShieldAlert className="mt-0.5 size-5 shrink-0 text-warning-text" />
          <div className="space-y-1 text-sm text-warning-text">
            <p className="font-medium">Before you continue</p>
            <ul className="list-inside list-disc space-y-0.5">
              <li>You are signed out everywhere and cannot sign in again.</li>
              {graceDays > 0 ? (
                <li>
                  Your account and personal data are erased {graceLabel(graceDays)}. Until then you can cancel
                  with the link we email you.
                </li>
              ) : (
                <li>Your account and personal data are erased immediately. This cannot be undone.</li>
              )}
              <li>Apps you signed in to lose access, and you will be asked to consent again if you cancel.</li>
            </ul>
          </div>
        </div>

        {needsReauth ? (
          <div className="space-y-3">
            <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning-subtle p-3 text-sm text-warning-text">
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>For your security, sign in again, then come back here to delete your account.</span>
            </div>
            <Button
              className="w-full sm:w-auto"
              onClick={async () => {
                try {
                  await logout()
                } finally {
                  navigate('/login', { replace: true })
                }
              }}
            >
              Sign in again
            </Button>
          </div>
        ) : (
          <form
            className="w-full space-y-4"
            onSubmit={form.handleSubmit((data) => {
              setFormError(null)
              if (!confirming) {
                setConfirming(true)
                return
              }
              mutation.mutate(data)
            })}
          >
            {formError && (
              <p role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
                {formError}
              </p>
            )}
            <FormPasswordField
              label="Current password"
              autoComplete="current-password"
              description="Leave it blank if you sign in without a password."
              error={form.formState.errors.current_password?.message}
              {...form.register('current_password')}
            />
            {confirming && (
              <p className="text-sm font-medium text-destructive">
                Are you sure? Your account will be disabled now and erased {graceLabel(graceDays)}.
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
                Cancel
              </Button>
              <Button type="submit" variant="destructive" className="w-full sm:w-auto" disabled={mutation.isPending}>
                {mutation.isPending ? 'Deleting…' : confirming ? 'Yes, delete my account' : 'Delete my account'}
              </Button>
            </div>
          </form>
        )}
      </SettingsCard>
    </AccountLayout>
  )
}
