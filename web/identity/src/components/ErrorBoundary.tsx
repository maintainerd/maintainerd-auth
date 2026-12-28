import { useEffect } from 'react'
import { useRouteError } from 'react-router-dom'
import { AlertCircle, RefreshCw, WifiOff } from 'lucide-react'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import { usePageFailure } from '@maintainerd/auth-platform/hooks/usePageFailure'
import LoginLayout from '@/components/layout/LoginLayout'
import i18n from '@/i18n'

const reloadPage = () => window.location.reload()

const FAILURES = {
  offline: { icon: WifiOff, tone: 'info', titleKey: 'components.errorBoundary.offlineTitle', descriptionKey: 'components.errorBoundary.offlineDescription' },
  reload: { icon: RefreshCw, tone: 'info', titleKey: 'components.errorBoundary.newVersionTitle', descriptionKey: 'components.errorBoundary.newVersionDescription' },
  error: { icon: AlertCircle, tone: 'danger', titleKey: 'components.errorBoundary.errorTitle', descriptionKey: 'components.errorBoundary.errorDescription' },
} as const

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

  const { icon, tone, titleKey, descriptionKey } = FAILURES[usePageFailure(error, reloadPage)]
  return (
    <LoginLayout>
      <StatusMessage
        alert
        icon={icon}
        tone={tone}
        title={i18n.t(titleKey)}
        description={i18n.t(descriptionKey)}
      >
        <Button onClick={reloadPage}>{i18n.t('common.actions.reloadPage')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}
