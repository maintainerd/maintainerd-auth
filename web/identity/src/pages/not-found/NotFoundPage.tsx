import { useNavigate } from 'react-router-dom'
import { Compass } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import LoginLayout from '@/components/layout/LoginLayout'

/**
 * Catch-all page for unknown routes. Keeps the user inside the branded shell
 * and offers a clear path back to sign in instead of a blank screen.
 */
const NotFoundPage = () => {
  const navigate = useNavigate()

  return (
    <LoginLayout>
      <StatusMessage
        icon={Compass}
        title="Page not found"
        description="The page you're looking for doesn't exist or may have moved."
      >
        <Button onClick={() => navigate('/login', { replace: true })}>Back to sign in</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default NotFoundPage
