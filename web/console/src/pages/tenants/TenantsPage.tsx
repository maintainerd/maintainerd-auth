import { TenantListing } from "./components/TenantListing"
import { PageHeader } from "@/components/layout"
import { useTranslation } from "react-i18next"

export default function TenantsPage() {
  const { t } = useTranslation()
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("tenants.page.title")}
        description={t("tenants.page.description")}
      />
      <TenantListing tableInCard />
    </div>
  )
}
