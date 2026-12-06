import { useEffect, useState } from 'react'
import { AlertCircle, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { ListSkeleton } from '@/components/details'
import AccountLayout from '@/components/layout/AccountLayout'
import { Button } from '@maintainerd/maintainerd-ui'
import { listOAuthConsentGrants, revokeOAuthConsentGrant } from '@/services/api/oauth'
import type { OAuthConsentGrant } from '@/services/api/oauth/types'
import { useToast } from '@/hooks/useToast'
import { describeScope } from '@/lib/scopes'

export default function OAuthGrantsPage() {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()
  const [grants, setGrants] = useState<OAuthConsentGrant[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [revoking, setRevoking] = useState<string | null>(null)

  const load = async () => {
    setLoading(true)
    setError(null)
    try {
      setGrants(await listOAuthConsentGrants())
    } catch (err) {
      setError(err instanceof Error ? err.message : i18n.t('oauth.grants.loadFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
  }, [])

  const revoke = async (grantId: string) => {
    setRevoking(grantId)
    try {
      await revokeOAuthConsentGrant(grantId)
      setGrants((items) => items.filter((item) => item.consent_grant_id !== grantId))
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
          <p className="rounded-md border p-4 text-center text-sm text-muted-foreground">
            {t('oauth.grants.empty')}
          </p>
        )}

        <div className="grid gap-3">
          {grants.map((grant) => (
            <div key={grant.consent_grant_id} className="rounded-md border p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0 space-y-2">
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
