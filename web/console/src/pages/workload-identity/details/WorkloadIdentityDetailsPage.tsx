import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { ShieldCheck, KeyRound } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useWorkloadIdentity } from "@/hooks/useWorkloadIdentity"
import {
  WorkloadIdentityHeader,
  WorkloadIdentityTrust,
  WorkloadIdentityIssuedToken,
} from "./components"
import { useTranslation } from "react-i18next"

// The two halves of a federation: what it ACCEPTS and what it ISSUES. This mirrors
// the two cards on the form. A federation owns no sub-resources — allowed_scopes and
// attribute_mapping are attributes of the row — so there is no third tab to add.
const TABS = [
  { value: "trust", labelKey: "workloadIdentity.details.tabs.trust", icon: ShieldCheck },
  { value: "issued-token", labelKey: "workloadIdentity.details.tabs.issuedToken", icon: KeyRound },
] as const

type WorkloadIdentityDetailsTab = (typeof TABS)[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function WorkloadIdentityDetailsPage() {
  const { federationId } = useParams<{ federationId: string }>()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: WorkloadIdentityDetailsTab = TAB_VALUES.has(requestedTab || "")
    ? (requestedTab as WorkloadIdentityDetailsTab)
    : "trust"

  const handleTabChange = (tab: string) => {
    setSearchParams({ tab })
  }

  const { data: federation, isLoading, isError, error } = useWorkloadIdentity(federationId || "")

  return (
    <DetailLayout
      backLabel={t("workloadIdentity.details.back")}
      onBack={() => navigate(`/workload-identity`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !federation}
      notFoundTitle={t("workloadIdentity.details.notFoundTitle")}
      notFoundDescription={t("workloadIdentity.details.notFoundDescription")}
    >
      {federation && (
        <>
          <WorkloadIdentityHeader federation={federation} federationId={federationId!} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="trust">
              <WorkloadIdentityTrust federation={federation} />
            </TabsContent>

            <TabsContent value="issued-token">
              <WorkloadIdentityIssuedToken federation={federation} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
