import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AlertCircle, RefreshCw } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'

interface ErrorBoundaryProps {
  children: ReactNode
}

interface ErrorBoundaryState {
  error: Error | null
}

// A lazy page whose chunk is gone: the app was redeployed under the open tab.
export function isChunkLoadError(error: unknown): boolean {
  const e = error as { name?: string; message?: string } | null
  return e?.name === 'ChunkLoadError' || /dynamically imported module|Importing a module script failed/i.test(e?.message ?? '')
}

/**
 * The one error page (UIX-111), the same as the console's. It sits outside the
 * boot gate (UIX-110), so a crash in boot, the guard or branding shows this
 * branded page rather than a white screen. A failed lazy chunk after a deploy
 * says so and offers a reload.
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

  render(): ReactNode {
    const { error } = this.state
    if (!error) return this.props.children
    const chunk = isChunkLoadError(error)
    return (
      <LoginLayout>
        <StatusMessage
          alert
          icon={chunk ? RefreshCw : AlertCircle}
          tone={chunk ? 'info' : 'danger'}
          title={chunk ? 'A new version is available' : 'Something went wrong'}
          description={
            chunk
              ? 'This page was updated while it was open. Reload to continue.'
              : 'An unexpected error occurred. Reloading the page usually resolves it.'
          }
        >
          <Button onClick={() => window.location.reload()}>Reload page</Button>
        </StatusMessage>
      </LoginLayout>
    )
  }
}

export default ErrorBoundary
