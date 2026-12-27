import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { Globe, Monitor, Smartphone, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import AccountLayout from '@/components/layout/AccountLayout'
import { LoadFailed } from '@/components/LoadFailed'
import { SettingsCard } from '@/components/card'
import { ListingItemCard, ListingItemMeta } from '@/components/details'
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from '@maintainerd/maintainerd-ui'
import { useAuth } from '@/hooks/useAuth'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { accountKeys, useRevokeAllSessions, useRevokeOtherSessions, useRevokeSession, useSessions } from '@/hooks/useAccount'
import type { UserSession } from '@/services/api/account'
import { formatDateTime } from '@/lib/format'

function deviceLabel(userAgent?: string): { label: string; icon: typeof Monitor } {
  if (!userAgent) return { label: i18n.t('account.sessions.device.unknownDevice'), icon: Globe }

  const value = userAgent.toLowerCase()
  const mobile = /iphone|android|mobile|ipad/.test(value)
  let os = i18n.t('account.sessions.device.unknownOs')
  if (value.includes('windows')) os = 'Windows'
  else if (value.includes('mac os') || value.includes('macintosh')) os = 'macOS'
  else if (value.includes('iphone') || value.includes('ipad')) os = 'iOS'
  else if (value.includes('android')) os = 'Android'
  else if (value.includes('linux')) os = 'Linux'

  let browser = ''
  if (value.includes('edg')) browser = 'Edge'
  else if (value.includes('chrome')) browser = 'Chrome'
  else if (value.includes('firefox')) browser = 'Firefox'
  else if (value.includes('safari')) browser = 'Safari'

  return { label: browser ? i18n.t('account.sessions.device.browserOnOs', { browser, os }) : os, icon: mobile ? Smartphone : Monitor }
}

function SessionRow({
  session,
  onRevoke,
  revoking,
}: {
  session: UserSession
  onRevoke: (uuid: string) => void
  revoking: boolean
}) {
  const { t } = useTranslation()
  const [confirming, setConfirming] = useState(false)
  const { label, icon: Icon } = deviceLabel(session.user_agent)

  return (
    <ListingItemCard
      icon={Icon}
      className="flex-col gap-2 p-3 sm:flex-row sm:items-center"
      contentClassName="items-center"
      actionClassName="max-sm:pl-12"
      action={(
        <div className="flex shrink-0 items-center gap-2">
          {confirming ? (
            <>
              <Button
                size="sm"
                variant="destructive"
                className="h-9 sm:h-7 text-xs"
                disabled={revoking}
                onClick={() => {
                  onRevoke(session.session_id)
                  setConfirming(false)
                }}
              >
                {t('account.sessions.confirmRevoke')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                className="h-9 sm:h-7 text-xs"
                onClick={() => setConfirming(false)}
              >
                {t('common.actions.cancel')}
              </Button>
            </>
          ) : (
            <Button
              size="sm"
              variant="ghost"
              className="h-9 sm:h-7 gap-1 text-xs text-destructive hover:text-destructive"
              disabled={revoking}
              onClick={() => setConfirming(true)}
            >
              <Trash2 className="size-3" />
              {t('account.sessions.revoke')}
            </Button>
          )}
        </div>
      )}
    >
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <p className="truncate text-sm font-medium">{label}</p>
          {session.is_current && (
            <span className="inline-flex items-center rounded-full bg-info-subtle px-2 py-0.5 text-xs font-medium text-info-text">
              {t('account.devices.thisDevice')}
            </span>
          )}
        </div>
        <ListingItemMeta>
          <span className="break-all">{session.ip_address ?? t('account.sessions.unknownIp')}</span>
          {session.created_at && <span>{t('account.sessions.signedIn', { date: formatDateTime(session.created_at, 'dateNumeric') })}</span>}
          {session.last_used_at && <span>{t('account.sessions.lastActive', { date: formatDateTime(session.last_used_at, 'dateNumeric') })}</span>}
        </ListingItemMeta>
      </div>
    </ListingItemCard>
  )
}

export default function AccountSessionsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { logout } = useAuth()
  const { showError, showSuccess } = useToast()
  const [confirmingAll, setConfirmingAll] = useState(false)

  const { data, isLoading, isError, refetch } = useSessions()
  // This browser first, then as the server orders them.
  const sessions = [...(data ?? [])].sort((a, b) => Number(b.is_current ?? false) - Number(a.is_current ?? false))

  const revokeMutation = useRevokeSession({
    onSuccess: () => showSuccess(t('account.sessions.revoked')),
    onError: (err) => showError(err, t('account.sessions.revokeError')),
  })

  // DELETE /account/sessions calls RevokeAllSessions, which revokes EVERY
  // session for the user — the caller's included — plus every OAuth refresh
  // token. The old label ("Revoke all others") and toast ("All other sessions
  // revoked") described a sign-out-others action the endpoint does not perform,
  // so the user was signed out of the browser in front of them while being told
  // it had been spared. The copy now states what happens, and this browser
  // follows the server: local auth state is cleared and we land on /login
  // instead of leaving a dead session rendering account pages.
  const revokeAllMutation = useRevokeAllSessions({
    onSuccess: async () => {
      showSuccess(t('account.sessions.revokeAll.success'))
      setConfirmingAll(false)
      queryClient.removeQueries({ queryKey: accountKeys.all })
      try {
        await logout()
      } catch {
        // The session backing this browser is already gone, so /logout answering
        // 401 is expected — the store clears auth state either way.
      }
      navigate('/login', { replace: true })
    },
    onError: (err) => showError(err, t('account.sessions.revokeAll.error')),
  })

  // Spares this browser's own session (UIX-115).
  const revokeOthersMutation = useRevokeOtherSessions({
    onSuccess: () => showSuccess(t('account.sessions.revokeOthers.success')),
    onError: (err) => showError(err, t('account.sessions.revokeOthers.error')),
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const revoke = useMutateOnce(revokeMutation.mutateAsync)
  const revokeAll = useMutateOnce(revokeAllMutation.mutateAsync)
  const revokeOthers = useMutateOnce(revokeOthersMutation.mutateAsync)

  const revokeAllAction = sessions.length > 0 ? (
    <div className="flex w-full flex-col justify-end gap-2 sm:w-auto sm:flex-row">
      {sessions.length > 1 && (
        <Button
          size="sm"
          variant="outline"
          className="h-9 sm:h-7 w-full text-xs sm:w-auto"
          disabled={revokeOthersMutation.isPending}
          onClick={() => void revokeOthers()}
        >
          {revokeOthersMutation.isPending ? t('account.sessions.signingOut') : t('account.sessions.revokeOthers.action')}
        </Button>
      )}
      <Button
        size="sm"
        variant="outline"
        className="h-9 sm:h-7 w-full text-xs text-destructive hover:text-destructive sm:w-auto"
        onClick={() => setConfirmingAll(true)}
      >
        {t('account.sessions.revokeAll.action')}
      </Button>
    </div>
  ) : undefined

  return (
    <AccountLayout title={t('account.sessions.title')}>
      <SettingsCard
        title={t('account.sessions.cardTitle')}
        description={t('account.sessions.cardDescription')}
        icon={Monitor}
        action={revokeAllAction}
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton rows={3} label={t('account.sessions.loading')} />}
          {isError && <LoadFailed onRetry={() => void refetch()} />}
          {!isLoading && !isError && sessions.length === 0 && (
            <div className="flex flex-col items-center gap-3 py-8 text-center">
              <Monitor className="size-8 text-muted-foreground/50" />
              <p className="text-sm text-muted-foreground">{t('account.sessions.empty')}</p>
            </div>
          )}
          {!isLoading && sessions.length > 0 && (
            <div className="space-y-2">
              {sessions.map((session: UserSession) => (
                <SessionRow
                  key={session.session_id}
                  session={session}
                  onRevoke={(uuid) => void revoke(uuid)}
                  revoking={revokeMutation.isPending}
                />
              ))}
            </div>
          )}
        </div>
      </SettingsCard>

      {/* A dialog rather than a pair of inline buttons: this action ends the
          session the user is reading the page in, and that needs a sentence to
          say so, not a header button with no room for one. */}
      <Dialog open={confirmingAll} onOpenChange={(open) => { if (!open) setConfirmingAll(false) }}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t('account.sessions.revokeAll.confirmTitle')}</DialogTitle>
            <DialogDescription>{t('account.sessions.revokeAll.confirmDescription')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setConfirmingAll(false)}>{t('common.actions.cancel')}</Button>
            <Button
              variant="destructive"
              disabled={revokeAllMutation.isPending}
              onClick={() => void revokeAll()}
            >
              {revokeAllMutation.isPending ? t('account.sessions.signingOut') : t('account.sessions.revokeAll.action')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AccountLayout>
  )
}
