import { Mail, Shield, Users } from "lucide-react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { useCan } from "@/hooks/useAccess"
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

/** Invitations are listed, sent, resent and revoked under one permission (UIX-298). */
const INVITE_PERMISSION = "user:invite"

export default function UserManagementPage({
  defaultTab = "users",
}: {
  defaultTab?: UserManagementTab
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()

  // A role without user:invite is not offered the Invitations tab, and a
  // ?tab=invitations link opens the default tab instead of a list that answers 403.
  const mayInvite = useCan(INVITE_PERMISSION)
  const tabs = TABS.filter((tab) => tab.value !== "invitations" || mayInvite)
  const tabValues = new Set<string>(tabs.map((tab) => tab.value))

  const requestedTab = searchParams.get("tab")
  const activeTab: UserManagementTab = tabValues.has(requestedTab || "")
    ? requestedTab as UserManagementTab
    : tabValues.has(defaultTab) ? defaultTab : "users"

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
          {tabs.map(({ value, labelKey, icon: Icon }) => (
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
        {mayInvite && (
          <TabsContent value="invitations">
            <InvitationListing tableInCard />
          </TabsContent>
        )}
      </DetailTabs>
    </div>
  )
}
