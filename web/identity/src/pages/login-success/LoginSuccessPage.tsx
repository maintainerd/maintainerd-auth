import { useEffect, useRef } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { getRequestId } from '@/utils/oauthRedirect'
import { ACCOUNT_ROUTE, resumeOAuthContinuation } from '@/utils/oauthContinuation'

/**
 * The single OAuth2 continuation point after a completed sign-in. It always
 * leaves: it resumes the pending authorize request with the request_id handle
 * (primary) or the legacy sessionStorage return-to / invite callback (defensive
 * fallback); with nothing to resume it is a direct login → the account profile.
 *
 * So it shows only the splash while it works (UIX-111). It used to render a
 * "You're signed in" card and an account grid that flashed before every
 * redirect; the account area has its own navigation.
 */
export default function LoginSuccessPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const redirectedRef = useRef(false)
  const requestId = getRequestId(searchParams)

  useEffect(() => {
    if (redirectedRef.current) return
    redirectedRef.current = true
    void (async () => {
      if (await resumeOAuthContinuation(requestId, navigate)) return
      navigate(ACCOUNT_ROUTE, { replace: true })
    })()
  }, [navigate, requestId])

  return <AppLoadingScreen message={t('login.success.signingIn')} />
}
