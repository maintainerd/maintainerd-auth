import { FileText, Globe, Calendar, Ban } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Badge, ListSkeleton } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import { RowActions, type RowActionItem } from "@/components/data-table"
import { useUserConsents, useWithdrawUserConsent } from "@/hooks/useUsers"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import { formatDateTime } from "@/lib/format"

interface UserConsentsProps {
  userId: string
}

interface ConsentRow {
  uuid: string
  consent_type: string
  accepted: boolean
  policy_version: string
  ip_address?: string | null
  created_at: string
}

const formatDate = (value?: string | null) => formatDateTime(value, "dateTime")

export function UserConsents({ userId }: UserConsentsProps) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = useUserConsents(userId)
  const consents = (data ?? []) as ConsentRow[]
  const mayUpdate = useCan("user:update")
  const { showSuccess, showError } = useToast()
  const withdrawMutation = useWithdrawUserConsent()

  const withdraw = async (consent: ConsentRow) => {
    try {
      await withdrawMutation.mutateAsync({ userId, consentType: consent.consent_type })
      showSuccess(t("users.consents.withdrawnToast"))
    } catch (e) {
      showError(e)
    }
  }

  const consentActions = (consent: ConsentRow): RowActionItem[] => !mayUpdate ? [] : [
    {
      key: "withdraw",
      label: t("users.consents.withdraw"),
      icon: Ban,
      destructive: true,
      onSelect: () => withdraw(consent),
      confirm: {
        title: t("users.consents.withdraw"),
        description: t("users.consents.withdrawDescription"),
        confirmText: t("users.consents.withdrawConfirm"),
      },
    },
  ]

  return (
    <InformationCard
      title={t("users.consents.title")}
      description={t("users.consents.description")}
      icon={FileText}
    >
      <div className="space-y-4">
        {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

        {isError && <p className="py-8 text-center text-sm text-destructive">{t("users.consents.loadFailed")}</p>}

        {!isLoading && !isError && consents.length === 0 && (
          <EmptyState
            icon={FileText}
            title={t("users.consents.emptyTitle")}
            description={t("users.consents.emptyDescription")}
          />
        )}

        {consents.length > 0 && (
          <div className="space-y-3">
            {consents.map((consent) => (
              <div
                key={consent.uuid}
                data-md-listing-item
                className="flex items-start justify-between gap-3 rounded-lg border p-4"
              >
                <div className="flex min-w-0 items-start gap-3">
                  <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                    <FileText className="size-4" />
                  </div>
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-sm font-medium capitalize">
                        {consent.consent_type.replace(/_/g, " ")}
                      </p>
                      <Badge variant={consent.accepted ? "default" : "secondary"} className="text-xs">
                        {consent.accepted ? t("users.consents.accepted") : t("users.consents.withdrawn")}
                      </Badge>
                      <Badge variant="outline" className="text-xs font-normal">
                        {t("users.consents.version", { version: consent.policy_version })}
                      </Badge>
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span className="inline-flex items-center gap-1">
                        <Calendar className="size-3" />
                        {formatDate(consent.created_at)}
                      </span>
                      {consent.ip_address && (
                        <span className="inline-flex items-center gap-1 font-mono">
                          <Globe className="size-3" />
                          {consent.ip_address}
                        </span>
                      )}
                    </div>
                  </div>
                </div>
                {consent.accepted && <RowActions items={consentActions(consent)} />}
              </div>
            ))}
          </div>
        )}
      </div>
    </InformationCard>
  )
}
