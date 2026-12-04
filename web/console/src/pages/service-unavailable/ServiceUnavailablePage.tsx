import { ServerCrash } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'
import { useTenant } from '@/hooks/useTenant'

/**
 * The console cannot reach its backend, or (`misconfigured`) the deployment
 * names no identity origin to sign in at, so a guessed host is never used.
 */
const ServiceUnavailablePage = ({ misconfigured = false }: { misconfigured?: boolean }) => {
  const { currentTenant } = useTenant()

  return (
    <LoginLayout branding={currentTenant?.branding}>
      <StatusMessage
        icon={ServerCrash}
        tone="danger"
        title={misconfigured ? 'Console is not configured' : 'Service unavailable'}
        description={
          misconfigured
            ? 'No sign-in address is configured for this console. Set VITE_AUTH_IDENTITY_BASE_URL in its runtime configuration.'
            : "We're unable to connect to our servers right now. This is usually temporary — please wait a moment and try again."
        }
      >
        <Button onClick={() => window.location.reload()}>Try again</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
