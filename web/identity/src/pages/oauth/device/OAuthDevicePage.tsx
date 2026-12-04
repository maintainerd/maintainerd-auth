import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button } from '@/components/ui/button'
import { FormCodeField } from '@/components/inputs'
import { RequestedAccess } from '@/components/oauth/RequestedAccess'
import { approveOAuthDevice, denyOAuthDevice, lookupOAuthDevice } from '@/services/api/oauth'
import type { OAuthPendingRequest } from '@/services/api/oauth/types'
import { errorMessage } from '@/services/api/errors'
import { useTenant } from '@/hooks/useTenant'

/**
 * Device authorization (RFC 8628). Two steps: enter the code, then review the
 * application and permissions the server recorded for it, then approve or
 * deny. Approving blind is how device-code phishing works (UIX-108).
 */
export default function OAuthDevicePage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { currentTenant } = useTenant()
  const initialCode = useMemo(() => searchParams.get('user_code') || '', [searchParams])
  const [userCode, setUserCode] = useState(initialCode)
  const [request, setRequest] = useState<OAuthPendingRequest | null>(null)
  const [looking, setLooking] = useState(false)
  const [status, setStatus] = useState<'idle' | 'approved' | 'denied'>('idle')
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  const [error, setError] = useState<string | null>(null)

  const lookup = useCallback(async (code: string) => {
    if (!code) {
      setError('Enter the code shown on your device.')
      return
    }
    setError(null)
    setLooking(true)
    try {
      setRequest(await lookupOAuthDevice(code))
    } catch (err) {
      setError(errorMessage(err, 'This code is not valid or has expired. Check the code on your device.'))
    } finally {
      setLooking(false)
    }
  }, [])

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
      if (approved) {
        await approveOAuthDevice(code)
        setStatus('approved')
      } else {
        await denyOAuthDevice(code)
        setStatus('denied')
      }
    } catch (err) {
      setError(errorMessage(err, 'The request could not be completed.'))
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
              {status === 'approved' ? 'Device approved' : 'Device denied'}
            </h1>
          </div>
          <Button className="w-full" onClick={() => navigate('/login-success', { replace: true })}>
            Continue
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
            <h1 className="text-2xl font-semibold tracking-tight">Authorize {request.client_name || 'this device'}</h1>
            <p className="text-sm text-muted-foreground">
              Only approve if you started this on your own device and it shows the code{' '}
              <span className="font-mono font-medium text-foreground">{userCode.trim()}</span>.
            </p>
          </div>

          {errorAlert}

          <div className="space-y-2">
            <p className="text-sm font-medium">{request.client_name || 'The application'} will be able to:</p>
            <RequestedAccess scopes={request.scopes} />
          </div>

          <div className="flex items-center gap-2">
            <Button className="flex-1" onClick={() => submit(true)} disabled={pending !== null}>
              {pending === 'approve' ? 'Approving…' : 'Approve'}
            </Button>
            <Button variant="outline" className="flex-1" onClick={() => submit(false)} disabled={pending !== null}>
              {pending === 'deny' ? 'Denying…' : 'Deny'}
            </Button>
          </div>
          <Button variant="link" className="text-sm" onClick={() => { setRequest(null); setError(null) }} disabled={pending !== null}>
            Use a different code
          </Button>
        </div>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <form className="flex flex-col gap-8" onSubmit={onLookup} noValidate>
        <div className="flex flex-col items-center gap-2 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">Authorize device</h1>
          <p className="text-sm text-muted-foreground">Enter the code shown on your device.</p>
        </div>

        {errorAlert}

        <div>
          <FormCodeField
            id="oauth-device-code"
            label="User code"
            value={userCode}
            onChange={(event) => setUserCode(event.target.value.toUpperCase())}
            className="uppercase tracking-[0.3em]"
            autoComplete="off"
          />
        </div>

        <Button type="submit" className="w-full" loading={looking}>
          Continue
        </Button>
      </form>
    </LoginLayout>
  )
}
