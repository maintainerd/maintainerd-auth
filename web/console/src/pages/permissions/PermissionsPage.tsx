import { useTranslation } from "react-i18next"
import { PageHeader } from "@/components/layout"
import { PermissionListing } from "./components/PermissionListing"

export default function PermissionsPage() {
  const { t } = useTranslation()
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader title={t("permissions.page.title")} description={t("permissions.page.description")} />
      <PermissionListing />
    </div>
  )
}
