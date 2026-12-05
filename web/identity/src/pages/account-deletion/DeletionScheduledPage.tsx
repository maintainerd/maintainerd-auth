import { Link, useSearchParams } from 'react-router-dom'
import { MailCheck, Trash2 } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { Button } from '@/components/ui/button'
import { useFlowLink } from '@/utils/flowContext'

// Shown after DELETE /account (D1). The session is already gone, so this is a
// signed-out page: it says when the account is erased and where the cancel
// link went.
export default function DeletionScheduledPage() {
  const [params] = useSearchParams()
  const flowTo = useFlowLink()
  const erased = params.get('erased') === '1'
  const on = new Date(params.get('on') ?? '')
  const when = Number.isNaN(on.getTime()) ? null : on.toLocaleString(undefined, { dateStyle: 'long', timeStyle: 'short' })

  return (
    <LoginLayout>
      <StatusMessage
        icon={erased ? Trash2 : MailCheck}
        tone={erased ? 'neutral' : 'warning'}
        title={erased ? 'Your account was deleted' : 'Your account is scheduled for deletion'}
        description={
          erased
            ? 'Your account and its personal data have been erased. You have been signed out.'
            : `You have been signed out and your account is disabled. It will be erased${when ? ` on ${when}` : ''}. We emailed you a link to cancel the deletion before then.`
        }
      >
        <Button variant="outline" asChild>
          <Link to={flowTo('/login')}>Back to sign in</Link>
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}
