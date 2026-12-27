import { useTranslation } from 'react-i18next'
import { Button } from '@maintainerd/maintainerd-ui'

/** In place of a list that could not be loaded: "empty" would be a false statement. */
export function LoadFailed({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation()
  return (
    <div role="alert" className="flex flex-col items-center gap-3 py-8 text-center">
      <p className="text-sm text-destructive">{t('common.status.loadFailed')}</p>
      <Button size="sm" variant="outline" onClick={onRetry}>{t('common.actions.tryAgain')}</Button>
    </div>
  )
}
