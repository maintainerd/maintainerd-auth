import { SearchX, ServerCrash, Wrench } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router-dom'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import type { ServiceUnavailableState } from '@/app/boot'
import LoginLayout from '@/components/layout/LoginLayout'
import { formatDateTime } from '@/lib/format'

/**
 * Our servers do not answer, or the tenant is in maintenance, which is planned
 * and has its own words (TEN-033), or no tenant has this address. Try again returns to the page that was
 * refused; reloading this one would show it forever.
 */
const ServiceUnavailablePage = ({ unknownAddress = false }: { unknownAddress?: boolean }) => {
  const { t } = useTranslation()
  const { state } = useLocation() as { state: Partial<ServiceUnavailableState> | null }
  const maintenance = state?.maintenance
  const what = maintenance ? 'maintenance' : unknownAddress ? 'unknownAddress' : 'serviceUnavailable'

  const tryAgain = () => {
    if (state?.from) window.location.replace(state.from)
    else window.location.reload()
  }

  return (
    <LoginLayout>
      <StatusMessage
        alert
        icon={{ maintenance: Wrench, unknownAddress: SearchX, serviceUnavailable: ServerCrash }[what]}
        tone={({ maintenance: 'warning', unknownAddress: 'info', serviceUnavailable: 'danger' } as const)[what]}
        title={t(`status.${what}.title`)}
        description={
          maintenance ? (
            <>
              <span className="block whitespace-pre-line break-words">{maintenance.message || t('status.maintenance.description')}</span>
              {maintenance.until !== undefined && (
                <span className="mt-2 block">
                  {t('status.maintenance.until', { time: formatDateTime(maintenance.until) })}
                </span>
              )}
            </>
          ) : (
            t(`status.${what}.description`)
          )
        }
      >
        <Button onClick={tryAgain}>{t('common.actions.tryAgain')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
