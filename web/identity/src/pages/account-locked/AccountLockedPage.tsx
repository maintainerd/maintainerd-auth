import { Link } from "react-router-dom"
import { Lock } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"
import { Button } from "@maintainerd/maintainerd-ui"
import { StatusMessage } from "@/components/feedback/StatusMessage"
import LoginLayout from "@/components/layout/LoginLayout"
import { useFlowLink } from '@/utils/flowContext'

export default function AccountLockedPage() {
  const { t } = useTranslation()
  const flowTo = useFlowLink()
  return (
    <LoginLayout>
      <StatusMessage
        icon={Lock}
        tone="warning"
        title={t('status.accountLocked.title')}
        description={t('status.accountLocked.description')}
      >
        <Button variant="outline" asChild>
          <Link to={flowTo('/login')}>{t('common.actions.backToSignIn')}</Link>
        </Button>
        <p className="text-sm text-muted-foreground">
          <Trans
            i18nKey="status.accountLocked.recovery"
            components={{ anchor: <Link to={flowTo('/recovery')} className="underline" /> }}
          />
        </p>
      </StatusMessage>
    </LoginLayout>
  )
}
