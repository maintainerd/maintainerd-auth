import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { AppWindow, Shield, IdCard, KeyRound, Braces, Monitor, Activity, Smartphone, FileText } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useUser } from "@/hooks/useUsers"
import {
  UserHeader,
  UserCard,
  UserOverview,
  UserMetadata,
  UserRoles,
  UserIdentities,
  UserProfiles,
  UserActivity,
  UserSessions,
  UserMFA,
  UserConsents,
  UserTrustedDevices,
  UserDeletionNotice,
} from "./components"

const TABS = [
  { value: "overview", labelKey: "users.details.tabs.overview", icon: AppWindow },
  { value: "profiles", labelKey: "users.details.tabs.profiles", icon: IdCard },
  { value: "roles", labelKey: "users.details.tabs.roles", icon: Shield },
  { value: "identities", labelKey: "users.details.tabs.identities", icon: KeyRound },
  { value: "mfa", labelKey: "users.details.tabs.mfa", icon: Smartphone },
  { value: "sessions", labelKey: "users.details.tabs.sessions", icon: Monitor },
  { value: "activity", labelKey: "users.details.tabs.activity", icon: Activity },
  { value: "consents", labelKey: "users.details.tabs.consents", icon: FileText },
  { value: "devices", labelKey: "users.details.tabs.devices", icon: Smartphone },
  { value: "metadata", labelKey: "users.details.tabs.metadata", icon: Braces },
] as const

export default function UserDetailsPage() {
  const { t } = useTranslation()
  const { userId } = useParams<{ userId: string }>()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const activeTab = searchParams.get("tab") || "overview"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: user, isLoading, isError, error } = useUser(userId || "")

  return (
    <DetailLayout
      backLabel={t("users.details.backLabel")}
      onBack={() => navigate(`/users`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !user}
      notFoundTitle={t("users.details.notFoundTitle")}
      notFoundDescription={t("users.details.notFoundDescription")}
      actions={user && <UserHeader user={user} userId={userId!} />}
    >
      <UserDeletionNotice user={user!} userId={userId!} />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <div className="grid items-start gap-6 lg:grid-cols-[20rem_minmax(0,1fr)]">
          <UserCard user={user!} userId={userId!} />
          <div className="min-w-0">
            <TabsContent value="overview">
              <UserOverview user={user!} userId={userId!} onOpenTab={handleTabChange} />
            </TabsContent>
            <TabsContent value="profiles">
              <UserProfiles userId={userId!} />
            </TabsContent>
            <TabsContent value="roles">
              <UserRoles userId={userId!} />
            </TabsContent>
            <TabsContent value="identities">
              <UserIdentities userId={userId!} />
            </TabsContent>
            <TabsContent value="mfa">
              <UserMFA userId={userId!} />
            </TabsContent>
            <TabsContent value="sessions">
              <UserSessions userId={userId!} />
            </TabsContent>
            <TabsContent value="activity">
              <UserActivity userId={userId!} />
            </TabsContent>
            <TabsContent value="consents">
              <UserConsents userId={userId!} />
            </TabsContent>
            <TabsContent value="devices">
              <UserTrustedDevices userId={userId!} />
            </TabsContent>
            <TabsContent value="metadata">
              <UserMetadata user={user!} />
            </TabsContent>
          </div>
        </div>
      </DetailTabs>
    </DetailLayout>
  )
}
