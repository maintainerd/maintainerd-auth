import { useState } from 'react'
import { AppWindow, AlertCircle, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import AccountLayout from '@/components/layout/AccountLayout'
import { Button, ListSkeleton } from '@maintainerd/maintainerd-ui'
import { useToast } from '@/hooks/useToast'
import { useOAuthConsentGrants, useRevokeOAuthConsentGrant } from '@/hooks/useOAuth'
import { appLogo } from '@/utils/branding'
import { describeScope } from '@/lib/scopes'

export default function OAuthGrantsPage() {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()
  const grantsQuery = useOAuthConsentGrants()
  const grants = grantsQuery.data ?? []
  const loading = grantsQuery.isPending
  const error = grantsQuery.error
    ? (grantsQuery.error instanceof Error ? grantsQuery.error.message : i18n.t('oauth.grants.loadFailed'))
    : null
  const { mutateAsync: revokeOAuthConsentGrant } = useRevokeOAuthConsentGrant()
  const [revoking, setRevoking] = useState<string | null>(null)

  const revoke = async (grantId: string) => {
    setRevoking(grantId)
    try {
      await revokeOAuthConsentGrant(grantId)
      showSuccess(t('oauth.grants.revoked'))
    } catch (err) {
      showError(err)
    } finally {
      setRevoking(null)
    }
  }

  return (
    // Part of the account area, with its nav, not a sign-in screen (UIX-115).
    <AccountLayout title={t('loginPages.oauth-grants-list.title')}>
      <div className="flex flex-col gap-6">
        <p className="text-sm text-muted-foreground">{t('loginPages.oauth-grants-list.subtitle')}</p>

        {loading && <ListSkeleton rows={2} label={t('common.status.loading')} />}

        {error && (
          <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 size-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {!loading && !error && grants.length === 0 && (
          <div className="flex flex-col items-center gap-1.5 rounded-lg border bg-card px-6 py-11 text-center">
            <span aria-hidden className="mb-1.5 flex size-10 items-center justify-center rounded-full bg-[var(--md-icon-container-bg,var(--tint))] text-[var(--md-icon-container-text,var(--tint-foreground))]">
              <AppWindow className="size-5" />
            </span>
            <p className="text-sm font-semibold">{t('oauth.grants.empty')}</p>
            <p className="text-sm text-muted-foreground">{t('oauth.grants.emptyHint')}</p>
          </div>
        )}

        <div className="grid gap-3">
          {grants.map((grant) => (
            <div key={grant.consent_grant_id} className="rounded-md border p-4">
              <div className="flex items-start justify-between gap-3">
                <span aria-hidden className="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-tint text-tint-foreground">
                  {appLogo(grant.client_logo_url) ? <img src={appLogo(grant.client_logo_url)} alt="" className="size-full bg-card object-contain" referrerPolicy="no-referrer" /> : <AppWindow className="size-5" />}
                </span>
                <div className="min-w-0 flex-1 space-y-2">
                  <p className="font-medium">{grant.client_name}</p>
                  <div className="flex flex-wrap gap-1.5">
                    {grant.scopes.map((scope) => (
                      <span key={scope} title={scope} className="rounded border px-2 py-0.5 text-xs text-muted-foreground">
                        {describeScope(scope) ?? <span className="font-mono">{scope}</span>}
                      </span>
                    ))}
                  </div>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => revoke(grant.consent_grant_id)}
                  disabled={revoking === grant.consent_grant_id}
                  aria-label={t('oauth.grants.revokeLabel', { client: grant.client_name })}
                >
                  <Trash2 className="size-4" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      </div>
    </AccountLayout>
  )
}
