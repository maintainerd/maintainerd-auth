import { useEffect } from 'react'
import { useLocation, useNavigate, useRouteError } from 'react-router-dom'
import { AlertCircle, RefreshCw, WifiOff } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import { usePageFailure } from '@maintainerd/auth-platform/hooks/usePageFailure'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

const reloadPage = () => window.location.reload()

const FAILURES = {
  offline: { icon: WifiOff, tone: 'info', titleKey: 'components.errorBoundary.offlineTitle', descriptionKey: 'components.errorBoundary.offlineDescription' },
  reload: { icon: RefreshCw, tone: 'info', titleKey: 'components.errorBoundary.newVersionTitle', descriptionKey: 'components.errorBoundary.newVersionDescription' },
  error: { icon: AlertCircle, tone: 'danger', titleKey: 'components.errorBoundary.errorTitle', descriptionKey: 'components.errorBoundary.errorDescription' },
} as const

/**
 * The one error page (UIX-013), as a route `errorElement` (UIX-011). On the
 * root route it is the full-page error, outside the boot gate, so a crash while
 * booting is never a white screen. Around the shell's outlet it keeps the
 * sidebar and top bar and offers a retry; navigating away clears it.
 */
export function RouteErrorBoundary({ variant = 'page' }: { variant?: 'page' | 'shell' }) {
  const error = useRouteError()
  const location = useLocation()
  const navigate = useNavigate()

  useEffect(() => {
    // Surface the error for diagnostics; a real telemetry sink can hook in here.
    console.error('Unhandled application error:', error)
  }, [error])

  // The router clears a route's error on a new location, so re-entering the
  // same URL re-renders the page in place.
  const retry = () => navigate({ pathname: location.pathname, search: location.search, hash: location.hash }, { replace: true })
  return <ErrorState error={error} variant={variant} onRetry={retry} />
}

function ErrorState({ error, variant, onRetry }: { error: unknown; variant: 'page' | 'shell'; onRetry: () => void }) {
  const { currentTenant } = useTenant()
  const { t } = useTranslation()
  const failure = usePageFailure(error, reloadPage)
  const { icon, tone, titleKey, descriptionKey } = FAILURES[failure]
  const message = (
    <StatusMessage
      alert
      variant={variant}
      icon={icon}
      tone={tone}
      title={t(titleKey)}
      description={t(descriptionKey)}
    >
      {failure !== 'error' || variant === 'page' ? (
        <Button onClick={reloadPage}>{t('components.errorBoundary.reloadPage')}</Button>
      ) : (
        <Button variant="outline" onClick={onRetry}>{t('common.actions.tryAgain')}</Button>
      )}
    </StatusMessage>
  )
  return variant === 'page' ? <LoginLayout branding={currentTenant?.branding}>{message}</LoginLayout> : message
}

