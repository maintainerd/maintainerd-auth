import { useParams, useNavigate } from "react-router-dom"
import { DetailLayout } from "@/components/details"
import { useTenantById } from "@/hooks/useTenants"
import { TenantHeader, TenantMembers, TenantUrls } from "./components"
import { useTranslation } from "react-i18next"

export default function TenantDetailsPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { t } = useTranslation()

  const { data: tenant, isLoading, isError, error } = useTenantById(id)

  return (
    <DetailLayout
      backLabel={t("tenants.details.back")}
      onBack={() => navigate(`/tenants`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !tenant}
      notFoundTitle={t("tenants.details.notFoundTitle")}
      notFoundDescription={t("tenants.details.notFoundDescription")}
    >
      {tenant && (
        <>
          <TenantHeader tenant={tenant} tenantId={id!} />
          <TenantUrls consoleUrl={tenant.console_url} identityUrl={tenant.identity_url} />
          <TenantMembers isSystemTenant={tenant.is_system} />
        </>
      )}
    </DetailLayout>
  )
}
