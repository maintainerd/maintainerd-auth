import { useTranslation } from 'react-i18next'
import { LoadingScreen } from '@maintainerd/auth-platform/components/LoadingScreen'

/**
 * The one full-page wait: boot, and the sign-in hand-overs. It never changes
 * its look; `message` tells a screen reader what the wait is for.
 */
const AppLoadingScreen = ({ message }: { message?: string }) => {
  const { t } = useTranslation()
  return <LoadingScreen message={t('common.status.splash', { message: message ?? t('components.loadingScreen.loading') })} />
}

export default AppLoadingScreen
