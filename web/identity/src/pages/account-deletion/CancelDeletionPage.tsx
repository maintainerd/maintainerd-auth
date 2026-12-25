import { Link, useSearchParams } from 'react-router-dom'
import { AlertCircle, CheckCircle2, LifeBuoy } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import LoginLayout from '@/components/layout/LoginLayout'
import { Button, StatusMessage } from '@maintainerd/maintainerd-ui'
import { useCancelAccountDeletion } from '@/hooks/useAccount'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useFlowLink } from '@/utils/flowContext'

// The emailed cancel link of a pending account deletion (D1). It asks for a
// click rather than cancelling on load, so a mail scanner that opens links
// does not spend the token.
export default function CancelDeletionPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const flowTo = useFlowLink()
  const token = params.get('token') ?? ''
  const mutation = useCancelAccountDeletion(token)
  // A second click while the request is in flight is ignored (UIX-306).
  const cancel = useMutateOnce(mutation.mutateAsync)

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
        <Button onClick={() => void cancel()} disabled={mutation.isPending}>
          {mutation.isPending ? t('status.cancelDeletion.cancelling') : t('status.cancelDeletion.cancel')}
        </Button>
        {backToSignIn}
      </StatusMessage>
    </LoginLayout>
  )
}
