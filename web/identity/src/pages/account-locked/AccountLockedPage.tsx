import { Link } from "react-router-dom"
import { Lock } from "lucide-react"
import { Button } from "@/components/ui/button"
import { StatusMessage } from "@/components/feedback/StatusMessage"
import LoginLayout from "@/components/layout/LoginLayout"
import { useFlowLink } from '@/utils/flowContext'

export default function AccountLockedPage() {
  const flowTo = useFlowLink()
  return (
    <LoginLayout>
      <StatusMessage
        icon={Lock}
        tone="warning"
        title="Account temporarily locked"
        description="Your account has been locked due to too many failed sign-in attempts. Please wait a few minutes and try again."
      >
        <Button variant="outline" asChild>
          <Link to={flowTo('/login')}>Back to sign in</Link>
        </Button>
        <p className="text-sm text-muted-foreground">
          If you&apos;re locked out, you can use the{" "}
          <Link to={flowTo('/recovery')} className="underline">backup code recovery</Link> option.
        </p>
      </StatusMessage>
    </LoginLayout>
  )
}
