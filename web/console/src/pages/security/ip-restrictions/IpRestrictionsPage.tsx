import { useTranslation } from "react-i18next"
import { PageHeader } from "@/components/layout"
import { IpRestrictionListing } from "./components/IpRestrictionListing"

export default function IpRestrictionsPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  if (!standalone) return <IpRestrictionListing tableInCard />

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("security.ipRestrictions.page.title")}
        description={t("security.ipRestrictions.page.description")}
      />
      <IpRestrictionListing tableInCard />
    </div>
  )
}
