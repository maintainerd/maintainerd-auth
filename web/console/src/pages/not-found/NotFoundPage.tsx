import { useNavigate } from 'react-router-dom'
import { Compass } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import { DetailsContainer } from '@/components/container'
import { DASHBOARD_ROUTE } from '@/utils/postAuthRoute'

/**
 * The console's 404, rendered inside the signed-in shell (the catch-all route
 * is a child of PrivateLayout), so the sidebar stays and the way back is one
 * click. A signed-out visitor never sees it: an unknown path is protected and
 * starts sign-in first.
 */
const NotFoundPage = () => {
  const navigate = useNavigate()
  const { t } = useTranslation()

  return (
    <DetailsContainer>
      <StatusMessage
        variant="shell"
        icon={Compass}
        title={t('status.notFound.title')}
        description={t('status.notFound.description')}
      >
        <Button variant="outline" onClick={() => navigate(DASHBOARD_ROUTE, { replace: true })}>
          {t('status.notFound.backToDashboard')}
        </Button>
      </StatusMessage>
    </DetailsContainer>
  )
}

export default NotFoundPage
