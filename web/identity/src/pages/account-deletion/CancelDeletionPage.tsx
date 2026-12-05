import { Link, useSearchParams } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { AlertCircle, CheckCircle2, LifeBuoy } from 'lucide-react'
import LoginLayout from '@/components/layout/LoginLayout'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { Button } from '@/components/ui/button'
import { cancelAccountDeletion } from '@/services/api/account'
import { useFlowLink } from '@/utils/flowContext'

// The emailed cancel link of a pending account deletion (D1). It asks for a
// click rather than cancelling on load, so a mail scanner that opens links
// does not spend the token.
export default function CancelDeletionPage() {
  const [params] = useSearchParams()
  const flowTo = useFlowLink()
  const token = params.get('token') ?? ''
  const mutation = useMutation({ mutationFn: () => cancelAccountDeletion(token) })

  const backToSignIn = (
    <Button variant="outline" asChild>
      <Link to={flowTo('/login')}>Back to sign in</Link>
    </Button>
  )

  if (mutation.isSuccess) {
    return (
      <LoginLayout>
        <StatusMessage
          icon={CheckCircle2}
          tone="success"
          title="Your account is restored"
          description="The deletion is cancelled. Sign in again; apps you used will ask for your consent again."
        >
          <Button asChild>
            <Link to={flowTo('/login')}>Sign in</Link>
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
          title="This link cannot be used"
          description="The cancellation link is invalid, was already used, or has expired. If your account still exists, contact your administrator."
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
        title="Keep your account?"
        description="Your account is scheduled for deletion. Cancel the deletion to restore it."
      >
        <Button onClick={() => mutation.mutate()} disabled={mutation.isPending}>
          {mutation.isPending ? 'Cancelling…' : 'Cancel the deletion'}
        </Button>
        {backToSignIn}
      </StatusMessage>
    </LoginLayout>
  )
}
