import { Mail, Shield, Users } from "lucide-react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"
import { UserListing } from "@/pages/users/components/UserListing"
import { RoleListing } from "@/pages/roles/components/RoleListing"
import { InvitationListing } from "@/pages/invitations/components/InvitationListing"

const TABS = [
  { value: "users", labelKey: "users.management.tabs.users", icon: Users },
  { value: "roles", labelKey: "users.management.tabs.roles", icon: Shield },
  { value: "invitations", labelKey: "users.management.tabs.invitations", icon: Mail },
] as const

export type UserManagementTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function UserManagementPage({
  defaultTab = "users",
}: {
  defaultTab?: UserManagementTab
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()

  const requestedTab = searchParams.get("tab")
  const activeTab: UserManagementTab = TAB_VALUES.has(requestedTab || "")
    ? requestedTab as UserManagementTab
    : defaultTab

  const handleTabChange = (tab: string) => {
    navigate(`/user-management?tab=${tab}`)
  }

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("users.management.title")}
        description={t("users.management.description")}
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

        <TabsContent value="users">
          <UserListing tableInCard />
        </TabsContent>
        <TabsContent value="roles">
          <RoleListing tableInCard />
        </TabsContent>
        <TabsContent value="invitations">
          <InvitationListing tableInCard />
        </TabsContent>
      </DetailTabs>
    </div>
  )
}
