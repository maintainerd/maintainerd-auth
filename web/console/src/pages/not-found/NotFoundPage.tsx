import { useNavigate } from 'react-router-dom'
import { Compass } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { DASHBOARD_ROUTE } from '@/utils/postAuthRoute'

/**
 * The console's 404, rendered inside the signed-in shell (the catch-all route
 * is a child of PrivateLayout), so the sidebar stays and the way back is one
 * click. A signed-out visitor never sees it: an unknown path is protected and
 * starts sign-in first.
 */
const NotFoundPage = () => {
  const navigate = useNavigate()

  return (
    <StatusMessage
      variant="shell"
      icon={Compass}
      title="Page not found"
      description="The page you're looking for doesn't exist or may have moved."
    >
      <Button variant="outline" onClick={() => navigate(DASHBOARD_ROUTE, { replace: true })}>
        Back to dashboard
      </Button>
    </StatusMessage>
  )
}

export default NotFoundPage
