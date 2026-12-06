import { KeyRound, UserPlus } from "lucide-react"
import { Link, useNavigate, useSearchParams } from "react-router-dom"
import { Trans, useTranslation } from "react-i18next"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { IdentityProviderListing } from "@/pages/identity-providers/components/IdentityProviderListing"
import { RegistrationFlowListing } from "@/pages/registration-flows/components/RegistrationFlowListing"

const TABS = [
  { value: "identity-providers", labelKey: "authentication.page.tabs.identityProviders", icon: KeyRound },
  { value: "registration-flows", labelKey: "authentication.page.tabs.registrationFlows", icon: UserPlus },
] as const

export type AuthenticationTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function AuthenticationPage({
  defaultTab = "identity-providers",
}: {
  defaultTab?: AuthenticationTab
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: AuthenticationTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as AuthenticationTab
    : defaultTab

  const handleTabChange = (tab: string) => {
    navigate(`/authentication?tab=${tab}`)
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("authentication.page.title")}
        description={t("authentication.page.description")}
      />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="identity-providers">
          <IdentityProviderListing tableInCard />
        </TabsContent>
        <TabsContent value="registration-flows">
          <div className="flex flex-col gap-4">
            <p className="text-sm text-muted-foreground">
              <Trans
                i18nKey="authentication.page.registrationFlowsNote"
                components={{ anchor: <Link to="/security?tab=registration" className="font-medium underline underline-offset-4" /> }}
              />
            </p>
            <RegistrationFlowListing tableInCard />
          </div>
        </TabsContent>
      </DetailTabs>
    </div>
  )
}
