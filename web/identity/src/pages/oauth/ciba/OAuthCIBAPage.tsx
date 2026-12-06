import { useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button } from '@maintainerd/maintainerd-ui'
import { errorMessage } from '@/services/api/errors'
import { RequestedAccess } from '@/components/oauth/RequestedAccess'
import { useTenant } from '@/hooks/useTenant'
import { useDecideOAuthCIBA, useOAuthCIBARequest } from '@/hooks/useOAuth'

export default function OAuthCIBAPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const authReqId = useMemo(() => searchParams.get('auth_req_id') || '', [searchParams])
  // The binding message comes from the server's record of auth_req_id, never
  // from the URL: whoever crafts the link must not choose what the user reads
  // when matching the two screens (UIX-108).
  const requestQuery = useOAuthCIBARequest(authReqId)
  const request = requestQuery.data ?? null
  const [status, setStatus] = useState<'idle' | 'approved' | 'denied'>('idle')
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  const [submitError, setError] = useState<string | null>(authReqId ? null : t('oauth.ciba.missing'))
  // A failed submit replaces the lookup failure, as it did when both shared one state.
  const error = submitError ?? (requestQuery.error ? errorMessage(requestQuery.error, i18n.t('oauth.ciba.notPending')) : null)
  const { mutateAsync: decideOAuthCIBA } = useDecideOAuthCIBA()

  const submit = async (approved: boolean) => {
    if (!authReqId) {
      setError(t('oauth.ciba.missing'))
      return
    }
    setPending(approved ? 'approve' : 'deny')
    try {
      await decideOAuthCIBA({ authReqId, approved })
      setStatus(approved ? 'approved' : 'denied')
    } catch (err) {
      setError(errorMessage(err, t('oauth.ciba.failed')))
      setPending(null)
    }
  }

  if (status !== 'idle') {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="flex flex-col gap-8 text-center" role="status">
          <div className="flex flex-col items-center gap-3">
            <div className="flex size-14 items-center justify-center rounded-full bg-success-subtle">
              <CheckCircle2 className="size-7 text-success-text" />
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">
              {status === 'approved' ? t('loginPages.oauth-ciba-approved.title') : t('loginPages.oauth-ciba-denied.title')}
            </h1>
          </div>
          <Button className="w-full" onClick={() => navigate('/login-success', { replace: true })}>
            {t('common.actions.continue')}
          </Button>
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8">
        <div className="flex flex-col items-center gap-2 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">
            {request?.client_name ? t('oauth.ciba.titleNamed', { client: request.client_name }) : t('loginPages.oauth-ciba-confirm.title')}
          </h1>
          {request?.binding_message && (
            <p className="text-sm text-muted-foreground">
              <Trans
                i18nKey="oauth.ciba.bindingMessage"
                values={{ message: request.binding_message }}
                components={{ message: <span className="font-medium text-foreground" /> }}
              />
            </p>
          )}
        </div>

        {request && <RequestedAccess scopes={request.scopes} />}

        {error && (
          <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
            <AlertCircle className="mt-0.5 size-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <div className="flex items-center gap-2">
          <Button className="flex-1" onClick={() => submit(true)} disabled={pending !== null || !request}>
            {pending === 'approve' ? t('oauth.common.approving') : t('oauth.common.approve')}
          </Button>
          <Button variant="outline" className="flex-1" onClick={() => submit(false)} disabled={pending !== null || !request}>
            {pending === 'deny' ? t('oauth.common.denying') : t('oauth.common.deny')}
          </Button>
        </div>
      </div>
    </LoginLayout>
  )
}
