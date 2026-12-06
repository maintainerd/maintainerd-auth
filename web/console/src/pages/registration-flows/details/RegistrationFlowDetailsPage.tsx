import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { Settings, Shield } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useRegistrationFlow } from "@/hooks/useRegistrationFlows"
import {
  RegistrationFlowHeader,
  RegistrationFlowLink,
  RegistrationFlowConfig,
  RegistrationFlowRoles,
} from "./components"
import { useTranslation } from "react-i18next"

const TABS = [
  { value: "config", labelKey: "registrationFlows.details.tabs.overview", icon: Settings },
  { value: "roles", labelKey: "registrationFlows.details.tabs.roles", icon: Shield },
] as const

type RegistrationFlowTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function RegistrationFlowDetailsPage() {
  const { registrationFlowId } = useParams<{ registrationFlowId: string }>()
  const navigate = useNavigate()
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()

  // Validate the requested tab instead of trusting ?tab= verbatim, which would
  // otherwise render a details page with every tab panel hidden.
  const requestedTab = searchParams.get("tab")
  const activeTab: RegistrationFlowTab = TAB_VALUES.has(requestedTab || "")
    ? (requestedTab as RegistrationFlowTab)
    : "config"

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: registrationFlow, isLoading, isError, error } = useRegistrationFlow(registrationFlowId || "")

  return (
    <DetailLayout
      backLabel={t("registrationFlows.details.back")}
      onBack={() => navigate(`/registration-flows`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !registrationFlow}
      notFoundTitle={t("registrationFlows.details.notFoundTitle")}
      notFoundDescription={t("registrationFlows.details.notFoundDescription")}
    >
      <RegistrationFlowHeader registrationFlow={registrationFlow!} registrationFlowId={registrationFlowId!} />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="config">
          {/* The link is the primary artifact of a flow, so it leads the default tab. */}
          <div className="space-y-4">
            <RegistrationFlowLink flow={registrationFlow!} />
            <RegistrationFlowConfig flow={registrationFlow!} />
          </div>
        </TabsContent>
        <TabsContent value="roles">
          <RegistrationFlowRoles registrationFlowId={registrationFlowId!} />
        </TabsContent>
      </DetailTabs>
    </DetailLayout>
  )
}
