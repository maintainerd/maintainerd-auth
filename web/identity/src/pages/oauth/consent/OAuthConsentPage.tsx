import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { AlertCircle, X } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { Button } from '@/components/ui/button'
import { fetchOAuthConsentChallenge, submitOAuthConsent } from '@/services/api/oauth'
import type { OAuthConsentChallenge } from '@/services/api/oauth/types'
import { useTenant } from '@/hooks/useTenant'
import { useAuth } from '@/hooks/useAuth'
import { RequestedAccess } from '@/components/oauth/RequestedAccess'
import { errorMessage } from '@/services/api/errors'

export default function OAuthConsentPage() {
  const { challengeId = '' } = useParams()
  const navigate = useNavigate()
  const { currentTenant } = useTenant()
  const { account, logout } = useAuth()
  const [challenge, setChallenge] = useState<OAuthConsentChallenge | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState<'approve' | 'deny' | null>(null)
  // A consent challenge is single-use: once a submit fails it cannot be
  // retried, so the buttons stay off and the way out is back to the app.
  const [submitError, setSubmitError] = useState<string | null>(null)

  useEffect(() => {
    let alive = true
    async function load() {
      try {
        const result = await fetchOAuthConsentChallenge(challengeId)
        if (alive) setChallenge(result)
      } catch (err) {
        if (alive) setError(err instanceof Error ? err.message : 'Consent request unavailable.')
      }
    }
    load()
    return () => { alive = false }
  }, [challengeId])

  const decide = async (approved: boolean) => {
    setPending(approved ? 'approve' : 'deny')
    try {
      const result = await submitOAuthConsent(challengeId, approved)
      window.location.assign(result.redirect_uri)
    } catch (err) {
      setSubmitError(errorMessage(err, 'This request can no longer be completed.'))
      setPending(null)
    }
  }

  // Where the user is sent afterwards: shown so a look-alike name cannot hide
  // an unfamiliar destination (UIX-109).
  let redirectOrigin: URL | null = null
  try {
    redirectOrigin = challenge ? new URL(challenge.redirect_uri) : null
  } catch {
    redirectOrigin = null
  }

  // The client's own links, https only: a registered value is still never
  // rendered as a script or plain-http link (UIX-109).
  const safe = (url?: string) => (url && url.startsWith('https://') ? url : undefined)
  const clientLinks = challenge
    ? ([
        ['Website', safe(challenge.client_uri)],
        ['Privacy policy', safe(challenge.policy_uri)],
        ['Terms of service', safe(challenge.tos_uri)],
      ] as Array<[string, string | undefined]>).filter((link): link is [string, string] => Boolean(link[1]))
    : []
  const clientLogo = safe(challenge?.client_logo_url)

  const switchAccount = async () => {
    try {
      await logout()
    } finally {
      navigate('/login', { replace: true })
    }
  }

  // The same splash every other transition uses — only the message changes.
  if (!challenge && !error) {
    return <AppLoadingScreen branding={currentTenant?.branding} message="Loading request" />
  }

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <div className="flex flex-col gap-8">
        {error && (
          <div className="flex flex-col gap-6 text-center" role="alert">
            <div className="flex flex-col items-center gap-3">
              <div className="flex size-14 items-center justify-center rounded-full bg-destructive/10">
                <AlertCircle className="size-7 text-destructive" />
              </div>
              <h1 className="text-2xl font-semibold tracking-tight">Consent unavailable</h1>
              <p className="text-sm text-muted-foreground">{error}</p>
            </div>
            <Button variant="outline" onClick={() => navigate('/login', { replace: true })}>Back</Button>
          </div>
        )}

        {challenge && (
          <>
            <div className="flex flex-col items-center gap-2 text-center">
              {clientLogo && (
                <img src={clientLogo} alt={`${challenge.client_name} logo`} className="size-12 rounded-md object-contain" referrerPolicy="no-referrer" />
              )}
              <h1 className="text-2xl font-semibold tracking-tight">{challenge.client_name}</h1>
              <p className="text-sm text-muted-foreground">wants access to your account.</p>
              {redirectOrigin && (
                <p className="text-xs text-muted-foreground">
                  You will be returned to <span className="font-medium text-foreground">{redirectOrigin.host}</span>
                </p>
              )}
            </div>

            {account?.email && (
              <div className="flex items-center justify-between gap-3 rounded-md border p-3 text-sm">
                <span className="min-w-0 truncate">
                  Signed in as <span className="font-medium">{account.email}</span>
                </span>
                <Button variant="link" size="sm" className="h-auto shrink-0 p-0" onClick={() => void switchAccount()} disabled={pending !== null}>
                  Not you?
                </Button>
              </div>
            )}

            <div className="space-y-2">
              <p className="text-sm font-medium">
                This will allow {challenge.client_name}
                {challenge.audience && (
                  <> to use <span title={challenge.audience}>{challenge.audience_name || challenge.audience}</span> and</>
                )}{' '}to:
              </p>
              <RequestedAccess scopes={challenge.scopes} />
            </div>

            {clientLinks.length > 0 && (
              <p className="flex flex-wrap justify-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                {clientLinks.map(([label, href]) => (
                  <a key={label} href={href} target="_blank" rel="noopener noreferrer" className="underline underline-offset-4 hover:text-foreground">
                    {label}
                  </a>
                ))}
              </p>
            )}

            {submitError && (
              <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
                <AlertCircle className="mt-0.5 size-4 shrink-0" />
                <span>
                  {submitError}{' '}
                  {redirectOrigin && (
                    <a href={redirectOrigin.origin} className="font-medium underline underline-offset-4">
                      Return to {redirectOrigin.host}
                    </a>
                  )}
                </span>
              </div>
            )}

            <div className="flex items-center gap-2">
              <Button
                className="flex-1"
                onClick={() => decide(true)}
                disabled={pending !== null || submitError !== null}
              >
                {pending === 'approve' ? 'Approving…' : 'Allow'}
              </Button>
              <Button
                variant="outline"
                className="flex-1"
                onClick={() => decide(false)}
                disabled={pending !== null || submitError !== null}
              >
                <X className="mr-2 size-4" />
                {pending === 'deny' ? 'Denying…' : 'Deny'}
              </Button>
            </div>
          </>
        )}
      </div>
    </LoginLayout>
  )
}
