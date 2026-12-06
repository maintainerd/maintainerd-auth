import { Link, useSearchParams } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, LifeBuoy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { Button } from '@maintainerd/maintainerd-ui'
import { cancelAccountDeletion } from '@/services/api/account'
import { useFlowLink } from '@/utils/flowContext'

// The emailed cancel link of a pending account deletion (D1). It asks for a
// click rather than cancelling on load, so a mail scanner that opens links
// does not spend the token.
export default function CancelDeletionPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const flowTo = useFlowLink()
  const token = params.get('token') ?? ''
  const mutation = useMutation({ mutationFn: () => cancelAccountDeletion(token) })

  const backToSignIn = (
    <Button variant="outline" asChild>
      <Link to={flowTo('/login')}>{t('common.actions.backToSignIn')}</Link>
    </Button>
  )

  if (mutation.isSuccess) {
    return (
      <LoginLayout>
        <StatusMessage
          icon={CheckCircle2}
          tone="success"
          title={t('status.cancelDeletion.restoredTitle')}
          description={t('status.cancelDeletion.restoredDescription')}
        >
          <Button asChild>
            <Link to={flowTo('/login')}>{t('common.actions.signIn')}</Link>
          </Button>
        </StatusMessage>
      </LoginLayout>
    )
  }

  if (!token || mutation.isError) {
    return (
      <LoginLayout>
        <StatusMessage
          icon={AlertCircle}
          tone="danger"
          alert={mutation.isError}
          title={t('status.cancelDeletion.invalidTitle')}
          description={t('status.cancelDeletion.invalidDescription')}
        >
          {backToSignIn}
        </StatusMessage>
      </LoginLayout>
    )
  }

  return (
    <LoginLayout>
      <StatusMessage
        icon={LifeBuoy}
        tone="warning"
        title={t('status.cancelDeletion.title')}
        description={t('status.cancelDeletion.description')}
      >
        <Button onClick={() => mutation.mutate()} disabled={mutation.isPending}>
          {mutation.isPending ? t('status.cancelDeletion.cancelling') : t('status.cancelDeletion.cancel')}
        </Button>
        {backToSignIn}
      </StatusMessage>
    </LoginLayout>
  )
}
