import { useParams, useNavigate, useSearchParams, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText, Server, History, Shield } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { usePolicy } from "@/hooks/usePolicies"
import { useServicesByPolicy } from "./hooks/useServicesByPolicy"
import { PolicyHeader, PolicyStatementsTab, PolicyServicesTab, PolicyRolesTab, PolicyHistoryTab } from "./components"

const TABS = [
  { value: "statements", labelKey: "policies.details.tabs.statements", icon: FileText },
  { value: "services", labelKey: "policies.details.tabs.services", icon: Server },
  { value: "roles", labelKey: "policies.details.tabs.roles", icon: Shield },
  { value: "history", labelKey: "policies.details.tabs.history", icon: History },
] as const

type PolicyDetailsTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function PolicyDetailsPage() {
  const { t } = useTranslation()
  const { policyId } = useParams<{ policyId: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/policies`
  const backLabel = navState?.backLabel ?? (backTo === `/policies` ? t("policies.details.backLabel") : t("common.actions.back"))

  const requestedTab = searchParams.get("tab")
  const activeTab: PolicyDetailsTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as PolicyDetailsTab
    : "statements"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: policy, isLoading, isError, error } = usePolicy(policyId || "")

  const { data: servicesData } = useServicesByPolicy({
    policyId: policy?.policy_id ?? "",
    page: 1,
    limit: 1,
  })

  return (
    <DetailLayout
      backLabel={backLabel}
      onBack={() => navigate(backTo)}
      isLoading={isLoading}
      error={error}
      isError={isError || !policy}
      notFoundTitle={t("policies.details.notFoundTitle")}
      notFoundDescription={t("policies.details.notFoundDescription")}
    >
      {policy && (
        <>
          <PolicyHeader policy={policy} policyId={policyId!} afterDeleteTo={backTo} />

          <DetailTabs value={activeTab} onValueChange={handleTabChange}>
            <TabsList>
              {TABS.map(({ value, labelKey, icon: Icon }) => (
                <TabsTrigger key={value} value={value} className="gap-2">
                  <Icon className="size-4" />
                  {value === "services" && servicesData?.total
                    ? t("policies.details.tabs.servicesWithCount", { count: servicesData.total })
                    : t(labelKey)}
                </TabsTrigger>
              ))}
            </TabsList>

            <TabsContent value="statements">
              <PolicyStatementsTab
                documentVersion={policy.document.version}
                statements={policy.document.statement}
              />
            </TabsContent>
            <TabsContent value="roles">
              <PolicyRolesTab policyId={policyId!} />
            </TabsContent>
            <TabsContent value="services">
              <PolicyServicesTab policyId={policyId!} />
            </TabsContent>
            <TabsContent value="history">
              <PolicyHistoryTab policyId={policyId!} />
            </TabsContent>
          </DetailTabs>
        </>
      )}
    </DetailLayout>
  )
}
