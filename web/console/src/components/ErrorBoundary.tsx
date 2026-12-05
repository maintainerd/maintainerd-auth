import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AlertCircle, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

interface ErrorBoundaryProps {
  children: ReactNode
  /** `shell` keeps the signed-in shell around the error; `page` is the root. */
  variant?: 'page' | 'shell'
  /** A change (the route) clears the error, so navigating away recovers. */
  resetKey?: string
}

interface ErrorBoundaryState {
  error: Error | null
}

// A lazy page whose chunk is gone: the app was redeployed under the open tab.
function isChunkLoadError(error: unknown): boolean {
  const e = error as { name?: string; message?: string } | null
  return e?.name === 'ChunkLoadError' || /dynamically imported module|Importing a module script failed/i.test(e?.message ?? '')
}

/**
 * The one error page (UIX-013). At the root it is the full-page error, outside
 * the boot gate, so a crash while booting is never a white screen. Around the
 * shell's outlet it keeps the sidebar and top bar and offers a retry.
 */
class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { error: null }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    // Surface the error for diagnostics; a real telemetry sink can hook in here.
    console.error('Unhandled application error:', error, info.componentStack)
  }

  componentDidUpdate(prevProps: ErrorBoundaryProps): void {
    if (this.state.error && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ error: null })
    }
  }

  render(): ReactNode {
    const { error } = this.state
    if (!error) return this.props.children
    return (
      <ErrorState
        error={error}
        variant={this.props.variant ?? 'page'}
        onRetry={() => this.setState({ error: null })}
      />
    )
  }
}

function ErrorState({ error, variant, onRetry }: { error: Error; variant: 'page' | 'shell'; onRetry: () => void }) {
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

export default ErrorBoundary
