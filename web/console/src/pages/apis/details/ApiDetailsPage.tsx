import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { DetailLayout } from "@/components/details"
import { useApi } from "@/hooks/useApis"
import { ApiHeader, ApiIdentity, ApiPermissionsTab } from "./components"

export default function ApiDetailsPage() {
  const { apiId } = useParams<{ apiId: string }>()
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()

  // Honour where the user came from (e.g. a service's APIs tab) so back
  // returns there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/apis`
  const backLabel = navState?.backLabel ?? (backTo === `/apis` ? t("apis.details.backToApis") : t("common.actions.back"))

  const { data: api, isLoading, isError, error } = useApi(apiId || "")

  return (
    <DetailLayout
      backLabel={backLabel}
      onBack={() => navigate(backTo)}
      isLoading={isLoading}
      error={error}
      isError={isError || !api}
      notFoundTitle={t("apis.details.notFoundTitle")}
      notFoundDescription={t("apis.details.notFoundDescription")}
    >
      <ApiHeader api={api!} apiId={apiId!} />

      <ApiIdentity api={api!} />
      <ApiPermissionsTab apiId={apiId!} />
    </DetailLayout>
  )
}
