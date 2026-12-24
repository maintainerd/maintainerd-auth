import { useNavigate } from "react-router-dom"
import { useCan } from "@/hooks/useAccess"
import { useTranslation } from "react-i18next"
import { Key, Clock, Shield, Settings, Check, X } from "lucide-react"
import { Button, Card, CardContent, Badge, Separator } from "@maintainerd/maintainerd-ui"
import { SettingsViewSkeleton } from "@/components/details/SettingsViewSkeleton"
import { DetailsContainer } from "@/components/container"
import { PageHeader } from "@/components/layout"
import { useTokenConfig } from "@/hooks/useTokenConfig"
import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

function Attr({ icon: Icon, label, value }: { icon: LucideIcon; label: string; value: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">
        <Icon className="size-3.5" />
        {label}
      </div>
      <div className="text-sm text-foreground">{value}</div>
    </div>
  )
}

function SectionLabel({ children }: { children: ReactNode }) {
  return <h3 className="text-sm font-semibold text-foreground">{children}</h3>
}

export default function TokenViewPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const canConfigure = useCan("security-setting:update")
  const { data, isLoading, isError } = useTokenConfig()
  const configureUrl = `/security/token/configure`

  const content = (
    <>
      {isLoading && <SettingsViewSkeleton />}

      {isError && !isLoading && (
        <Card>
          <CardContent className="py-12 text-center text-sm text-destructive">
            {t("security.tokens.loadFailed")}
          </CardContent>
        </Card>
      )}

      {!isLoading && data && (
        <Card>
          <CardContent>
            <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-14 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Key className="size-6" />
                </div>
                <div className="min-w-0 space-y-1">
                  <h1 className="text-lg font-semibold tracking-tight">{t("security.tokens.title")}</h1>
                </div>
              </div>
              {canConfigure && (
                <Button
                variant="outline"
                size="sm"
                className="h-9 gap-2"
                onClick={() => navigate(configureUrl)}
              >
                <Settings className="size-4" />
                {t("security.common.configure")}
              </Button>
              )}
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.tokens.sections.jwt")}</SectionLabel>
            <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
              <Attr icon={Shield} label={t("security.tokens.attrs.signingAlgorithm")} value={data.signing_algorithm} />
              <Attr icon={Clock} label={t("security.tokens.attrs.clockSkew")} value={t("security.common.units.seconds", { count: data.clock_skew_leeway_seconds })} />
              <Attr icon={data.require_pkce ? Check : X} label={t("security.tokens.attrs.requirePkce")} value={data.require_pkce ? t("security.tokens.values.enforced") : t("security.common.disabled")} />
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.tokens.sections.idClaims")}</SectionLabel>
            <div className="mt-3 flex flex-wrap gap-2">
              {(data.additional_id_token_claims ?? []).length > 0
                ? data.additional_id_token_claims.map((claim) => (
                    <Badge key={claim} variant="secondary" className="font-mono text-xs">{claim}</Badge>
                  ))
                : <span className="text-sm text-muted-foreground">{t("security.tokens.values.noAdditionalClaims")}</span>
              }
            </div>

            <Separator className="my-5" />
            <SectionLabel>{t("security.tokens.sections.accessClaims")}</SectionLabel>
            <div className="mt-3 flex flex-wrap gap-2">
              {(data.additional_access_token_claims ?? []).length > 0
                ? data.additional_access_token_claims.map((claim) => (
                    <Badge key={claim} variant="secondary" className="font-mono text-xs">{claim}</Badge>
                  ))
                : <span className="text-sm text-muted-foreground">{t("security.tokens.values.noAdditionalClaims")}</span>
              }
            </div>
          </CardContent>
        </Card>
      )}
    </>
  )

  if (!standalone) return content

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <PageHeader
          title={t("security.tokens.title")}
          description={t("security.tokens.description")}
        />
        {content}
      </div>
    </DetailsContainer>
  )
}
