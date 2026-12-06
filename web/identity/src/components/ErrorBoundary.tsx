import { useEffect } from 'react'
import { useRouteError } from 'react-router-dom'
import { AlertCircle, RefreshCw } from 'lucide-react'
import { Button } from '@maintainerd/maintainerd-ui'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import i18n from '@/i18n'

// A lazy page whose chunk is gone: the app was redeployed under the open tab.
function isChunkLoadError(error: unknown): boolean {
  const e = error as { name?: string; message?: string } | null
  return e?.name === 'ChunkLoadError' || /dynamically imported module|Importing a module script failed/i.test(e?.message ?? '')
}

/**
 * The one error page (UIX-111), the same as the console's, as the root route's
 * `errorElement` (UIX-110). It sits outside the boot gate, so a crash in boot,
 * the guard or branding shows this branded page rather than a white screen;
 * the router clears it on the next navigation. A failed lazy chunk after a
 * deploy says so and offers a reload.
 */
export function RouteErrorBoundary() {
  const error = useRouteError()

  useEffect(() => {
    // Surface the error for diagnostics; a real telemetry sink can hook in here.
    console.error('Unhandled application error:', error)
  }, [error])

  const chunk = isChunkLoadError(error)
  return (
    <LoginLayout>
      <StatusMessage
        alert
        icon={chunk ? RefreshCw : AlertCircle}
        tone={chunk ? 'info' : 'danger'}
        title={i18n.t(chunk ? 'components.errorBoundary.newVersionTitle' : 'components.errorBoundary.errorTitle')}
        description={i18n.t(
          chunk ? 'components.errorBoundary.newVersionDescription' : 'components.errorBoundary.errorDescription',
        )}
      >
        <Button onClick={() => window.location.reload()}>{i18n.t('common.actions.reloadPage')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}
