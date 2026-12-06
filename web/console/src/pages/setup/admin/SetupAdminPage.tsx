import { useEffect } from "react"
import { ServerCrash } from "lucide-react"
import { useTranslation } from "react-i18next"
import LoginLayout from "@/components/layout/LoginLayout"
import { StatusMessage } from "@/components/feedback/StatusMessage"
import { Button } from "@maintainerd/maintainerd-ui"
import { FormSkeleton } from "@/components/ui/skeleton-patterns"
import SetupAdminForm from "./components/SetupAdminForm"
import { useSetupStatus } from "@/hooks/useSetup"

const SetupAdminPage = () => {
  const { t } = useTranslation()
  const { status, checkStatus, isLoading, isError } = useSetupStatus()

  useEffect(() => {
    checkStatus()
  }, [checkStatus])

  // A full load, so boot picks the right step (or the sign-in page) itself.
  useEffect(() => {
    if (status && (status.is_admin_setup || !status.is_tenant_setup)) window.location.replace('/')
  }, [status])

  // Returning null on failure left a permanently blank page during first-run
  // setup — no message, no retry, and reloading just repeated it.
  if (isError) {
    return (
      <LoginLayout>
        <StatusMessage alert icon={ServerCrash} tone="danger" title={t("setup.status.unavailableTitle")} description={t("setup.status.unavailableDescription")}>
          <Button onClick={() => void checkStatus()}>{t("common.actions.tryAgain")}</Button>
        </StatusMessage>
      </LoginLayout>
    )
  }

  if (isLoading || !status) return <LoginLayout><FormSkeleton /></LoginLayout>

  return (
    <LoginLayout>
      <SetupAdminForm tokenRequired={status.setup_token_required === true} />
    </LoginLayout>
  )
}

export default SetupAdminPage
