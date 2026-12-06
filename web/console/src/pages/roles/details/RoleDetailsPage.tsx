import { useParams, useNavigate, useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText, Shield, Users } from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { DetailLayout } from "@/components/details"
import { useRole } from "@/hooks/useRoles"
import { RoleHeader, RolePermissionsTab, RolePoliciesTab, RoleUsers } from "./components"

const TABS = [
  { value: "permissions", labelKey: "roles.details.tabs.permissions", icon: Shield },
  { value: "users", labelKey: "roles.details.tabs.users", icon: Users },
  { value: "policies", labelKey: "roles.details.tabs.policies", icon: FileText },
] as const

export default function RoleDetailsPage() {
  const { t } = useTranslation()
  const { roleId } = useParams<{ roleId: string }>()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const activeTab = searchParams.get("tab") || "permissions"
  const handleTabChange = (tab: string) => setSearchParams({ tab })

  const { data: role, isLoading, isError, error } = useRole(roleId || "")

  return (
    <DetailLayout
      backLabel={t("roles.details.backLabel")}
      onBack={() => navigate(`/roles`)}
      isLoading={isLoading}
      error={error}
      isError={isError || !role}
      notFoundTitle={t("roles.details.notFoundTitle")}
      notFoundDescription={t("roles.details.notFoundDescription")}
    >
      <RoleHeader role={role!} roleId={roleId!} />

      <DetailTabs value={activeTab} onValueChange={handleTabChange}>
        <TabsList>
          {TABS.map(({ value, labelKey, icon: Icon }) => (
            <TabsTrigger key={value} value={value} className="gap-2">
              <Icon className="size-4" />
              {t(labelKey)}
            </TabsTrigger>
          ))}
        </TabsList>

        <TabsContent value="permissions">
          <RolePermissionsTab roleId={roleId!} />
        </TabsContent>
        <TabsContent value="users">
          <RoleUsers roleId={roleId!} />
        </TabsContent>
        <TabsContent value="policies">
          <RolePoliciesTab roleId={roleId!} isSystem={role?.is_system ?? false} />
        </TabsContent>
      </DetailTabs>
    </DetailLayout>
  )
}
