import { useEffect } from 'react'
import { useLocation, useNavigate, useRouteError } from 'react-router-dom'
import { AlertCircle, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

// A lazy page whose chunk is gone: the app was redeployed under the open tab.
function isChunkLoadError(error: unknown): boolean {
  const e = error as { name?: string; message?: string } | null
  return e?.name === 'ChunkLoadError' || /dynamically imported module|Importing a module script failed/i.test(e?.message ?? '')
}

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
  const chunk = isChunkLoadError(error)
  const message = (
    <StatusMessage
      alert
      variant={variant}
      icon={chunk ? RefreshCw : AlertCircle}
      tone={chunk ? 'info' : 'danger'}
      title={chunk ? t('components.errorBoundary.newVersionTitle') : t('components.errorBoundary.errorTitle')}
      description={
        chunk
          ? t('components.errorBoundary.newVersionDescription')
          : t('components.errorBoundary.errorDescription')
      }
    >
      {chunk || variant === 'page' ? (
        <Button onClick={() => window.location.reload()}>{t('components.errorBoundary.reloadPage')}</Button>
      ) : (
        <Button variant="outline" onClick={onRetry}>{t('common.actions.tryAgain')}</Button>
      )}
    </StatusMessage>
  )
  return variant === 'page' ? <LoginLayout branding={currentTenant?.branding}>{message}</LoginLayout> : message
}

