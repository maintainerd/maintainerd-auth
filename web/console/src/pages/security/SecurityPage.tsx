import { useSearchParams } from "react-router-dom"
import { useTranslation } from "react-i18next"
import {
  Shield,
  ShieldAlert,
  ShieldCheck,
  Ban,
  Clock,
  Key,
  UserPlus,
  Smartphone,
  KeyRound,
} from "lucide-react"
import { TabsContent, TabsList, TabsTrigger } from "@maintainerd/maintainerd-ui"
import { DetailTabs } from "@/components/details/DetailTabs"
import { PageHeader } from "@/components/layout"

// View pages render their own skeleton/error/data states.
import PasswordPolicyPage from "./password-policies/PasswordPolicyPage"
import MfaViewPage from "./mfa/MfaViewPage"
import LockoutViewPage from "./lockout/LockoutViewPage"
import SessionViewPage from "./session-management/SessionViewPage"
import TokenViewPage from "./token/TokenViewPage"
import RegistrationViewPage from "./registration/RegistrationViewPage"
import ThreatViewPage from "./threat-detection/ThreatViewPage"
import IpRestrictionsPage from "./ip-restrictions/IpRestrictionsPage"
import { SigningKeysPanel } from "./keys/SigningKeysPanel"
import { useCanAccess } from "@/hooks/useAccess"

const TABS = [
  { value: "password", labelKey: "security.page.tabs.password", icon: Key },
  { value: "mfa", labelKey: "security.page.tabs.mfa", icon: Smartphone },
  { value: "lockout", labelKey: "security.page.tabs.lockout", icon: ShieldAlert },
  { value: "sessions", labelKey: "security.page.tabs.sessions", icon: Clock },
  { value: "tokens", labelKey: "security.page.tabs.tokens", icon: ShieldCheck },
  { value: "registration", labelKey: "security.page.tabs.registration", icon: UserPlus },
  { value: "threat", labelKey: "security.page.tabs.threat", icon: Shield },
  { value: "ip-restrictions", labelKey: "security.page.tabs.ipRestrictions", icon: Ban },
  // Root tenant and security:rotate-keys only (UIX-006, UIX-009).
  { value: "signing-keys", labelKey: "security.page.tabs.signingKeys", icon: KeyRound },
] as const

type SecurityTab = typeof TABS[number]["value"]

const TAB_VALUES = new Set<string>(TABS.map((tab) => tab.value))

export default function SecurityPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const showKeys = useCanAccess()("/security/keys")
  const tabs = TABS.filter((tab) => tab.value !== "signing-keys" || showKeys)

  const requestedTab = searchParams.get("tab")
  const activeTab: SecurityTab = TAB_VALUES.has(requestedTab || "") && (requestedTab !== "signing-keys" || showKeys)
    ? requestedTab as SecurityTab
    : "password"

  const handleTabChange = (tab: string) => setSearchParams({ tab })

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <PageHeader
        title={t("security.page.title")}
        description={t("security.page.description")}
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

        <TabsContent value="password">
          <PasswordPolicyPage standalone={false} />
        </TabsContent>
        <TabsContent value="mfa">
          <MfaViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="lockout">
          <LockoutViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="sessions">
          <SessionViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="tokens">
          <TokenViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="registration">
          <RegistrationViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="threat">
          <ThreatViewPage standalone={false} />
        </TabsContent>
        <TabsContent value="ip-restrictions">
          <IpRestrictionsPage standalone={false} />
        </TabsContent>
        {showKeys && (
          <TabsContent value="signing-keys">
            <SigningKeysPanel />
          </TabsContent>
        )}
      </DetailTabs>
    </div>
  )
}
