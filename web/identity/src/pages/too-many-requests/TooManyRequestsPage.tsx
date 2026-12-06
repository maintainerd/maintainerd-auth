import { useEffect, useState } from "react"
import { Link, useLocation } from "react-router-dom"
import { AlertTriangle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { StatusMessage } from "@/components/feedback/StatusMessage"
import LoginLayout from "@/components/layout/LoginLayout"
import { useFlowLink } from '@/utils/flowContext'

export default function TooManyRequestsPage() {
  const { t } = useTranslation()
  const flowTo = useFlowLink()
  // The axios interceptor forwards the parsed `Retry-After` value (seconds) via
  // navigation state when the backend supplies one; we count it down so the user
  // knows exactly when they can try again.
  const location = useLocation()
  const initial = (location.state as { retryAfter?: number } | null)?.retryAfter
  const [remaining, setRemaining] = useState<number | undefined>(initial)

  useEffect(() => {
    if (remaining === undefined || remaining <= 0) return
    const timer = setInterval(() => {
      setRemaining((prev) => (prev === undefined ? prev : Math.max(0, prev - 1)))
    }, 1000)
    return () => clearInterval(timer)
  }, [remaining])

  return (
    <LoginLayout>
      <StatusMessage
        icon={AlertTriangle}
        tone="danger"
        title={t('status.tooManyRequests.title')}
        description={
          remaining !== undefined && remaining > 0
            ? t('status.tooManyRequests.waitSeconds', { seconds: remaining })
            : t('loginPages.too-many-requests.subtitle')
        }
      >
        <Button variant="outline" asChild>
          <Link to={flowTo('/login')}>{t('common.actions.backToSignIn')}</Link>
        </Button>
      </StatusMessage>
    </LoginLayout>
  )
}
