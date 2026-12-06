import { Link, useSearchParams } from 'react-router-dom'
import { MailCheck, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { Button } from '@maintainerd/maintainerd-ui'
import { useFlowLink } from '@/utils/flowContext'
import { EMPTY_VALUE, formatDateTime } from '@/lib/format'

// Shown after DELETE /account (D1). The session is already gone, so this is a
// signed-out page: it says when the account is erased and where the cancel
// link went.
export default function DeletionScheduledPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const flowTo = useFlowLink()
  const erased = params.get('erased') === '1'
  const formatted = formatDateTime(params.get('on'), 'dateTimeLong')
  const when = formatted === EMPTY_VALUE ? null : formatted

  return (
    <LoginLayout>
      <StatusMessage
        icon={erased ? Trash2 : MailCheck}
        tone={erased ? 'neutral' : 'warning'}
        title={erased ? t('status.deletionScheduled.erasedTitle') : t('status.deletionScheduled.title')}
        description={
          erased
            ? t('status.deletionScheduled.erasedDescription')
            : when
              ? t('status.deletionScheduled.descriptionOn', { when })
              : t('status.deletionScheduled.description')
        }
      >
        <Button variant="outline" asChild>
          <Link to={flowTo('/login')}>{t('common.actions.backToSignIn')}</Link>
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}
