import { useTranslation } from 'react-i18next'
import { LoadingScreen } from '@maintainerd/auth-platform/components/LoadingScreen'

/**
 * The one full-page wait: boot, authorizing, signing in, a page's first data.
 * It never changes its look; `message` tells a screen reader what the wait is for.
 */
const AppLoadingScreen = ({ message }: { message?: string }) => {
  const { t } = useTranslation()
  return <LoadingScreen message={t('common.status.splash', { message: message ?? t('components.appLoadingScreen.loading') })} />
}

export default AppLoadingScreen
