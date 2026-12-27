import { ServerCrash, Wrench } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router-dom'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import type { ServiceUnavailableState } from '@/app/boot'
import LoginLayout from '@/components/layout/LoginLayout'

/**
 * Our servers do not answer, or the tenant is in maintenance, which is planned
 * and has its own words (TEN-033). Try again returns to the page that was
 * refused; reloading this one would show it forever.
 */
const ServiceUnavailablePage = () => {
  const { t, i18n } = useTranslation()
  const { state } = useLocation() as { state: Partial<ServiceUnavailableState> | null }
  const maintenance = state?.maintenance

  const tryAgain = () => {
    if (state?.from) window.location.replace(state.from)
    else window.location.reload()
  }

  return (
    <LoginLayout>
      <StatusMessage
        alert
        icon={maintenance ? Wrench : ServerCrash}
        tone={maintenance ? 'warning' : 'danger'}
        title={t(maintenance ? 'status.maintenance.title' : 'status.serviceUnavailable.title')}
        description={
          maintenance ? (
            <>
              <span className="block whitespace-pre-line break-words">{maintenance.message || t('status.maintenance.description')}</span>
              {maintenance.until !== undefined && (
                <span className="mt-2 block">
                  {t('status.maintenance.until', {
                    time: new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(maintenance.until),
                  })}
                </span>
              )}
            </>
          ) : (
            t('status.serviceUnavailable.description')
          )
        }
      >
        <Button onClick={tryAgain}>{t('common.actions.tryAgain')}</Button>
      </StatusMessage>
    </LoginLayout>
  )
}

export default ServiceUnavailablePage
