import { ServerCrash } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'

const ServiceUnavailablePage = () => (
  <LoginLayout>
    <StatusMessage
      icon={ServerCrash}
      tone="danger"
      title="Service unavailable"
      description="We're unable to connect to our servers right now. This is usually temporary — please wait a moment and try again."
    >
      <Button onClick={() => window.location.reload()}>Try again</Button>
    </StatusMessage>
  </LoginLayout>
)

export default ServiceUnavailablePage
