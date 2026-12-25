import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button } from '@maintainerd/maintainerd-ui'
import { FormCodeField } from '@/components/inputs'
import { RequestedAccess } from '@/components/oauth/RequestedAccess'
import type { OAuthPendingRequest } from '@/services/api/oauth/types'
import { errorMessage } from '@/services/api/errors'
import { useTenant } from '@/hooks/useTenant'
import { useDecideOAuthDevice, useLookupOAuthDevice } from '@/hooks/useOAuth'

/**
 * Device authorization (RFC 8628). Two steps: enter the code, then review the
 * application and permissions the server recorded for it, then approve or
 * deny. Approving blind is how device-code phishing works (UIX-108).
 */
export default function OAuthDevicePage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const { currentTenant } = useTenant()
  const initialCode = useMemo(() => searchParams.get('user_code') || '', [searchParams])
  const [userCode, setUserCode] = useState(initialCode)
  const [request, setRequest] = useState<OAuthPendingRequest | null>(null)
  const [looking, setLooking] = useState(false)
  const [status, setStatus] = useState<'idle' | 'approved' | 'denied'>('idle')
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  const [error, setError] = useState<string | null>(null)
  const { mutateAsync: lookupOAuthDevice } = useLookupOAuthDevice()
  const { mutateAsync: decideOAuthDevice } = useDecideOAuthDevice()

  const lookup = useCallback(async (code: string) => {
    if (!code) {
      setError(i18n.t('loginPages.oauth-device-authorize.subtitle'))
      return
    }
    setError(null)
    setLooking(true)
    try {
      setRequest(await lookupOAuthDevice(code))
    } catch (err) {
      // The status is the signal, not the server's text: a 400 or 404 here is an
      // unknown, expired or malformed code, and the server's phrase for it is a
      // protocol one ("invalid or expired user_code") that is not translated.
      // Throttles and outages keep their own message (UIX-319).
      const status = (err as { status?: number } | null)?.status
      setError(status === 400 || status === 404
        ? i18n.t('oauth.device.invalidCode')
        : errorMessage(err, i18n.t('oauth.device.invalidCode')))
    } finally {
      setLooking(false)
    }
  }, [lookupOAuthDevice])

  // A verification_uri_complete link carries the code: describe it straight
  // away, but never approve without the user's click.
  useEffect(() => {
    if (initialCode) void lookup(initialCode)
  }, [initialCode, lookup])

  const onLookup = (e: FormEvent) => {
    e.preventDefault()
    void lookup(userCode.trim())
  }

  const submit = async (approved: boolean) => {
    const code = userCode.trim()
    setError(null)
    setPending(approved ? 'approve' : 'deny')
    try {
      await decideOAuthDevice({ userCode: code, approved })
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
              {status === 'approved' ? t('loginPages.oauth-device-approved.title') : t('loginPages.oauth-device-denied.title')}
            </h1>
          </div>
          <Button className="w-full" onClick={() => navigate('/login-success', { replace: true })}>
            {t('common.actions.continue')}
          </Button>
        </div>
      </LoginLayout>
    )
  }

  const errorAlert = error && (
    <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
      <AlertCircle className="mt-0.5 size-4 shrink-0" />
      <span>{error}</span>
    </div>
  )

  if (request) {
    return (
      <LoginLayout branding={currentTenant?.branding}>
        <div className="flex flex-col gap-8">
          <div className="flex flex-col items-center gap-2 text-center">
            <h1 className="text-2xl font-semibold tracking-tight">
              {request.client_name ? t('oauth.device.titleNamed', { client: request.client_name }) : t('oauth.device.title')}
            </h1>
            <p className="text-sm text-muted-foreground">
              <Trans
                i18nKey="oauth.device.warning"
                values={{ code: userCode.trim() }}
                components={{ code: <span className="font-mono font-medium text-foreground" /> }}
              />
            </p>
          </div>

          {errorAlert}

          <div className="space-y-2">
            <p className="text-sm font-medium">
              {request.client_name ? t('oauth.device.scopesNamed', { client: request.client_name }) : t('oauth.device.scopes')}
            </p>
            <RequestedAccess scopes={request.scopes} />
          </div>

          <div className="flex items-center gap-2">
            <Button className="flex-1" onClick={() => submit(true)} disabled={pending !== null}>
              {pending === 'approve' ? t('oauth.common.approving') : t('oauth.common.approve')}
            </Button>
            <Button variant="outline" className="flex-1" onClick={() => submit(false)} disabled={pending !== null}>
              {pending === 'deny' ? t('oauth.common.denying') : t('oauth.common.deny')}
            </Button>
          </div>
          <Button variant="link" className="text-sm" onClick={() => { setRequest(null); setError(null) }} disabled={pending !== null}>
            {t('oauth.device.differentCode')}
          </Button>
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <form className="flex flex-col gap-8" onSubmit={onLookup} noValidate>
        <div className="flex flex-col items-center gap-2 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.oauth-device-authorize.title')}</h1>
          <p className="text-sm text-muted-foreground">{t('loginPages.oauth-device-authorize.subtitle')}</p>
        </div>

        {errorAlert}

        <div>
          <FormCodeField
            id="oauth-device-code"
            label={t('oauth.device.codeLabel')}
            value={userCode}
            onChange={(event) => setUserCode(event.target.value.toUpperCase())}
            className="uppercase tracking-[0.3em]"
            autoComplete="off"
          />
        </div>

        <Button type="submit" className="w-full" loading={looking}>
          {t('common.actions.continue')}
        </Button>
      </form>
    </LoginLayout>
  )
}
