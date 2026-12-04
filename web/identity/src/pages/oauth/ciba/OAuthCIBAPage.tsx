import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button } from '@/components/ui/button'
import { approveOAuthCIBA, denyOAuthCIBA, lookupOAuthCIBA } from '@/services/api/oauth'
import type { OAuthPendingRequest } from '@/services/api/oauth/types'
import { errorMessage } from '@/services/api/errors'
import { RequestedAccess } from '@/components/oauth/RequestedAccess'
import { useTenant } from '@/hooks/useTenant'

export default function OAuthCIBAPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { currentTenant } = useTenant()
  const authReqId = useMemo(() => searchParams.get('auth_req_id') || '', [searchParams])
  // The binding message comes from the server's record of auth_req_id, never
  // from the URL: whoever crafts the link must not choose what the user reads
  // when matching the two screens (UIX-108).
  const [request, setRequest] = useState<OAuthPendingRequest | null>(null)
  const [status, setStatus] = useState<'idle' | 'approved' | 'denied'>('idle')
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  const [error, setError] = useState<string | null>(authReqId ? null : 'Authentication request is missing.')

  useEffect(() => {
    if (!authReqId) return
    let cancelled = false
    lookupOAuthCIBA(authReqId)
      .then((r) => { if (!cancelled) setRequest(r) })
      .catch((err) => { if (!cancelled) setError(errorMessage(err, 'This request is no longer pending.')) })
    return () => { cancelled = true }
  }, [authReqId])

  const submit = async (approved: boolean) => {
    if (!authReqId) {
      setError('Authentication request is missing.')
      return
    }
    setPending(approved ? 'approve' : 'deny')
    try {
      if (approved) {
        await approveOAuthCIBA(authReqId)
        setStatus('approved')
      } else {
        await denyOAuthCIBA(authReqId)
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
              {status === 'approved' ? 'Request approved' : 'Request denied'}
            </h1>
          </div>
          <Button className="w-full" onClick={() => navigate('/login-success', { replace: true })}>
            Continue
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
            {request?.client_name ? `Confirm sign in to ${request.client_name}` : 'Confirm sign in'}
          </h1>
          {request?.binding_message && (
            <p className="text-sm text-muted-foreground">
              Check that your other screen shows:{' '}
              <span className="font-medium text-foreground">{request.binding_message}</span>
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
            {pending === 'approve' ? 'Approving…' : 'Approve'}
          </Button>
          <Button variant="outline" className="flex-1" onClick={() => submit(false)} disabled={pending !== null || !request}>
            {pending === 'deny' ? 'Denying…' : 'Deny'}
          </Button>
        </div>
      </div>
    </LoginLayout>
  )
}
