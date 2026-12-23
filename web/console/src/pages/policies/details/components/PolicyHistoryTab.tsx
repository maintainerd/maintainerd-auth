import { useState } from "react"
import { useTranslation } from "react-i18next"
import { History, Eye } from "lucide-react"
import { InformationCard } from "@/components/card"
import { EmptyState } from "@/components/details"
import {
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  FormSkeleton,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { usePolicyHistory, usePolicyHistoryVersion } from "@/hooks/usePolicies"
import { formatDateTime } from "@/lib/format"
import type { PolicyVersionHistory } from "@/services/api/policies/types"

const formatSnapshot = (value: string) => formatDateTime(value, "dateTimeSeconds")

interface PolicyHistoryTabProps {
  policyId: string
}

export function PolicyHistoryTab({ policyId }: PolicyHistoryTabProps) {
  const { t } = useTranslation()
  const { data, isLoading, isError } = usePolicyHistory(policyId)
  const [selected, setSelected] = useState<PolicyVersionHistory | null>(null)
  const versions = data?.rows ?? []

  // The list endpoint returns metadata only — no `document`. This dialog used to
  // render the row straight from the list, so it always printed the string
  // "undefined" instead of the policy. The document lives on the per-version
  // endpoint, which existed but was never called.
  const {
    data: version,
    isLoading: isVersionLoading,
    isError: isVersionError,
  } = usePolicyHistoryVersion(policyId, selected?.version_number)

  return (
    <>
      <InformationCard
        title={t("policies.historyTab.title")}
        description={t("policies.historyTab.description")}
        icon={History}
      >
        <div className="space-y-4">
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}

          {isError && (
            <p className="py-8 text-center text-sm text-destructive">{t("policies.historyTab.loadFailed")}</p>
          )}

          {data && versions.length === 0 && (
            <EmptyState
              icon={History}
              title={t("policies.historyTab.emptyTitle")}
              description={t("policies.historyTab.emptyDescription")}
            />
          )}

          {versions.length > 0 && (
            <div className="space-y-3">
              {versions.map((v) => {
                const snapshotAt = formatSnapshot(v.snapshot_at)
                return (
                <div
                  key={v.version_number}
                  data-md-listing-item
                  className="flex items-start justify-between gap-3 rounded-lg border p-4"
                >
                  <div className="flex min-w-0 items-start gap-3">
                    <div className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-muted text-muted-foreground">
                      <History className="size-4" />
                    </div>
                    <div className="min-w-0 space-y-1">
                      <span className="text-sm font-medium">{t("policies.historyTab.version", { number: v.version_number })}</span>
                      <p className="text-sm text-muted-foreground">
                        {v.changed_by_user_id
                          ? t("policies.historyTab.snapshotBy", { date: snapshotAt, user: v.changed_by_user_id })
                          : snapshotAt}
                      </p>
                      {v.change_reason && (
                        <p className="text-sm">
                          <span className="text-muted-foreground">{t("policies.historyTab.reason")}: </span>
                          {v.change_reason}
                        </p>
                      )}
                    </div>
                  </div>
                  <Button variant="outline" size="sm" className="gap-2" onClick={() => setSelected(v)}>
                    <Eye className="size-4" />
                    {t("policies.historyTab.view")}
                  </Button>
                </div>
                )
              })}
            </div>
          )}
        </div>
      </InformationCard>

      <Dialog open={!!selected} onOpenChange={() => setSelected(null)}>
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("policies.historyTab.version", { number: selected?.version_number ?? "" })}</DialogTitle>
          </DialogHeader>
          {isVersionLoading && <FormSkeleton fields={3} label={t("policies.historyTab.loadingVersion")} />}
          {isVersionError && (
            <p className="py-6 text-center text-sm text-destructive">{t("policies.historyTab.versionFailed")}</p>
          )}
          {version?.change_reason && (
            <p className="text-sm">
              <span className="text-muted-foreground">{t("policies.historyTab.reason")}: </span>
              {version.change_reason}
            </p>
          )}
          {version && (
            <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 text-xs">
              {JSON.stringify(version.document, null, 2)}
            </pre>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
